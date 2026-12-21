#!/usr/bin/python3 -I
"""Host-side enrollment for one closed event. No network API or public signup."""
import base64
import binascii
import datetime
import fcntl
import hashlib
import os
from pathlib import Path
import pwd
import grp
import re
import socket
import subprocess
import sys
import tempfile
import time

ROOT = Path("/etc/smartcar-guests")
ACTIVE = ROOT / "active"
LEDGER = ROOT / "ledger"
KEYS = ROOT / "keys"
GROUP = "sc-entrants"
NAME = "scg"
PORT = 18090
VALID = re.compile(r"[0-9a-f]{12}")
HEADER = b"\x00\x00\x00\x0bssh-ed25519\x00\x00\x00\x20"


def check(test, message):
    if not test:
        raise ValueError(message)


def public_key(data):
    # Input is never a path, a command, an authorized_keys option or a comment.
    match = re.fullmatch(rb"ssh-ed25519 ([A-Za-z0-9+/]{68})(?:\r?\n)?", data)
    check(match, "Expected a single Ed25519 public key")
    binary = base64.b64decode(match[1], validate=True)
    check(binary.startswith(HEADER) and len(binary) == 51 and any(binary[-32:]),
          "Bad SSH wire format")
    return hashlib.sha256(binary).hexdigest()[:12], "ssh-ed25519 " + match[1].decode("ascii")


def address(device):
    check(VALID.fullmatch(device), "Invalid device ID")
    a, b, c = bytes.fromhex(device[:6])
    return f"127.{64 + c % 64}.{a}.{b}"


def deadline():
    return int((ROOT / "expires").read_text(encoding="ascii").strip())


def make_entry(device, key, until):
    expiry = datetime.datetime.fromtimestamp(until, datetime.timezone.utc).strftime("%Y%m%d%H%M%SZ")
    return (f'restrict,port-forwarding,permitopen="{address(device)}:{PORT}",'
            f'expiry-time="{expiry}",command="/usr/sbin/nologin" {key}')


def write_atomic(path, data, mode):
    fd, tmp = tempfile.mkstemp(dir=path.parent)
    try:
        with os.fdopen(fd, "w", encoding="ascii") as f:
            f.write(data + "\n")
            os.fchmod(fd, mode)
            f.flush()
            os.fsync(fd)
        os.replace(tmp, path)
    finally:
        Path(tmp).unlink(missing_ok=True)


def identities():
    return sorted(p.name for p in LEDGER.iterdir() if VALID.fullmatch(p.name))


def owned_user(device, create=False):
    name = NAME + device
    gid = grp.getgrnam(GROUP).gr_gid
    try:
        info = pwd.getpwnam(name)
    except KeyError:
        if not create:
            return None
        subprocess.run(["/usr/sbin/useradd", "--system", "-M", "-N", "-g", GROUP,
                        "-d", "/nonexistent/" + name, "-s", "/usr/sbin/nologin",
                        "-c", "Smartcar participant " + device, name], check=True)
        info = pwd.getpwnam(name)
    check(info.pw_uid > 0 and info.pw_gid == gid and
          info.pw_shell == "/usr/sbin/nologin" and info.pw_dir == "/nonexistent/" + name and
          set(os.getgrouplist(name, gid)) == {gid}, "Not a managed participant account")
    return info


def revoke(device):
    check(VALID.fullmatch(device) and (LEDGER / device).is_file(), "Unknown device")
    (KEYS / (NAME + device)).unlink(missing_ok=True)
    (ACTIVE / device).unlink(missing_ok=True)
    info = owned_user(device)
    if info:
        # Stop the SSH workers of this restricted, non-interactive UID only.
        result = subprocess.run(["/usr/bin/pkill", "-TERM", "-u", str(info.pw_uid),
                                 "-x", "sshd|sshd-session"])
        check(result.returncode in (0, 1), "Unable to end participant session")


def approve(data):
    until = deadline()
    check(time.time() < until, "This event has ended")
    device, key = public_key(data)
    check(key != (ROOT / "owner.pub").read_text(encoding="ascii").strip(),
          "The owner key cannot be enrolled")
    ledger = LEDGER / device
    # Never reassign a guest's private address to a different key.
    if ledger.exists():
        check(ledger.read_text(encoding="ascii").strip() == key, "Device ID conflict")
    else:
        check(all(address(i) != address(device) for i in identities()),
              "Address collision, issue a new participant key")
        check(owned_user(device) is None, "Existing user collision")
        write_atomic(ledger, key, 0o600)
    owned_user(device, create=True)
    entry = make_entry(device, key, until)
    try:
        write_atomic(ACTIVE / device, "enabled", 0o600)
        for _ in range(30):
            try:
                with socket.create_connection((address(device), PORT), timeout=0.5) as s:
                    s.sendall(b"GET /readyz HTTP/1.1\r\nHost: 127.0.0.1:8090\r\nConnection: close\r\n\r\n")
                    if s.makefile("rb").readline(512).startswith(b"HTTP/1.1 204 "):
                        break
            except OSError:
                pass
            time.sleep(0.2)
        else:
            raise ValueError("Private web gateway is not ready")
        check(time.time() < until, "This event has ended")
        write_atomic(KEYS / (NAME + device), entry, 0o644)
    except Exception:
        revoke(device)
        raise
    print(device)


def main(argv):
    check(os.geteuid() == 0, "Administrator required")
    os.umask(0o077)
    with (ROOT / "lock").open("a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        if argv == ["approve"]:
            approve(sys.stdin.buffer.read(128))
        elif argv == ["list"]:
            if time.time() < deadline():
                for i in identities():
                    if (ACTIVE / i).is_file() and (KEYS / (NAME + i)).is_file():
                        print(i)
        elif len(argv) == 2 and argv[0] == "revoke":
            revoke(argv[1])
            print(argv[1])
        elif argv == ["expire"]:
            check(time.time() >= deadline(), "Not yet expired")
            for i in identities():
                if (ACTIVE / i).exists() or (KEYS / (NAME + i)).exists():
                    revoke(i)
        else:
            raise ValueError("Expected approve, list, revoke ID or expire")


if __name__ == "__main__":
    try:
        main(sys.argv[1:])
    except (OSError, ValueError, KeyError, binascii.Error, subprocess.SubprocessError) as exc:
        print(f"Enrollment failed: {exc}", file=sys.stderr)
        sys.exit(1)
