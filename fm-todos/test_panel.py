"""Integration check for fm-todos using a real PTY and strict read-only verification."""
import fcntl
import hashlib
import os
from pathlib import Path
import pty
import re
import select
import struct
import subprocess
import tempfile
import termios
import time

COMMAND = Path(__file__).resolve().with_name("fm-todos")
ANSI_RE = re.compile(rb"\x1b\[[0-9;?]*[A-Za-z]")


def write_queue(home, active="", queued="", done=""):
    (home / "data/backlog.md").write_text(
        f"# Backlog\n\n## In flight\n{active}\n## Queued\n{queued}\n## Done\n{done}\n"
    )


def hashes(root):
    return {
        p: hashlib.sha256(p.read_bytes()).digest()
        for p in root.rglob("*")
        if p.is_file()
    }


def wait_screen(fd, token, timeout=15, raw=False):
    data = b""
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if select.select([fd], [], [], 0.25)[0]:
            data += os.read(fd, 65536)
            clean = data if raw else ANSI_RE.sub(b"", data)
            if token in clean:
                return clean
    raise AssertionError((token, data if raw else ANSI_RE.sub(b"", data)))


with tempfile.TemporaryDirectory() as directory:
    root = Path(directory)
    main, mate = root / "main", root / "mate"
    for home in (main, mate):
        (home / "data").mkdir(parents=True)
        (home / "state").mkdir()
    (main / "data/secondmates.md").write_text(
        f"- crew - Demo (home: {mate}; scope: Demo Scope; projects: demo, repo2; added 2026-12-01)\n"
    )
    (main / "state/crew.meta").write_text("harness=pi\nmodel=gpt-6.2-astra\n")
    write_queue(main)
    write_queue(
        mate,
        active=(
            "- [ ] w1 - 修复登录超时 https://github.com/org/repo/pull/88 (repo: demo) (kind: ship)\n"
            "- [ ] w2 - 确认权限策略 (hold: 等拍板) (hold-kind: captain)\n"
        ),
        queued="- [ ] q1 - 后续优化 (blocked-by: w1)\n",
        done="- [x] d1 - 已上线修复 (done 2026-12-02)\n",
    )
    (mate / "state/w1.meta").write_text("harness=codex\n")
    (mate / "state/w2.meta").write_text("harness=agy\n")
    env = dict(os.environ, FM_HOME=str(main), TERM="xterm-256color")
    before = hashes(root)

    # 1. Verify --once renders all 4 tiers cleanly and never mutates state.
    res = subprocess.run([COMMAND, "--once", "--width", "124"], env=env, capture_output=True, text=True)
    assert res.returncode == 0, res.stderr
    clean = ANSI_RE.sub(b"", res.stdout.encode()).decode()
    assert "CAPTAIN" in clean and "FIRST MATE" in clean, clean
    assert "crew" in clean and "修复登录超时" in clean and "确认权限策略" in clean, clean
    assert before == hashes(root), "fm-todos mutated state directory!"

    # 2. Verify interactive PTY: Graph mode + Right Inspector + Space fold + 'm' switch to fm-todos List View + inline detail + quit.
    master, slave = pty.openpty()
    fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 38, 132, 0, 0))
    proc = subprocess.Popen([COMMAND], env=env, stdin=slave, stdout=slave, stderr=slave)
    try:
        frame = wait_screen(master, "CAPTAIN".encode())
        if "修复登录超时".encode() not in frame:
            wait_screen(master, "修复登录超时".encode())

        # Navigate to crew, press Enter to open rich Right-side Inspector (shows Demo Scope & 旗下 Worker)
        os.write(master, b"j")
        time.sleep(0.15)
        os.write(master, b"\r")
        wait_screen(master, "Demo Scope".encode())
        os.write(master, b"\r")
        time.sleep(0.15)

        # Space folds & unfolds crew branch
        os.write(master, b" ")
        wait_screen(master, "已折叠".encode())
        os.write(master, b" ")
        wait_screen(master, "修复登录超时".encode())

        # Single 'm' immediately switches to fm-todos-style vertical List View
        os.write(master, b"m")
        wait_screen(master, "NEED YOU".encode())
        wait_screen(master, "UNDERWAY".encode())

        # Enter expands inline detail in List View
        os.write(master, b"\r")
        wait_screen(master, "Enter 收起".encode())

        # File watcher: a backlog edit shows up well before the 15s fallback poll
        write_queue(
            mate,
            active=(
                "- [ ] w1 - 修复登录超时 https://github.com/org/repo/pull/88 (repo: demo) (kind: ship)\n"
                "- [ ] w2 - 确认权限策略 (hold: 等拍板) (hold-kind: captain)\n"
                "- [ ] w9 - 监听刷新验证 (repo: demo) (kind: ship)\n"
            ),
            queued="- [ ] q1 - 后续优化 (blocked-by: w1)\n",
            done="- [x] d1 - 已上线修复 (done 2026-12-02)\n",
        )
        before = hashes(root)
        t0 = time.monotonic()
        wait_screen(master, "监听刷新验证".encode(), timeout=10)
        assert time.monotonic() - t0 < 10
        # Second edit lands after every home is watched: must beat the 15s fallback poll.
        with open(mate / "data/backlog.md", "r+") as f:
            text = f.read().replace("## Queued\n", "## Queued\n- [ ] q2 - 二次监听验证\n")
            f.seek(0)
            f.write(text)
            f.truncate()
        before = hashes(root)
        t0 = time.monotonic()
        wait_screen(master, "二次监听验证".encode(), timeout=8)
        assert time.monotonic() - t0 < 8

        # Quit cleanly
        os.write(master, b"q")
        wait_screen(master, b"\x1b[?1049l", 5, raw=True)
        os.close(slave)
        slave = None
        os.close(master)
        master = None
        assert proc.wait(timeout=5) == 0
    finally:
        if proc.poll() is None:
            proc.kill()
            proc.wait()
        if slave is not None:
            os.close(slave)
        if master is not None:
            os.close(master)

    assert before == hashes(root), "Interactive PTY run mutated state directory!"
    print("ALL PTY & READ-ONLY CHECKS PASSED")
