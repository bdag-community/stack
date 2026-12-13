"""Resolve the version lock before any component checkout. Never choose a branch."""
import os
from pathlib import Path
import re
import subprocess
import sys

import check


def parse_tag(tag):
    if re.fullmatch(r"stack-dev-v[0-9]+\.[0-9]+\.[0-9]+-rc\.[0-9]+", tag):
        return tag.removeprefix("stack-dev-")
    check.require(re.fullmatch(r"stack-v[0-9]+\.[0-9]+\.[0-9]+", tag), "invalid release tag")
    return tag.removeprefix("stack-")


def git(path, *args):
    return subprocess.check_output(["git", "-C", path, *args], text=True).strip()


def verify_checkout(path, source):
    check.require(path.is_dir(), f"missing checkout {path}")
    check.require(Path(git(path, "rev-parse", "--show-toplevel")).resolve() == path.resolve(),
                  f"wrong checkout root {path}")
    url = git(path, "remote", "get-url", "origin").removesuffix(".git")
    check.require(url == "https://github.com/" + source["repository"], f"wrong origin {path}")
    check.require(git(path, "rev-parse", "HEAD") == source["commit"], f"wrong commit {path}")
    check.require(git(path, "rev-parse", "HEAD^{tree}") == source["tree"], f"wrong tree {path}")
    check.require(not git(path, "status", "--porcelain", "--untracked-files=all"),
                  f"local changes in source {path}")


def resolve(tag, verify=False):
    version = parse_tag(tag)
    policy = check.read(check.POLICY)
    doc = check.read(check.version_path(version))
    issues = check.check_manifest(policy, version, doc)
    check.require(not issues, "\n".join(issues))
    check.require(os.environ["GITHUB_REPOSITORY"] == policy["stack"], "unexpected Stack repository")
    head = git(check.ROOT, "rev-parse", "HEAD")
    check.require(head == os.environ["GITHUB_SHA"] == os.environ["GITHUB_WORKFLOW_SHA"],
                  "Stack, workflow and run revisions differ")
    check.require(not git(check.ROOT, "diff", "--name-only", "HEAD"), "tracked Stack inputs changed")
    check.require(os.environ["GO_VERSION"] == doc["go"], "compiler differs")
    check.require(os.environ["TARGET_RELEASE_REPO"] == doc["destination"], "destination differs")
    if not verify:
        errors = check.check_sources(policy, doc)
        check.require(not errors, "\n".join(errors))
    outputs = []
    for role, config in policy["components"].items():
        if not config["checkout"]:
            continue  # The installer has a separate producer. Its source is checked above.
        source = doc["components"][role]
        if verify:
            verify_checkout(check.ROOT/config["checkout"], source)
        outputs.append(role.replace("-", "_") + "=" + source["commit"])
    if not verify:
        with open(os.environ["GITHUB_OUTPUT"], "a", encoding="utf8") as out:
            out.write("\n".join(outputs) + "\n")
    print("Verified", tag, "checkouts" if verify else "remote sources", "for Stack", head)


if __name__ == "__main__":
    try:
        check.require(len(sys.argv) == 3 and sys.argv[1] in ("resolve", "verify"),
                      "expected resolve or verify and a release tag")
        resolve(sys.argv[2], verify=sys.argv[1] == "verify")
    except (ValueError, OSError, KeyError, TypeError, AttributeError, subprocess.SubprocessError) as exc:
        sys.exit("HOLD " + str(exc))
