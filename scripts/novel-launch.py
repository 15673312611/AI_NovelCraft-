"""Linux launcher. Run from the existing backend working directory."""
import hashlib
import json
import os
from pathlib import Path
import re
import select
import signal
import socket
import subprocess
import sys
import time

home = Path(".novel")
state = home / "versions.json"
control = str(home / "control.sock")
children = []
stopping = False


def save(versions):
    tmp = state.with_suffix(".tmp")
    tmp.write_text(json.dumps(versions))
    tmp.replace(state)


def stage(digest):
    if not re.fullmatch("[0-9a-f]{64}", digest):
        raise ValueError("invalid SHA256")
    upload = home / (digest + ".part")
    if hashlib.sha256(upload.read_bytes()).hexdigest() != digest:
        raise ValueError("upload checksum mismatch")
    upload.chmod(0o700)
    upload.replace(home / digest)
    return digest


def launch(listener, version):
    read, write = os.pipe()
    fd = listener.fileno()
    try:
        proc = subprocess.Popen([str(home / version)], stdin=subprocess.PIPE,
            env=dict(os.environ, NOVEL_LISTEN_FD=str(fd), NOVEL_READY_FD=str(write)),
            pass_fds=(fd, write))
    finally:
        os.close(write)
    try:
        if not select.select([read], [], [], 90)[0] or os.read(read, 1) != b"R":
            raise RuntimeError("startup failed, check Baota logs")
        if stopping:
            raise RuntimeError("stopping")
        proc.stdin.write(b"G")
        proc.stdin.close()
        time.sleep(1)
        if proc.poll() is not None:
            raise RuntimeError("new process exited")
        children.append(proc)
        return proc
    except Exception:
        if proc.poll() is None:
            proc.terminate()
            try:
                proc.wait(5)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()
        raise
    finally:
        os.close(read)


def stop(*_):
    global stopping
    stopping = True


def serve(port):
    signal.signal(signal.SIGTERM, stop)
    signal.signal(signal.SIGINT, stop)
    listener = socket.socket()
    listener.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
    listener.bind(("127.0.0.1", port))
    listener.listen(512)
    versions = json.loads(state.read_text())
    try:
        active = launch(listener, versions[0])
    except Exception:
        if stopping or len(versions) < 2:
            raise
        active = launch(listener, versions[1])
        versions = versions[1:]
        save(versions)
        print("startup failed, restored previous release", file=sys.stderr)
    sock = socket.socket(socket.AF_UNIX)
    if os.path.exists(control):
        os.unlink(control)
    sock.bind(control)
    sock.listen(1)
    sock.settimeout(1)
    while not stopping:
        children[:] = [p for p in children if p.poll() is None]
        if active.poll() is not None:
            if len(versions) < 2:
                raise RuntimeError("backend exited, restart launcher")
            active = launch(listener, versions[1])
            versions = versions[1:]
            save(versions)
            print("backend exited, restored previous release", file=sys.stderr)
        try:
            conn, _ = sock.accept()
        except socket.timeout:
            continue
        with conn:
            conn.settimeout(5)
            try:
                cmd = conn.makefile("rb").readline(128).decode().strip()
                if cmd == "rollback":
                    if len(versions) < 2:
                        raise ValueError("no previous release")
                    target = versions[1]
                else:
                    target = stage(cmd)
                if target != versions[0]:
                    new = launch(listener, target)
                    try:
                        save([target, versions[0]])
                    except Exception:
                        new.terminate()
                        raise
                    active.terminate()
                    active = new
                    expired = versions[1:]
                    versions = [target, versions[0]]
                    for old in expired:
                        if old not in versions:
                            try:
                                (home / old).unlink()
                            except OSError as exc:
                                print(exc, file=sys.stderr)
                reply = "OK " + target[:12]
            except Exception as exc:
                reply = "ERROR " + str(exc)
            try:
                conn.sendall(reply.encode())
            except OSError:
                pass  # An SSH disconnect does not cancel an accepted deployment.


if __name__ == "__main__":
    action = sys.argv[1]
    if not Path(".env").is_file():
        sys.exit("missing .env in working directory")
    if action == "serve":
        try:
            serve(int(sys.argv[2]))
        finally:
            for child in children:
                child.terminate()
            for child in children:
                child.wait()
    elif action == "init":
        if state.exists():
            sys.exit("already initialized")
        save([stage(sys.argv[2])])
    else:
        with socket.socket(socket.AF_UNIX) as client:
            client.settimeout(110)
            try:
                client.connect(control)
            except (ConnectionRefusedError, FileNotFoundError):
                sys.exit("launcher offline, check Baota process and working directory")
            client.sendall((action + "\n").encode())
            result = client.makefile("rb").read().decode()
            if not result.startswith("OK "):
                sys.exit(result or "launcher disconnected")
            print(result)
