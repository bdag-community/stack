#!/usr/bin/env python3
"""Compare the patch against the source ZIPs from both Linux AMD64 tarballs.

Usage: python3 -IB verify-patch.py /path/to/original/SOURCE.zip /path/to/patch/SOURCE.zip
Never executes a release program. Requires Python 3.11+ and GNU patch.
"""
from pathlib import Path, PurePosixPath
import hashlib
import os
import subprocess
import sys
import tempfile
import zipfile

HERE = Path(__file__).resolve().parent
BEFORE = "dadf826ad0411e5560894c39347a164272dbf2c4eef84f66a5bef5360b24d7db"
AFTER = "0f03e36a8d9085c23c6281964d88a8d3d39f2deeff836dbcb6c227dc48a9e7c3"
PATCH = "183fbf745db39f9d2bcda789625981fc6993b3bb02971e206f552805c43d5177"


def require(value, reason):
    if not value:
        raise SystemExit(reason)


def sha(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def read_source(filename, expected, dest=None):
    items = {}
    with filename.open("rb") as handle:
        require(hashlib.file_digest(handle, "sha256").hexdigest() == expected,
                "Unexpected source digest for " + str(filename))
        handle.seek(0)
        with zipfile.ZipFile(handle) as archive:
            for entry in archive.infolist():
                parts = PurePosixPath(entry.filename).parts
                require(len(parts) >= 2 and parts[0] == "source" and ".." not in parts
                        and entry.filename == "/".join(parts) and "\\" not in entry.filename
                        and not entry.is_dir() and entry.external_attr >> 28 == 8,
                        "Unexpected source path or type")
                key = "/".join(parts[1:])
                require(key not in items, "Duplicate source path")
                raw = archive.read(entry)
                items[key] = hashlib.sha256(raw).hexdigest()
                if dest is not None:
                    path = dest / key
                    path.parent.mkdir(parents=True, exist_ok=True)
                    with path.open("xb") as out:
                        out.write(raw)
    return items


def main():
    if len(sys.argv) != 3:
        raise SystemExit(__doc__)
    os.umask(0o077)
    delta = (HERE / "RC1-to-RC1.1.patch").read_bytes()
    require(hashlib.sha256(delta).hexdigest() == PATCH, "Unexpected patch digest")
    with tempfile.TemporaryDirectory() as tmp:
        source = Path(tmp)
        before = read_source(Path(sys.argv[1]), BEFORE, source)
        expected = read_source(Path(sys.argv[2]), AFTER)
        subprocess.run(["patch", "--batch", "--fuzz=0", "-p1"], input=delta,
                       cwd=source, check=True, stdout=subprocess.DEVNULL)
        paths = list(source.rglob("*"))
        require(all(not p.is_symlink() for p in paths), "Unexpected link")
        actual = {p.relative_to(source).as_posix(): sha(p) for p in paths if p.is_file()}
        require(actual == expected, "The patched source differs from RC1.1")
        print(f"Verified {len(before)} RC1 inputs and {len(actual)} RC1.1 outputs.")


if __name__ == "__main__":
    main()
