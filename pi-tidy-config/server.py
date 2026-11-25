#!/usr/bin/env python3
"""pi-tidy 可视化配置：在 pty 里运行真实的 pi + pi-tidy 渲染示例会话，浏览器实时预览。

用法：python3 server.py [--port 8737] [--no-open]
选项表从已安装 pi-tidy 的 README 解析；保存时只改 settings.json 的 `tidy` 键。
"""

import argparse, base64, fcntl, json, os, pty, re, secrets, shutil, signal, struct, sys, tempfile
import termios, threading, time, webbrowser
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import parse_qs, urlparse

HERE = Path(__file__).resolve().parent
AGENT_DIR = Path(os.environ.get("PI_CODING_AGENT_DIR") or Path.home() / ".pi/agent")
SETTINGS = AGENT_DIR / "settings.json"
TIDY_DIR = AGENT_DIR / "npm/node_modules/pi-tidy"
# 输入端点能向 pi 发按键（`!` 可执行命令），所以每个 API 请求都要带这个令牌，防其他网页跨站调用。
TOKEN = secrets.token_urlsafe(24)
WORK = Path(tempfile.mkdtemp(prefix="pi-tidy-config-"))


# ── 选项表 ────────────────────────────────────────────────────────────────────

ROW = re.compile(r"^\| `(\w+)` \| `(.+?)` \| (.*) \| (.*) \|$")


def parse_schema(readme: str) -> list[dict]:
    """README「Configuration」各小节的表格 → [{group, key, default, doc, when}]。"""
    section = readme.split("\n## Configuration", 1)[1].split("\n## ", 1)[0]
    out, group = [], ""
    for line in section.splitlines():
        if line.startswith("### "):
            group = line[4:]
        elif m := ROW.match(line):
            out.append({"group": group, "key": m[1], "default": json.loads(m[2]), "doc": m[3], "when": m[4]})
    return out


def source_keys(config_ts: str) -> set[str]:
    body = config_ts.split("export interface TidyConfig {", 1)[1].split("\n}", 1)[0]
    return set(re.findall(r"^  (\w+):", body, re.M))


def theme_colors() -> list[str]:
    try:
        root = Path(shutil.which("pi")).resolve().parents[1]
        return sorted(json.loads(next(root.rglob("theme/dark.json")).read_text())["colors"])
    except Exception:
        return []


def read_settings() -> dict:
    return json.loads(SETTINGS.read_text()) if SETTINGS.exists() else {}


def save_tidy(tidy: dict) -> None:
    """重新读取 settings.json，只替换 `tidy`，其余键原样保留；原文件留一份 .bak。"""
    if not isinstance(tidy, dict):
        raise ValueError("tidy must be an object")
    target = Path(os.path.realpath(SETTINGS))  # 跟随符号链接，不把链接换成普通文件
    settings = read_settings()
    if target.exists():
        shutil.copy2(target, target.with_name(target.name + ".bak"))
    if tidy:
        settings["tidy"] = tidy
    else:
        settings.pop("tidy", None)
    tmp = target.with_name(target.name + ".tmp")
    tmp.write_text(json.dumps(settings, indent=2, ensure_ascii=False) + "\n")
    os.replace(tmp, target)


# ── 示例会话 ──────────────────────────────────────────────────────────────────

DIFF = """    ...
 12 export function loadConfig(path: string): Config {
 13   const raw = readFileSync(path, "utf-8");
-14   return JSON.parse(raw);
+14   const parsed = JSON.parse(raw);
+15   return { ...DEFAULTS, ...parsed };
 15 }
 16 
 17 export const DEFAULTS: Config = {
 18   retries: 3,
-19   timeout: 30,
+20   timeoutMs: 30_000,
 20 };
    ..."""

NOTES = """# Config loader

Defaults are merged **under** the file's values.

- `retries`: 3
- `timeoutMs`: 30000

> Run `npm test` after changing a default.
"""

REPLY = """修好了：`loadConfig` 现在把文件内容合并到默认值之上，缺的键不再是 `undefined`。

- 强调色 #89b4fa，警告色 #f9e2af
- `timeout` 改名为 `timeoutMs`

```fish
set -gx APP_CONFIG ~/.config/app/config.json
npm test
```

> 注意：旧配置里的 `timeout` 需要手动改名。
"""


def build_session(path: Path) -> None:
    """一段覆盖各类界面的会话：压缩、用户消息、思考、成组工具调用、失败、edit、write、最终回复。"""
    now = time.time() * 1000 - 200_000
    rows, last, n = [], None, 0
    usage = {"input": 900, "output": 120, "cacheRead": 0, "cacheWrite": 0, "totalTokens": 1020,
             "cost": {"input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0, "total": 0}}

    def add(kind: str, **fields) -> str:
        nonlocal last, n, now
        n += 1
        now += 4000
        entry_id = f"{n:08x}"
        if "message" in fields:
            fields["message"]["timestamp"] = int(now)
        stamp = time.strftime("%Y-%m-%dT%H:%M:%S", time.gmtime(now / 1000)) + ".000Z"
        rows.append({"type": kind, "id": entry_id, "parentId": last, "timestamp": stamp, **fields})
        last = entry_id
        return entry_id

    def user(text):
        return add("message", message={"role": "user", "content": [{"type": "text", "text": text}]})

    def assistant(*content, stop="toolUse", ms=3000):
        add("message", message={"role": "assistant", "content": list(content), "api": "anthropic-messages",
                                "provider": "anthropic", "model": "claude-sonnet-5-5", "usage": usage,
                                "stopReason": stop, "durationMs": ms, "thinkingLevel": "medium"})

    def call(cid, name, **args):
        return {"type": "toolCall", "id": cid, "name": name, "arguments": args}

    def result(cid, name, text, error=False, ms=40, details=None):
        message = {"role": "toolResult", "toolCallId": cid, "toolName": name,
                   "content": [{"type": "text", "text": text}], "isError": error, "durationMs": ms}
        if details:
            message["details"] = details
        add("message", message=message)

    think = lambda text: {"type": "thinking", "thinking": text}
    say = lambda text: {"type": "text", "text": text}

    add("model_change", provider="anthropic", modelId="claude-sonnet-5-5")
    add("thinking_level_change", thinkingLevel="medium")
    user("先熟悉一下这个项目")
    assistant(say("这是一个读取 JSON 配置的小型 TypeScript 库。"), stop="stop")
    kept = user("loadConfig 读不到默认值，帮我修一下")
    rows.insert(len(rows) - 1, None)  # 压缩记录排在它保留的第一条消息之前
    rows[-2] = {"type": "compaction", "id": "c0000001", "parentId": rows[-3]["id"], "timestamp": rows[-1]["timestamp"],
                "summary": "## Goal\n熟悉项目结构。\n\n## Progress\n- 已确认这是读取 JSON 配置的 TypeScript 库",
                "firstKeptEntryId": kept, "tokensBefore": 48210, "details": {"readFiles": [], "modifiedFiles": []}}
    rows[-1]["parentId"] = "c0000001"

    assistant(think("The loader probably returns the parsed file as is. Look at the source and the tests first."),
              say("先看看加载逻辑和现有测试。"),
              call("t1", "bash", command="rg -n 'loadConfig' src test | head -20"),
              call("t2", "read", path="src/config.ts"),
              call("t3", "bash", command="npm test -- --grep config 2>&1 | tail -5"))
    result("t1", "bash", "src/config.ts:12:export function loadConfig(path: string): Config {\n"
           "src/index.ts:3:import { loadConfig } from \"./config.ts\";\ntest/config.test.ts:8:  const config = loadConfig(fixture);\n"
           "test/config.test.ts:15:  assert.equal(loadConfig(empty).retries, 3);", ms=310)
    result("t2", "read", "import { readFileSync } from \"node:fs\";\n\nexport function loadConfig(path: string): Config {\n"
           "  const raw = readFileSync(path, \"utf-8\");\n  return JSON.parse(raw);\n}\n", ms=3)
    result("t3", "bash", "  1 failing\n\n  1) config defaults\n     AssertionError: undefined == 3\n\n\nCommand exited with code 1",
           error=True, ms=2100)
    assistant(think("JSON.parse result is returned without DEFAULTS. Merge them, and rename timeout while here."),
              call("t4", "edit", path="src/config.ts", edits=[
                  {"oldText": "  return JSON.parse(raw);", "newText": "  const parsed = JSON.parse(raw);\n  return { ...DEFAULTS, ...parsed };"},
                  {"oldText": "  timeout: 30,", "newText": "  timeoutMs: 30_000,"}]))
    result("t4", "edit", "Successfully replaced 2 block(s) in src/config.ts.", ms=4,
           details={"diff": DIFF, "firstChangedLine": 14})
    assistant(call("t5", "write", path="docs/config.md", content=NOTES),
              call("t6", "bash", command="npm test 2>&1 | tail -3"))
    result("t5", "write", "Successfully wrote 162 bytes to docs/config.md", ms=2)
    result("t6", "bash", "  14 passing (212ms)\n  0 failing\n", ms=1900)
    assistant(say(REPLY), stop="stop", ms=5200)

    # pi-tidy 在一轮结束时写入的计时记录；没有它，摘要行的耗时显示为「—」。
    def key(message):
        if message["role"] == "toolResult":
            return f"tool:{message['toolCallId']}"
        return f"{message['role']}:{message['timestamp']}:{message.get('provider', '')}:{message.get('model', '')}"

    run = [row["message"] for row in rows[next(i for i, row in enumerate(rows) if row["id"] == kept):]]
    add("custom", customType="pi-tidy:turn", data={
        "keys": [key(message) for message in run], "startedAt": run[0]["timestamp"],
        "endedAt": run[-1]["timestamp"] + 5200, "outcome": "completed",
        "toolMs": sum(message["durationMs"] for message in run if message["role"] == "toolResult")})

    header = {"type": "session", "version": 3, "id": "00000000-0000-7000-8000-000000000001",
              "timestamp": rows[0]["timestamp"], "cwd": str(WORK)}
    path.write_text("".join(json.dumps(row, ensure_ascii=False) + "\n" for row in [header, *rows]))


# ── 预览进程 ──────────────────────────────────────────────────────────────────

class Preview:
    """pty 里的一个 pi。每次改配置都重启它：pi-tidy 只在启动时读配置。"""

    def __init__(self):
        self.cond = threading.Condition()
        self.gen, self.buf, self.pid, self.fd = 0, bytearray(), None, None
        self.size = (40, 110)

    def start(self, tidy: dict) -> None:
        self.stop()
        agent = WORK / "agent"
        agent.mkdir(exist_ok=True)
        settings = {"theme": read_settings().get("theme", "dark"), "quietStartup": True,
                    "enableInstallTelemetry": False, "tidy": tidy}
        (agent / "settings.json").write_text(json.dumps(settings))
        build_session(WORK / "session.jsonl")
        argv = ["pi", "--session", str(WORK / "session.jsonl"), "--no-extensions", "-e", str(TIDY_DIR / "src/index.ts"),
                "--no-skills", "--no-context-files", "--no-prompt-templates", "--no-mcp", "--offline"]
        env = {**os.environ, "PI_CODING_AGENT_DIR": str(agent), "TERM": "xterm-256color", "COLORTERM": "truecolor",
               # 占位密钥：让 pi 认为有可用模型，不显示「No models available」；预览里不发请求。
               "ANTHROPIC_API_KEY": "preview-only"}
        for name in ("TMUX", "CLAUDECODE", "NO_COLOR"):
            env.pop(name, None)
        pid, fd = pty.fork()
        if pid == 0:
            os.chdir(WORK)
            os.execvpe(argv[0], argv, env)
        with self.cond:
            self.gen += 1
            self.buf, self.pid, self.fd = bytearray(), pid, fd
            self.cond.notify_all()
        self.resize(*self.size)
        threading.Thread(target=self._pump, args=(fd, self.gen), daemon=True).start()

    def _pump(self, fd: int, gen: int) -> None:
        while True:
            try:
                data = os.read(fd, 65536)
            except OSError:
                data = b""
            with self.cond:
                if gen != self.gen or not data:
                    return
                self.buf += data
                self.cond.notify_all()

    def stop(self) -> None:
        if self.pid:
            for step in (lambda: os.kill(self.pid, signal.SIGKILL), lambda: os.waitpid(self.pid, 0), lambda: os.close(self.fd)):
                try:
                    step()
                except OSError:
                    pass
            self.pid = self.fd = None

    def resize(self, rows: int, cols: int) -> None:
        self.size = (max(5, min(rows, 300)), max(20, min(cols, 500)))
        if self.fd is not None:
            fcntl.ioctl(self.fd, termios.TIOCSWINSZ, struct.pack("HHHH", *self.size, 0, 0))

    def write(self, data: bytes) -> None:
        if self.fd is not None:
            os.write(self.fd, data)


preview = Preview()


# ── HTTP ──────────────────────────────────────────────────────────────────────

class Handler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def send(self, code: int, body: bytes, kind="application/json"):
        self.send_response(code)
        self.send_header("Content-Type", kind + "; charset=utf-8")
        self.send_header("Content-Length", str(len(body)))
        self.send_header("Cache-Control", "no-store")
        self.end_headers()
        self.wfile.write(body)

    def authorized(self, query) -> bool:
        local = self.headers.get("Host", "").split(":")[0] in ("127.0.0.1", "localhost")
        token = self.headers.get("X-Token") or (query.get("t") or [""])[0]
        return local and secrets.compare_digest(token, TOKEN)

    def do_GET(self):
        url = urlparse(self.path)
        query = parse_qs(url.query)
        if not self.authorized(query):
            return self.send(403, b"forbidden", "text/plain")
        if url.path == "/":
            return self.send(200, (HERE / "index.html").read_bytes(), "text/html")
        if url.path == "/api/state":
            settings = read_settings()
            state = {"schema": SCHEMA, "tidy": settings.get("tidy") or settings.get("toolbox") or {},
                     "colors": COLORS, "settingsPath": str(SETTINGS), "version": VERSION}
            return self.send(200, json.dumps(state).encode())
        if url.path == "/api/stream":
            return self.stream()
        self.send(404, b"not found", "text/plain")

    def stream(self):
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.send_header("Cache-Control", "no-store")
        self.end_headers()
        gen, sent = -1, 0
        try:
            while True:
                with preview.cond:
                    preview.cond.wait_for(lambda: preview.gen != gen or len(preview.buf) > sent, timeout=15)
                    reset = preview.gen != gen
                    if reset:
                        gen, sent = preview.gen, 0
                    chunk = bytes(preview.buf[sent:])
                    sent += len(chunk)
                if reset:
                    self.wfile.write(b"event: reset\ndata:\n\n")
                self.wfile.write(b"data: " + base64.b64encode(chunk) + b"\n\n" if chunk else b": ping\n\n")
                self.wfile.flush()
        except OSError:
            pass

    def do_POST(self):
        url = urlparse(self.path)
        if not self.authorized({}):
            return self.send(403, b"forbidden", "text/plain")
        try:
            body = json.loads(self.rfile.read(int(self.headers.get("Content-Length", 0))) or b"{}")
            if url.path == "/api/preview":
                if "rows" in body:
                    preview.resize(int(body["rows"]), int(body["cols"]))
                preview.start(body["tidy"])
            elif url.path == "/api/input":
                preview.write(body["data"].encode("latin-1") if body.get("binary") else body["data"].encode())
            elif url.path == "/api/resize":
                preview.resize(int(body["rows"]), int(body["cols"]))
            elif url.path == "/api/save":
                save_tidy(body["tidy"])
            else:
                return self.send(404, b"not found", "text/plain")
            self.send(200, b"{}")
        except Exception as error:
            self.send(400, json.dumps({"error": str(error)}).encode())


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--port", type=int, default=8737)
    parser.add_argument("--no-open", action="store_true")
    options = parser.parse_args()
    if not TIDY_DIR.exists() or not shutil.which("pi"):
        sys.exit(f"需要 pi 和已安装的 pi-tidy（{TIDY_DIR}）：pi install npm:pi-tidy")

    SCHEMA = parse_schema((TIDY_DIR / "README.md").read_text())
    # 说明文字的中文翻译；README 新增而这里没有的键显示英文原文。
    zh = json.loads((HERE / "zh.json").read_text())
    for item in SCHEMA:
        item.update(zh.get(item["key"], {}))
    VERSION = json.loads((TIDY_DIR / "package.json").read_text())["version"]
    COLORS = theme_colors()
    assert SCHEMA, "README 的 Configuration 表格解析为空，pi-tidy 的文档格式变了"
    if missing := source_keys((TIDY_DIR / "src/config.ts").read_text()) - {item["key"] for item in SCHEMA}:
        print(f"注意：源码中有 README 未列出的配置项，界面里不会出现：{sorted(missing)}")

    server = ThreadingHTTPServer(("127.0.0.1", options.port), Handler)
    server.daemon_threads = True
    url = f"http://127.0.0.1:{options.port}/?t={TOKEN}"
    print(f"pi-tidy {VERSION} · {len(SCHEMA)} 个配置项 · {SETTINGS}\n{url}\nCtrl+C 退出")
    if not options.no_open:
        webbrowser.open(url)
    signal.signal(signal.SIGTERM, lambda *_: sys.exit(0))  # 让 finally 清理临时目录
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        preview.stop()
        shutil.rmtree(WORK, ignore_errors=True)
