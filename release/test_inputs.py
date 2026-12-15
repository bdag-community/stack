"""Prove that the workflow uses the reviewed identities or stops before building."""
import os
from pathlib import Path
import subprocess
import tempfile
from unittest import TestCase
from unittest.mock import patch

import check
import inputs


class SourceLock(TestCase):
    def setUp(self):
        self.policy = check.read(check.POLICY)
        self.version = "v3.4.5"
        self.doc = check.template(self.policy, self.version)
        self.doc["go"] = "1.26.9"
        for index, row in enumerate(self.doc["components"].values(), 1):
            row["repository"] = row["repository"] or "bdag-community/fixture-cli"
            row["commit"] = str(index)*40
            row["tree"] = "6"*40
        self.doc["evidence"] = dict.fromkeys(self.doc["evidence"], "7"*64)
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.path = Path(tmp.name)

    def test_remote_tree_and_entry(self):
        def fetch(url):
            if "/contents/" in url:
                return {"path": url.split("/contents/")[1].split("?")[0], "type":"file"}
            return {"sha": url.split("/")[-1], "commit":{"tree":{"sha":"6"*40}}}
        self.assertEqual(check.check_sources(self.policy,self.doc,fetch),[])
        self.doc["components"]["pool"]["tree"] = "a"*40
        self.assertIn("pool", check.check_sources(self.policy,self.doc,fetch)[0])
        self.doc["components"]["installer"]["repository"] = None
        self.assertIn("installer", check.check_sources(self.policy,self.doc,fetch)[-1])

    def test_installer_requires_its_recorded_module_and_revision(self):
        installer=self.doc["components"]["installer"]
        wanted="repos/bdag-community/stack/contents/installer/bdagrig/cmd/bdagrig/main.go?ref="+installer["commit"]
        calls=[]
        def fetch(url):
            calls.append(url)
            if "/contents/" in url:
                return {"path":url.split("/contents/")[1].split("?")[0],"type":"file"}
            return {"sha":url.split("/")[-1],"commit":{"tree":{"sha":"6"*40}}}
        self.assertEqual(check.check_sources(self.policy,self.doc,fetch),[])
        self.assertIn(wanted,calls)
        installer["repository"]="bdag-community/other"
        self.assertTrue(check.check_sources(self.policy,self.doc,fetch))

    def test_local_checkout(self):
        def git(*args):
            return subprocess.check_output(["git","-C",self.path,*args],text=True).strip()
        git("init","-q")
        git("remote","add","origin","https://github.com/bdag-community/pool.git")
        git("-c","user.name=Test","-c","user.email=test@example.invalid",
            "commit","-q","--allow-empty","-m","fixture")
        row = dict(repository="bdag-community/pool",commit=git("rev-parse","HEAD"),
                   tree=git("rev-parse","HEAD^{tree}"))
        inputs.verify_checkout(self.path,row)
        for field,wrong in [("commit","1"*40),("tree","2"*40),("repository","bdag-community/other")]:
            with self.assertRaises(ValueError):
                inputs.verify_checkout(self.path, {**row,field:wrong})
        (self.path/"dirty").touch()
        with self.assertRaisesRegex(ValueError,"local changes"):
            inputs.verify_checkout(self.path,row)

    def test_resolver_emits_nothing_on_drift(self):
        output = self.path/"output"
        env = dict(GITHUB_OUTPUT=str(output), GITHUB_SHA="a"*40, GITHUB_WORKFLOW_SHA="a"*40,
                   GITHUB_REPOSITORY=self.policy["stack"], GO_VERSION=self.doc["go"],
                   TARGET_RELEASE_REPO=self.policy["destination"])
        import json
        file = self.path/"review.json"
        file.write_text(json.dumps(self.doc))
        with patch.dict(os.environ,env), patch.object(check,"version_path",return_value=file), \
                patch.object(inputs,"git",side_effect=lambda root,*args: "a"*40 if args[0]=="rev-parse" else ""), \
                patch.object(check,"check_sources",return_value=["unavailable commit"]) as remote:
            with self.assertRaisesRegex(ValueError,"unavailable"):
                inputs.resolve("stack-v3.4.5")
            self.assertFalse(output.exists())
            remote.return_value = []
            with patch.dict(os.environ,GITHUB_WORKFLOW_SHA="b"*40), self.assertRaisesRegex(ValueError,"revisions"):
                inputs.resolve("stack-v3.4.5")
            self.assertFalse(output.exists())
            inputs.resolve("stack-v3.4.5")
            self.assertEqual(output.read_text().splitlines(), [
                role.replace("-","_")+"="+row["commit"] for role,row in self.doc["components"].items()
                if self.policy["components"][role]["checkout"]])

    def test_version_routes(self):
        self.assertEqual(inputs.parse_tag("stack-v3.4.5"),"v3.4.5")
        self.assertEqual(inputs.parse_tag("stack-dev-v3.4.5-rc.3"),"v3.4.5-rc.3")
        for bad in ("main","stack-v3.4.5-rc.3","stack-dev-v3.4.5"):
            with self.assertRaises(ValueError):
                inputs.parse_tag(bad)
