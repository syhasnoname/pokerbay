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
