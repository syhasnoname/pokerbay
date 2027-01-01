"""Black-box process checks, using an isolated data directory."""
import subprocess
import tempfile
from pathlib import Path
import time


def start(path, mode):
    proc = subprocess.Popen(['bin/pokerbay','--host','127.0.0.1','--port','0','--data-dir',path,'--mode',mode],
                            stdout=subprocess.PIPE,text=True)
    assert "房间入口" in proc.stdout.readline()
    invite = proc.stdout.readline().split('#join=')[1].strip()
    time.sleep(.08)
    return proc,invite


def stop(proc, crash=False):
    if crash:
        proc.kill()
    else:
        proc.terminate()
    status = proc.wait(timeout=6)
    assert crash or status == 0


with tempfile.TemporaryDirectory() as root:
    for mode in ('temporary','persistent'):
        proc,first = start(root,mode)
        stop(proc,True)
        proc,resumed = start(root,mode)
        stop(proc)
        assert resumed == first
        proc,again = start(root,mode)
        stop(proc)
        assert (again == first) == (mode == 'persistent')
    assert not list(Path(root).glob("temporary.db*"))
    db = Path(root) / 'room.db'
    db.rename(Path(root) / "detached.db")
    missing = subprocess.run(["bin/pokerbay","--port","0","--mode","persistent","--data-dir",root],
                             capture_output=True,timeout=5)
    assert missing.returncode != 0 and not db.exists()

# On Linux, terminate only the worker and observe the supervisor's replacement.
if Path("/proc/self").exists():
    with tempfile.TemporaryDirectory() as root:
        import os
        import signal
        import select
        proc = subprocess.Popen(['bin/pokerbay','--host','127.0.0.1','--port','0','--supervise','--data-dir',root],
                                stdout=subprocess.PIPE,text=True)
        try:
            def invitation():
                assert select.select([proc.stdout],[],[],8)[0]
                assert '房间入口' in proc.stdout.readline()
                invite = proc.stdout.readline().split('#join=')[1].strip()
                proc.stdout.readline()
                return invite
            before = invitation()
            time.sleep(.1)
            child = int(Path(f"/proc/{proc.pid}/task/{proc.pid}/children").read_text().strip() or
                        next(p.read_text() for p in Path(f"/proc/{proc.pid}/task").glob("*/children") if p.read_text().strip()))
            os.kill(child,signal.SIGKILL)
            assert invitation() == before
        finally:
            stop(proc)
