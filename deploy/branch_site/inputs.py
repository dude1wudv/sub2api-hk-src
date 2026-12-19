"""Interactive root-only input on the deployment host. No arguments or echo."""
import getpass
import json
import os
from pathlib import Path
import re
import sys
import tempfile

CONFIG = Path("/etc/sub2api-branch")
INPUTS = CONFIG / "inputs.json"


def validate(data):
    addresses = [data[k] for k in ("owner", "operator", "reserved")]
    if len(set(addresses)) != 3 or any(
        not re.fullmatch(r"[a-z0-9_.+%-]+@[a-z0-9.-]+\.[a-z]{2,}", addr)
        or len(addr) > 254 for addr in addresses
    ):
        raise ValueError("Three distinct, valid email addresses required.")
    password = data["password"]
    if not (password.strip() and len(password) >= 12 and len(password.encode()) <= 72) or any(
        v in password for v in ("\0", "\r", "\n", "{{", "}}")
    ):
        raise ValueError("Password must contain at least 12 characters, at most 72 bytes.")


def main():
    if os.geteuid() or not sys.stdin.isatty() or not sys.stderr.isatty():
        sys.exit("Run interactively on HK as root.")
    os.umask(0o077)
    CONFIG.mkdir(mode=0o700, exist_ok=True)
    if CONFIG.is_symlink() or CONFIG.stat().st_uid or CONFIG.stat().st_mode & 0o077:
        sys.exit("Unsafe configuration directory.")
    if INPUTS.exists():
        sys.exit("Inputs already present. No changes.")
    data = {}
    for field, prompt in (("owner", "Your branch admin email"),
                          ("operator", "Operator's main-site email"),
                          ("reserved", "Customer email to reserve only")):
        data[field] = getpass.getpass(prompt + " (hidden): ").strip().lower()
        if data[field] != getpass.getpass("Repeat email: ").strip().lower():
            sys.exit("Email mismatch.")
    data["password"] = getpass.getpass("Your temporary password: ")
    if data["password"] != getpass.getpass("Repeat password: "):
        sys.exit("Password mismatch.")
    try:
        validate(data)
    except ValueError as exc:
        sys.exit(str(exc))
    with tempfile.NamedTemporaryFile(mode="w", dir=CONFIG) as tmp:
        json.dump(data, tmp)
        tmp.flush()
        os.fsync(tmp.fileno())
        os.link(tmp.name, INPUTS)
    print("Inputs saved on HK. No accounts modified.")


if __name__ == "__main__":
    main()
