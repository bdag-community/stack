#!/usr/bin/env python3
"""Check the RC1 archive against this PR, without installing or executing its contents."""
import argparse
import hashlib
from pathlib import Path
import shutil
import tarfile
import tempfile
import zipfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]
NAME = "bdag-community-v0.3.0-rc1-linux-amd64"
ARCHIVE = "d9f91aa602140743959479966c99f0793896cf0b68b4fda8fd30445c6a2eb06b"
SOURCE = "dadf826ad0411e5560894c39347a164272dbf2c4eef84f66a5bef5360b24d7db"


def digest(stream):
    return hashlib.file_digest(stream, "sha256").hexdigest()


def matching(actual, expected, name):
    if actual != expected:
        raise ValueError(f"Content differs for {name}")


def tracked_sources():
    result = {}
    for folder, destination in ((HERE / "runtime", "stack/runtime"),
                                (ROOT / "installer/bdagrig", "stack/installer/bdagrig")):
        for path in sorted(folder.rglob("*")):
            if path.is_symlink():
                raise ValueError(f"Unexpected symlink {path}")
            if path.is_file():
                name = destination + "/" + path.relative_to(folder).as_posix()
                if name != "stack/installer/bdagrig/README.md":
                    result[name] = path
    for name in ("portable", "UPGRADE.md", "check-install.py",
                 "test-pair-launcher.py", "test-wallet-startup.sh"):
        result["stack/" + name] = HERE / name
    for name in ("rebuild.sh", "assemble.py", "BUILD.md"):
        result[name] = HERE / name
    return result


def verify_source(stream, inputs):
    stream.seek(0)
    matching(digest(stream), SOURCE, "SOURCE.zip")
    stream.seek(0)
    with zipfile.ZipFile(stream) as archive:
        names = archive.namelist()
        if len(names) != 6212 or len(set(names)) != len(names):
            raise ValueError("Unexpected source inventory")
        supplied = {name.removeprefix("source/") for name in names
                    if name.startswith(("source/stack/runtime/", "source/stack/installer/bdagrig/"))}
        if supplied - inputs.keys() != {"stack/installer/bdagrig/README.md"}:
            raise ValueError("Missing runtime or installer file in checkout")
        for name, path in inputs.items():
            with archive.open("source/" + name) as upstream, path.open("rb") as local:
                matching(digest(local), digest(upstream), name)


def verify(path):
    inputs = tracked_sources()
    programs = {}
    for line in (HERE / "programs.sha256").read_text().splitlines():
        sha, name = line.split()
        item = name if name == "bdagrig" else "runtime/bin/" + name
        programs[item] = sha
    if len(programs) != 11:
        raise ValueError("Expected eleven programs")
    with path.open("rb") as raw:
        matching(digest(raw), ARCHIVE, "AMD64 archive")
        raw.seek(0)
        seen = set()
        with tarfile.open(fileobj=raw, mode="r|gz") as bundle:
            for member in bundle:
                if member.isdir():
                    continue
                if not member.isfile() or not member.name.startswith(NAME + "/"):
                    raise ValueError("Unexpected archive entry")
                key = member.name[len(NAME) + 1:]
                if key in seen:
                    raise ValueError(f"Duplicate entry {key}")
                seen.add(key)
                if key == "SOURCE.zip":
                    with tempfile.TemporaryFile() as tmp:
                        shutil.copyfileobj(bundle.extractfile(member), tmp, 1024 * 1024)
                        verify_source(tmp, inputs)
                elif key in programs:
                    matching(digest(bundle.extractfile(member)), programs[key], key)
        if "SOURCE.zip" not in seen or programs.keys() - seen:
            raise ValueError("Incomplete release")
    return len(inputs)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("archive", type=Path)
    try:
        count = verify(parser.parse_args().archive)
    except (OSError, ValueError, KeyError, tarfile.TarError, zipfile.BadZipFile) as err:
        raise SystemExit(f"Check failed: {err}")
    print(f"Matched AMD64 archive, SOURCE.zip, 11 programs and {count} reviewed source files.")
