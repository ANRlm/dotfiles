"""Isolated integration check for the compiled fm-todos Go binary using a real PTY."""
import fcntl
import hashlib
import os
from pathlib import Path
import pty
import re
import select
import signal
import struct
import subprocess
import tempfile
import termios
import time

COMMAND = Path(__file__).resolve().with_name("fm-todos")


def write_queue(home, active="", queued="", done=""):
    (home / "data/backlog.md").write_text(
        f"# Backlog\n\n## In flight\n{active}\n## Queued\n{queued}\n## Done\n{done}\n"
    )


def hashes(root):
    return {p: hashlib.sha256(p.read_bytes()).digest()
            for p in root.rglob("*") if p.is_file()}


ANSI_RE = re.compile(rb"\x1b\[[0-9;?]*[A-Za-z]")


def wait_screen(fd, token, timeout=20, raw=False):
    data = b""
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if select.select([fd], [], [], 0.25)[0]:
            data += os.read(fd, 65536)
            haystack = data if raw else ANSI_RE.sub(b"", data)
            if token in haystack:
                return haystack
    raise AssertionError((token, data if raw else ANSI_RE.sub(b"", data)))


with tempfile.TemporaryDirectory() as directory:
    root = Path(directory)
    main, mate = root / "main", root / "mate"
    for home in (main, mate):
        (home / "data").mkdir(parents=True)
        (home / "state").mkdir()
    (main / "data/secondmates.md").write_text(
        f"- crew - Demo (home: {mate}; scope: Demo; projects: demo; added 2026-12-01)\n")
    write_queue(
        main,
        queued="- [ ] t1 - 修复登录超时 (hold: 等待确认) (hold-kind: captain)\n"
               "- [ ] q1 - 后续优化 (blocked-by: t1)",
        done="\n".join(f"- [x] d{i} - closed{i:02} (done 2026-11-{i:02})" for i in range(1, 12)) + "\n"
             "- [x] cap1 - 纯决策关闭项 (done 2026-12-02) (hold: 已回答) (hold-kind: captain)",
    )
    write_queue(
        mate,
        active="- [ ] t1 - 第二队任务 https://github.com/org/repo/pull/99 (repo: demo) (kind: ship)",
        done="- [x] d1 - latest (done 2026-12-01)",
    )
    env = dict(os.environ, FM_HOME=str(main), TERM="xterm-256color")
    before = hashes(root)

    def once():
        return subprocess.run([COMMAND, "--once"], env=env, capture_output=True, text=True)

    result = once()
    assert result.returncode == 0, result
    assert "crew · 第二队任务" in result.stdout and "main · 修复登录超时" in result.stdout, result
    assert "main · 后续优化" in result.stdout, result
    assert "纯决策关闭项" not in result.stdout, result
    assert (result.stdout.index("Need You  ")
            < result.stdout.index("Underway  ")
            < result.stdout.index("Charted Next  ")
            < result.stdout.index("Landed  "))
    assert "等待确认" in result.stdout and "Landed  10" in result.stdout
    assert "closed02" not in result.stdout and "latest" in result.stdout
    # Strictly read-only guarantee
    assert before == hashes(root)

    master, slave = pty.openpty()

    def resize(rows, cols):
        fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))

    resize(16, 56)
    proc = subprocess.Popen([COMMAND], env=env, stdin=slave, stdout=slave, stderr=slave)
    try:
        frame = wait_screen(master, "修复登录超时".encode())
        if "第二队任务".encode() not in frame:
            wait_screen(master, "第二队任务".encode())

        # Unfold Landed with '4' so list exceeds 16 rows, return to top, then test SGR 1006 wheel scroll
        os.write(master, b"4")
        wait_screen(master, "▾ LANDED".encode())
        os.write(master, b"g")
        wait_screen(master, "1–".encode())
        os.write(master, b"\x1b[<65;10;10M")
        wait_screen(master, "4–".encode())
        os.write(master, b"\x1b[<64;10;10M")
        wait_screen(master, "1–".encode())
        # Fold Landed back with '4'
        os.write(master, b"4")
        wait_screen(master, "▸ LANDED".encode())

        # Press 'g' to go to top header, 'j' to first card, Enter expands detail, 'c' folds Need You, Enter unfolds
        os.write(master, b"g")
        wait_screen(master, "▎ ▾ NEED YOU".encode())
        os.write(master, b"j")
        wait_screen(master, "▎  待拍板".encode())
        os.write(master, b"\r")
        wait_screen(master, "Enter 收起".encode())
        os.write(master, b"c")
        wait_screen(master, "▸ NEED YOU".encode())
        os.write(master, b"\r")
        wait_screen(master, "▾ NEED YOU".encode())

        # Search with '/' filters live and Esc clears
        os.write(master, b"/")
        wait_screen(master, "确认".encode())
        os.write(master, "第二队".encode())
        wait_screen(master, b"1/13")
        os.write(master, b"\x1b")
        wait_screen(master, "修复登录超时".encode())

        # Switch tabs: all -> main -> crew
        os.write(master, b"l")
        wait_screen(master, "▸ UNDERWAY".encode())
        os.write(master, b"l")
        wait_screen(master, b"#99")

        # Wide 2-column resize and narrow resize + refresh
        resize(24, 120)
        proc.send_signal(signal.SIGWINCH)
        wait_screen(master, "CHARTED NEXT".encode())
        os.write(master, b"h")  # back to main
        resize(12, 32)
        proc.send_signal(signal.SIGWINCH)
        write_queue(main, active="- [ ] moved - REFRESHED")
        os.write(master, b"r")
        wait_screen(master, b"REFRESHED")

        os.write(master, b"q")
        wait_screen(master, b"\x1b[?1049l", 5, raw=True)
        os.close(slave)
        slave = None
        os.close(master)
        master = None
        assert proc.wait(timeout=3) == 0
    finally:
        if proc.poll() is None:
            proc.kill()
            proc.wait()
        if slave is not None:
            os.close(slave)
        if master is not None:
            os.close(master)

    result = once()
    assert "修复登录超时" not in result.stdout and "REFRESHED" in result.stdout
    (mate / ".fm-secondmate-home").write_text("crew\n")
    (mate / "data/backlog.md").unlink()
    result = once()
    assert result.returncode == 0 and "REFRESHED" in result.stdout
    assert not (mate / "data/backlog.md").exists()
    (mate / "state/ongoing.meta").write_text("kind=ship\n")
    result = once()
    assert result.returncode == 1 and "crew · Missing data/backlog.md" in result.stdout and "REFRESHED" in result.stdout

print("PASS: Go Bubble Tea fm-todos (two-stage load, SGR wheel scroll, inline detail, live search, tabs, wide/narrow PTY, read-only, partial failure)")
