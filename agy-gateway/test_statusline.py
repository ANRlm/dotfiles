"""Exercise status-line redraws while the credential helper is stalled."""

import os
import subprocess
import tempfile
import time
from pathlib import Path


script = Path(__file__).with_name("statusline-cchost.sh").resolve()
with tempfile.TemporaryDirectory() as directory:
    root = Path(directory)
    env = {**os.environ, "HOME": directory}
    helper = root / ".local/bin/claudecode-cchost-api-key-helper"
    helper.parent.mkdir(parents=True)
    helper.write_text('#!/bin/sh\necho $$ >> "$HOME/calls"\nexec /bin/sleep 30\n')
    helper.chmod(0o700)
    cache = root / "Library/Caches/agy-cchost/gemini.txt"

    def redraw():
        return subprocess.check_output(
            [script], input="{}", text=True, env=env, timeout=2
        )

    assert redraw().strip() == "quota unavailable"
    cache.write_text("cchost Gemini #1 · 5h 75% · 7d 61%\n")
    past = time.time() - 600
    os.utime(cache, (past, past))
    for _ in range(3):
        rendered = redraw()
        assert rendered.splitlines() == ["#1 · 5h 75% · 7d 61%", "cached 10m ago"]
    calls = root / "calls"
    deadline = time.monotonic() + 7
    while time.monotonic() < deadline:
        if calls.exists() and calls.read_text().strip():
            try:
                os.kill(int(calls.read_text().splitlines()[0]), 0)
            except ProcessLookupError:
                break
        time.sleep(0.05)
    else:
        raise AssertionError("stalled helper did not exit within its timeout")
    assert len(calls.read_text().splitlines()) == 1
    assert "7d 61%" in redraw()
