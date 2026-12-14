import contextlib
import io
import tempfile
import unittest
import zipfile
from pathlib import Path
from unittest.mock import patch

import anonymous
import check


class ReleaseChecks(unittest.TestCase):
    def setUp(self):
        self.policy = check.read(check.POLICY)
        self.v = "v3.4.5"
        self.doc = check.template(self.policy, self.v)
        self.doc["go"] = "1.26.9"
        for role, row in self.doc["components"].items():
            row.update(commit="1"*40, tree="2"*40)
            if not row["repository"]:
                row["repository"] = "bdag-community/" + role
        for k in self.doc["evidence"]:
            self.doc["evidence"][k] = "a"*64
        self.out = tempfile.TemporaryDirectory()
        self.addCleanup(self.out.cleanup)
        self.folder = Path(self.out.name)

    def test_publication_route_is_separate_from_source_access(self):
        root = self.folder
        workflows = root / ".github/workflows"
        workflows.mkdir(parents=True)
        verifier = root / "scripts/release_publication_attestation.py"
        verifier.parent.mkdir()
        verifier.touch()
        pub = workflows / "publish-release.yml"
        dev = workflows / "dev-release.yml"
        dev.write_text("uses: ./.github/workflows/build.yml\nname: release-publication-fixture\n")
        good = (
            "TARGET_RELEASE_REPO: " + self.policy["destination"] + "\n"
            "SOURCE_WORKFLOW_PATH: .github/workflows/dev-release.yml\n"
            "repos/${GITHUB_REPOSITORY}/actions/runs/123\n"
            "repos/${TARGET_RELEASE_REPO}/releases\n"
            "https://uploads.github.com/repos/${TARGET_RELEASE_REPO}/releases/123/assets\n"
            "python3 scripts/release_publication_attestation.py verify-artifact --help\n"
        )
        pub.write_text(good)
        self.assertEqual(check.publication_issues(self.policy, root), [])
        for text, reason in (
            (good.replace("bdag-stack-releases", "stack"), "endpoints"),
            (good.replace("repos/${TARGET_RELEASE_REPO}", "repos/${GITHUB_REPOSITORY}", 1), "endpoints"),
            (good.replace("uploads.github.com/repos/${TARGET_RELEASE_REPO}",
                          "uploads.github.com/repos/${GITHUB_REPOSITORY}"), "endpoints"),
            (good + "RELEASE_CHANNEL: qualification\n", "prerelease"),
            (good + ".release_assets | length == 8 and\n", "source ZIP"),
            (good.replace("verify-artifact", "other"), "verifier"),
        ):
            with self.subTest(reason=reason, text=text):
                pub.write_text(text)
                self.assertIn(reason, " ".join(check.publication_issues(self.policy, root)))
        pub.write_text(good)
        dev.write_text("name: standalone\n")
        verifier.unlink()
        errors = " ".join(check.publication_issues(self.policy, root))
        for reason in ("verifier", "called build", "signed publication artifact"):
            self.assertIn(reason, errors)

    def test_manifest(self):
        self.assertEqual(check.check_manifest(self.policy,self.v,self.doc), [])
        for key, value in [("version","v3.4.4"),("go","1.26.x"),("workflows",{}),
                           ("targets",["linux-amd64"]),("evidence",{})]:
            with self.subTest(key=key):
                self.assertTrue(check.check_manifest(self.policy,self.v,dict(self.doc,**{key:value})))
        self.doc["components"]["core"]["commit"]="main"
        self.assertTrue(check.check_manifest(self.policy,self.v,self.doc))

    def test_no_overwrite(self):
        path=self.folder/"candidate.json"
        with patch.object(check,"version_path",return_value=path):
            check.create(self.policy,self.v)
            self.assertTrue(check.check_manifest(self.policy,self.v,check.read(path)))
            with self.assertRaises(FileExistsError):
                check.create(self.policy,self.v)

    def test_producer_check(self):
        for route in ("build.yml","dev-release.yml"):
            workflow=check.ROOT/".github/workflows"/route
            data=check.yaml.load(workflow.read_bytes(),Loader=check.yaml.BaseLoader)
            self.assertEqual(check.inspect_build(self.policy,data,self.doc),[])
            steps=data["jobs"]["build-and-package"]["steps"]
            for step in steps:
                cfg=step.get("with",{})
                if "repository" not in cfg:
                    continue
                with self.subTest(route=route,path=cfg["path"]):
                    for key,wrong in (("ref","main"),("ref","9"*40),("repository","other/pool")):
                        with patch.dict(cfg,{key:wrong}):
                            self.assertTrue(check.inspect_build(self.policy,data,self.doc))

    def test_permissions_and_disabled_workflows(self):
        def fetch(path):
            if path=="user":
                return {"login":"test"}
            if "actions/workflows" in path:
                return {"workflows":[{"path":".github/workflows/"+name,"state":"disabled_manually"}
                                     for name in self.policy["workflows"]]}
            return {"full_name":path[6:],"permissions":{"push":False}}
        with contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(len(check.check_access(self.policy,fetch=fetch)),2+len(self.policy["workflows"]))

    def test_artifacts(self):
        tag=self.doc["tag"]
        approved={}
        for cpu in self.policy["targets"]:
            name="pool-stack-docker-"+tag+"-"+cpu
            path=self.folder/(name+".zip")
            with zipfile.ZipFile(path,"w") as z:
                for file in self.policy["files"]:
                    z.writestr(name+"/"+file,tag)
                for program in self.policy["runtime"]:
                    machine=62 if cpu=="linux-amd64" else 183
                    z.writestr(name+"/bin/"+program,b"\x7fELF\x02\x01"+bytes(12)+machine.to_bytes(2,"little"))
            approved[cpu]=check.digest(path)
        self.assertEqual(check.verify_files(self.policy,tag,self.folder,approved),[])
        path.write_bytes(b"changed")
        self.assertTrue(check.verify_files(self.policy,tag,self.folder,approved))

    def test_public_downloads(self):
        rows={tag:dict.fromkeys(names,"b"*64) for tag,names in anonymous.assets(self.v,self.policy).items()}
        urls=[]
        def get(url):
            urls.append(url)
            return "b"*64
        with contextlib.redirect_stdout(io.StringIO()):
            anonymous.verify(self.v,self.policy,rows,get)
        self.assertEqual(len(set(urls)),13)
        self.assertTrue(all(s.startswith("https://github.com/bdag-community/bdag-stack-releases/releases/download/") for s in urls))
        with self.assertRaises(ValueError):
            anonymous.verify(self.v,self.policy,rows,lambda _: "c"*64)
        rows[self.doc["tag"]].pop("bootstrap.sh")
        with self.assertRaises(ValueError):
            anonymous.verify(self.v,self.policy,rows,lambda _: self.fail("unexpected network access"))
