#!/usr/bin/env python3
"""Read-only release checks. Only 'init' writes a new candidate manifest."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import shutil
import subprocess
import sys
import zipfile

try:
    import yaml
except ImportError:
    yaml = None  # The runtime resolver uses the standard library only.

ROOT = Path(__file__).resolve().parent.parent
POLICY = ROOT / "release/policy.json"
VERSION = r"v(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)(?:-[A-Za-z0-9][A-Za-z0-9.-]*)?"
SHA = r"[0-9a-f]{40}"
DIGEST = r"[0-9a-f]{64}"


def require(ok, text):
    if not ok:
        raise ValueError(text)


def digest(path):
    with path.open("rb") as src:
        return hashlib.file_digest(src, "sha256").hexdigest()


def read(path):
    return json.loads(path.read_bytes())


def version_path(version):
    require(re.fullmatch(VERSION, version or ""), "use vMAJOR.MINOR.PATCH with optional prerelease")
    return ROOT / "release" / "versions" / (version + ".json")


def template(policy, version):
    return {
        "schema": 1, "version": version,
        "tag": ("stack-dev-" if "-rc." in version else "stack-") + version,
        "policy_sha256": digest(POLICY), "go": None,
        "components": {k: {"repository": v["repository"], "commit": None, "tree": None}
                       for k, v in policy["components"].items()},
        "workflows": {name: digest(ROOT/".github/workflows"/name) for name in policy["workflows"]},
        "targets": policy["targets"], "destination": policy["destination"],
        "evidence": {stage: None for stage in ("access", "scope", "rollback", "signer")},
    }


def create(policy, version):
    path = version_path(version)
    doc = template(policy, version)
    path.parent.mkdir(parents=True, exist_ok=True)
    with path.open("x", encoding="utf-8") as out:
        json.dump(doc, out, indent=2)
        out.write("\n")
    return path


def repo_name(value):
    return isinstance(value, str) and bool(re.fullmatch(r"bdag-community/[a-zA-Z0-9][a-zA-Z0-9_.-]*", value))


def check_manifest(policy, version, doc):
    errors = []
    expected = template(policy, version)
    for key in ("schema", "version", "tag", "policy_sha256", "workflows", "targets", "destination"):
        if doc.get(key) != expected[key]:
            errors.append("manifest mismatch in " + key)
    if set(doc) != set(expected):
        errors.append("manifest field set differs")
    if not re.fullmatch(r"\d+\.\d+\.\d+", str(doc.get("go"))):
        errors.append("pin an exact Go patch version")
    records = doc.get("components", {})
    if records.keys() != policy["components"].keys():
        errors.append("component inventory differs from policy")
    for key, config in policy["components"].items():
        record = records.get(key, {})
        name = record.get("repository")
        if not repo_name(name) or config["repository"] not in (None, name):
            errors.append(key + " requires the approved Community repository")
        for field in ("commit", "tree"):
            if not re.fullmatch(SHA, str(record.get(field))) or record.get(field) == "0"*40:
                errors.append(key + " needs a full Git " + field)
    if set(doc.get("evidence", {})) != set(expected["evidence"]):
        errors.append("review inputs differ from template")
    for item in expected["evidence"]:
        if not re.fullmatch(DIGEST, str(doc.get("evidence", {}).get(item))) or doc["evidence"][item] == "0"*64:
            errors.append("missing review digest for " + item)
    return errors


def publication_issues(policy, root=ROOT):
    """Reject known incompatible stable routes before compilation. No network or credentials."""
    folder = root / ".github/workflows"
    publisher = (folder / "publish-release.yml").read_text(encoding="utf-8")
    producer = (folder / "dev-release.yml").read_text(encoding="utf-8")
    errors = []
    # Source workflow and artifact queries legitimately use the Stack repository.
    # Only the actual release and upload endpoints must address the asset repository.
    active = [line.strip() for line in publisher.splitlines() if not line.lstrip().startswith("#")]
    endpoints = [line for line in active if "repos/" in line and "/releases" in line]
    destination = policy["destination"]
    destinations = [line.split(":", 1)[1].strip().strip("'\"") for line in active
                    if line.startswith("TARGET_RELEASE_REPO:")]
    if destinations != [destination] or not endpoints or any(
            "repos/${TARGET_RELEASE_REPO}/releases" not in line for line in endpoints):
        errors.append("publisher release and upload endpoints must use " + destination)
    if "RELEASE_CHANNEL: qualification" in active or "prerelease: true," in active:
        errors.append("qualification prerelease cannot publish a stable version")
    verifier = "scripts/release_publication_attestation.py"
    if not (root / verifier).is_file() or not any(
            line.startswith("python3 " + verifier + " verify-artifact ") for line in active):
        errors.append("missing signed publication verifier or verify-artifact call")
    if "SOURCE_WORKFLOW_PATH: .github/workflows/dev-release.yml" in active:
        if not re.search(r"(?m)^\s*uses:\s*\./\.github/workflows/build\.yml\s*$", producer):
            errors.append("publisher requires a called build workflow absent from dev-release")
        if not re.search(r"(?m)^\s*name:\s*['\"]?release-publication-", producer):
            errors.append("dev-release does not supply the expected signed publication artifact")
    # The historical eight-file qualification batch omitted the public source ZIP.
    if any(re.search(r"\.release_assets\s*\|\s*length\s*==\s*8\b", line) for line in active):
        errors.append("eight-file qualification inventory cannot cover the public Stack source ZIP")
    return errors


def inspect_build(policy, workflow, manifest=None):
    errors = []
    env = workflow.get("env", {})
    job = workflow["jobs"]["build-and-package"]
    steps = job["steps"]
    version = str(env.get("GO_VERSION", ""))
    if not re.fullmatch(r"\d+\.\d+\.\d+", version) or (manifest and version != manifest["go"]):
        errors.append("Go compiler differs or floats (" + version + ")")
    if env.get("TARGET_RELEASE_REPO") != policy["destination"]:
        errors.append("wrong publication destination")
    if any("GO_VERSION" in scope.get("env", {}) for scope in [job, *steps]):
        errors.append("job or step overrides the release compiler")
    setup = [s.get("with", {}) for s in steps if s.get("uses", "").startswith("actions/setup-go@")]
    if (len(setup) != 1 or setup[0].get("go-version") != "$"+"{{ env.GO_VERSION }}"
            or "go-version-file" in setup[0]):
        errors.append("Go setup must use the pinned compiler")
    if env.get("GOTOOLCHAIN") != "local":
        errors.append("Go must not switch toolchains")
    if any("TARGET_RELEASE_REPO" in scope.get("env", {}) for scope in [job, *steps]):
        errors.append("job or step overrides the destination")
    pins = [i for i, step in enumerate(steps) if step.get("id") == "pins"]
    verifies = [i for i, step in enumerate(steps)
                if step.get("run") == 'python3 -B release/inputs.py verify "$RELEASE_TAG"']
    if len(pins) != 1 or steps[pins[0]].get("run") != 'python3 -B release/inputs.py resolve "$RELEASE_TAG"':
        errors.append("missing version lock resolver")
    if len(verifies) != 1:
        errors.append("missing checkout comparison")
    rows = job["strategy"]["matrix"]["include"]
    if sorted((r["target"],r["goarch"]) for r in rows) != sorted((t,t.split("-")[1]) for t in policy["targets"]):
        errors.append("missing, duplicated or mismatched build target")
    paths = {c["checkout"]: k for k,c in policy["components"].items() if c["checkout"]}
    seen = set()
    for index, step in enumerate(steps):
        if not step.get("uses", "").startswith("actions/checkout@"):
            continue
        data = step.get("with", {})
        path = data.get("path")
        if not path and not data.get("repository"):
            if data.get("ref") != "$"+"{{ github.sha }}" or (pins and index >= pins[0]):
                errors.append("Stack must be the run commit before lock resolution")
            continue
        if path not in paths or path in seen:
            errors.append("unexpected or duplicate checkout " + str(path))
            continue
        seen.add(path)
        key = paths[path]
        repo = data.get("repository", "")
        env_key = re.fullmatch(r"\$\{\{\s*env\.(\w+)\s*\}\}", repo)
        if env_key:
            var = env_key[1]
            if any(var in s.get("env", {}) for s in [step,job]):
                errors.append(key + " checkout override")
            repo = env.get(var)
        wanted = (manifest or policy)["components"][key]["repository"]
        if not repo_name(repo) or (wanted is not None and repo != wanted):
            errors.append(key + " checkout repository is not the reviewed source")
        ref = str(data.get("ref", ""))
        if ref != "$"+"{{ steps.pins.outputs."+key.replace("-", "_")+" }}":
            errors.append(key + " must use its own locked revision (found " + ref + ")")
        if pins and verifies and not pins[0] < index < verifies[0]:
            errors.append(key + " checkout outside revision checks")
    errors.extend("missing checkout " + p for p in sorted(set(paths)-seen))
    for task in ("Ensure executables", "Verify release architecture", "Generate checksums"):
        commands = [step.get("run","") for step in steps if step.get("name") == task]
        names = re.findall(r"\bbin/([a-z0-9-]+)", commands[0]) if len(commands)==1 else []
        if sorted(names) != sorted(policy["runtime"]):
            errors.append(task+" differs from the runtime inventory")
    return errors


def api(path):
    gh = shutil.which("gh") or shutil.which("gh.exe")
    require(gh, "GitHub CLI unavailable")
    result = subprocess.run([gh,"api","--method","GET",path], stdin=subprocess.DEVNULL, capture_output=True, timeout=30)
    require(result.returncode == 0, "could not read " + path)
    return json.loads(result.stdout)


def check_access(policy, candidate=None, fetch=api):
    errors = []
    print("GitHub identity", fetch("user")["login"])
    for name in (policy["stack"],policy["destination"]):
        require(repo_name(name), "unapproved repository")
        repo = fetch("repos/"+name)
        if repo["full_name"] != name or repo.get("archived") or not repo["permissions"].get("push"):
            errors.append("no confirmed write capability on "+name)
    data = fetch("repos/"+policy["stack"]+"/actions/workflows?per_page=100")
    states = {row["path"]:row["state"] for row in data["workflows"]}
    for name in policy["workflows"]:
        state = states.get(".github/workflows/"+name, "missing")
        if state != "active":
            errors.append(name+" is "+state)
    if candidate:
        errors.extend(check_sources(policy, candidate, fetch))
    return errors


def check_sources(policy, candidate, fetch=api):
    errors = []
    for name, data in candidate["components"].items():
        try:
            config = policy["components"][name]
            repo, sha = data["repository"], data["commit"]
            require(repo_name(repo) and config["repository"] in (None,repo)
                    and isinstance(sha,str) and re.fullmatch(SHA,sha), "invalid source identity")
            prefix = "repos/"+repo
            item = fetch(prefix+"/commits/"+sha)
            require(item["sha"] == sha and item["commit"]["tree"]["sha"] == data["tree"],
                    "commit or tree mismatch")
            for entry in [config["entry"], *config.get("additional", [])]:
                f = fetch(prefix+"/contents/"+entry+"?ref="+sha)
                require(f["path"] == entry and f["type"] == "file", "missing build entry "+entry)
        except (KeyError, ValueError, TypeError, subprocess.TimeoutExpired) as exc:
            errors.append(name+": "+str(exc))
    return errors


def verify_files(policy, tag, folder, approved):
    """Use a separately authenticated digest record, never a checksum from the same download."""
    errors = []
    if set(approved) != set(policy["targets"]):
        return ["asset CPU set differs"]
    for target in policy["targets"]:
        name = "pool-stack-docker-"+tag+"-"+target
        archive = folder/(name+".zip")
        if not archive.is_file() or digest(archive) != approved[target]:
            errors.append(target+" missing or different ZIP")
            continue
        with zipfile.ZipFile(archive) as z:
            root = name+"/"
            files = [i.filename for i in z.infolist() if not i.is_dir()]
            if len(files)!=len(set(files)) or not all(f.startswith(root) for f in files):
                errors.append(target+" duplicate or wrong payload root")
                continue
            members = {f[len(root):] for f in files}
            absent = set(policy["files"])-members
            if absent:
                errors.append(target+" missing "+", ".join(sorted(absent)))
            if {n for n in members if n.startswith("bin/")} != {"bin/"+n for n in policy["runtime"]}:
                errors.append(target+" runtime inventory differs")
            if z.testzip() is not None:
                errors.append(target+" archive integrity failed")
            if not absent and z.read(root+"version.txt").decode().strip()!=tag:
                errors.append(target+" version mismatch")
            for program in policy["runtime"]:
                key = "bin/"+program
                if key not in members:
                    continue
                with z.open(root+key) as f:
                    h = f.read(20)
                if h[:6]!=b"\x7fELF\x02\x01" or int.from_bytes(h[18:20],"little")!={"linux-amd64":62,"linux-arm64":183}[target]:
                    errors.append(target+" wrong CPU "+program)
    return errors


def main():
    if yaml is None:
        sys.exit("Install PyYAML for local workflow inspection.")
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("command",choices=["plan","doctor","init","check","files"],nargs="?",default="plan")
    parser.add_argument("version",nargs="?")
    parser.add_argument("--github",action="store_true",help="read identity, permissions, workflow states and pinned components")
    parser.add_argument("--folder",type=Path)
    parser.add_argument("--approved-digests",type=Path)
    args=parser.parse_args()
    policy=read(POLICY)
    if args.command=="plan":
        for step in policy["stages"]:
            print(step["id"],"|",step["when"],"|",step["owner"],"|",", ".join(step["required"]))
        return 0
    if args.command=="init":
        print("Incomplete draft", create(policy,args.version))
        return 0
    errors=[]
    manifest=None
    if args.command!="doctor":
        manifest=read(version_path(args.version))
        errors.extend(check_manifest(policy,args.version,manifest))
    if manifest and "-" not in args.version:
        errors.extend(publication_issues(policy))
    if args.github:
        errors.extend(check_access(policy))
        if manifest:
            errors.extend(check_sources(policy,manifest))
    for filename in ("build.yml","dev-release.yml"):
        try:
            workflow=yaml.load((ROOT/".github/workflows"/filename).read_bytes(),Loader=yaml.BaseLoader)
        except yaml.YAMLError as exc:
            raise ValueError("invalid workflow "+filename) from exc
        if "build-and-package" in workflow["jobs"]:
            errors.extend(filename+": "+e for e in inspect_build(policy,workflow,manifest))
        elif filename=="build.yml" or workflow["jobs"].get("ordinary-payloads",{}).get("uses")!="./.github/workflows/build.yml":
            errors.append(filename+" lacks a reviewed build route")
    if args.command=="files":
        require(args.folder and args.approved_digests,"supply --folder and --approved-digests")
        errors.extend(verify_files(policy,manifest["tag"],args.folder,read(args.approved_digests)))
    for error in errors:
        print("HOLD",error)
    if not errors:
        print("Requested consistency checks passed. Independent sign-off is still required.")
    return int(bool(errors))


if __name__=="__main__":
    try:
        sys.exit(main())
    except (OSError,ValueError,AttributeError,KeyError,TypeError,subprocess.SubprocessError,zipfile.BadZipFile) as exc:
        sys.exit("HOLD "+str(exc))
