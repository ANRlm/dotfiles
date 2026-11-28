"""AGY must complete a single XHigh request even when upstream is silent for 65s."""

import json
import os
from pathlib import Path
import shutil
import socket
import subprocess
import tempfile
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.request import urlopen


MODEL = "gemini-4-neon-xhigh"
calls = []


class SlowMessages(BaseHTTPRequestHandler):
    def do_POST(self):
        payload = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        calls.append((self.path, payload["model"], payload["stream"]))
        time.sleep(65)
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.end_headers()
        events = [
            ("message_start", {"message": {"id": "msg_local", "type": "message", "role": "assistant",
                                           "model": MODEL, "content": [],
                                           "usage": {"input_tokens": 1, "output_tokens": 0}}}),
            ("content_block_start", {"index": 0, "content_block": {"type": "text", "text": ""}}),
            ("content_block_delta", {"index": 0, "delta": {"type": "text_delta", "text": "slow-stream-ok"}}),
            ("content_block_stop", {"index": 0}),
            ("message_delta", {"delta": {"stop_reason": "end_turn"}, "usage": {"output_tokens": 3}}),
            ("message_stop", {}),
        ]
        for event, fields in events:
            data = json.dumps({"type": event, **fields})
            self.wfile.write(f"event: {event}\ndata: {data}\n\n".encode())


here = Path(__file__).resolve().parent
with tempfile.TemporaryDirectory() as temp, ThreadingHTTPServer(("127.0.0.1", 0), SlowMessages) as upstream:
    root = Path(temp)
    threading.Thread(target=upstream.serve_forever, daemon=True).start()
    config = (here / "config.yaml").read_text()
    assert config.count("https://cchost.ai") == 1
    (root / "config.yaml").write_text(config.replace("https://cchost.ai", f"http://127.0.0.1:{upstream.server_port}"))
    shutil.copy(here / "cchost_effort.py", root)
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]
    url = f"http://127.0.0.1:{port}"
    key = "sk-local-test"
    env = dict(os.environ, HOME=temp, CCHOST_API_KEY=key, LITELLM_MASTER_KEY=key,
               LITELLM_LOCAL_MODEL_COST_MAP="True", AGY_LLM_GATEWAY_URL=url + "/v1",
               AGY_LLM_GATEWAY_WIRE_PROTOCOL="openai", AGY_LLM_GATEWAY_API_KEY=key)
    gateway = subprocess.Popen(["litellm", "--config", str(root / "config.yaml"), "--host", "127.0.0.1",
                                "--port", str(port)], env=env, cwd=temp, stdout=subprocess.DEVNULL)
    try:
        for _ in range(150):
            try:
                with urlopen(url + "/health/liveliness", timeout=1):
                    break
            except OSError:
                if gateway.poll() is not None:
                    raise RuntimeError("Local gateway exited")
                time.sleep(0.2)
        else:
            raise RuntimeError("Local gateway did not start")
        log = root / "agy.log"
        answer = subprocess.check_output(["agy", "--model", MODEL, "--log-file", str(log),
                                          "--print-timeout", "95s", "-p", "Reply with slow-stream-ok"],
                                         cwd=temp, env=env, stdin=subprocess.DEVNULL, timeout=105, text=True)
        assert answer.strip() == "slow-stream-ok", answer
        assert calls == [("/v1/messages", MODEL, True)], calls
        assert "timeout awaiting response headers" not in log.read_text()
        print("PASS: AGY received the delayed result from one XHigh request")
    finally:
        gateway.terminate()
        gateway.wait(timeout=15)
        upstream.shutdown()
