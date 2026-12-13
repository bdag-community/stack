"""Read public release files anonymously. Requires a separately reviewed inventory."""
import hashlib
import json
from pathlib import Path
import re
import subprocess
import sys

import check


def assets(version, policy):
    check.version_path(version)
    stack = "stack-" + version
    cli = "bdagrig-" + version
    result = {stack: {"bootstrap.sh", "release-key.pem", "release-auth-manifest.json",
                      "release-auth-manifest.json.sig", "bdag-community-" + stack + "-source.zip"},
              cli: set()}
    for cpu in policy["targets"]:
        for tag, filename in ((stack, "pool-stack-docker-"+stack+"-"+cpu+".zip"),
                              (cli, cli+"-"+cpu+".tar.gz")):
            result[tag].update((filename, filename+".sha256"))
    return result


def download_hash(url):
    # Do not load curl configuration, GitHub CLI, .netrc or API credentials.
    cmd = ["curl", "--disable", "--fail", "--silent", "--show-error", "--location",
           "--proto", "=https", "--proto-redir", "=https", "--connect-timeout", "30",
           "--max-time", "1800", url]
    with subprocess.Popen(cmd, stdout=subprocess.PIPE, stdin=subprocess.DEVNULL) as child:
        digest = hashlib.file_digest(child.stdout, "sha256").hexdigest()
        check.require(child.wait() == 0, "anonymous download failed for " + url)
    return digest


def verify(version, policy, approved, fetch=download_hash):
    checks = assets(version, policy)
    check.require(policy["destination"] == "bdag-community/bdag-stack-releases", "destination differs")
    check.require(set(approved) == set(checks), "tag inventory differs")
    for tag, files in checks.items():
        check.require(set(approved[tag]) == files, "file inventory differs for " + tag)
        for name in files:
            expected = approved[tag][name]
            check.require(isinstance(expected, str) and re.fullmatch(check.DIGEST, expected)
                          and expected != "0"*64, "missing digest for " + name)
    base = "https://github.com/" + policy["destination"] + "/releases/download/"
    for tag, files in checks.items():
        for name in sorted(files):
            actual = fetch(base + tag + "/" + name)
            check.require(actual == approved[tag][name], "download mismatch for " + name)
            print(actual, name)


if __name__ == "__main__":
    try:
        check.require(len(sys.argv) == 3, "supply version and reviewed digest file, or - to print inventory")
        policy = check.read(check.POLICY)
        if sys.argv[2] == "-":
            print(json.dumps({t: dict.fromkeys(sorted(names))
                              for t, names in assets(sys.argv[1], policy).items()}, indent=2))
        else:
            verify(sys.argv[1], policy, check.read(Path(sys.argv[2])))
    except (OSError, ValueError, TypeError, KeyError) as error:
        sys.exit("HOLD " + str(error))
