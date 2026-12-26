"""Offline workflow checks. No calls to GitHub or private files."""
import base64
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch
import catalogs
import pipeline
import publish
import status

class ReleaseTests(unittest.TestCase):
    def test_platform_independence(self):
        groups = pipeline.select("all")
        self.assertEqual(len(groups),9)
        names=set()
        tag=pipeline.version()
        for unit in groups:
            files=publish.group(unit["product"],unit["platform"],tag)
            self.assertEqual(len(files),5)
            self.assertFalse(names.intersection(files))
            names.update(files)
        text="<!-- availability -->\n<!-- /availability -->"
        page=status.render(text,tag,names,False)
        self.assertEqual(page.count("ZIP ✓"),9)
        for f in publish.group("key-manager","darwin",tag):
            page=status.render(text,tag,names-{f},False)
            self.assertEqual(page.count("ZIP ✓"),8)
            self.assertIn("Pending",page)
            self.assertNotIn("key-manager-"+tag+"-darwin",page)
        self.assertEqual(status.render(page,tag,names,True).count("ZIP ✓"),9)

    def test_review_index(self):
        with tempfile.TemporaryDirectory() as tmp:
            for name in ("../x", "ab", "F"*64):
                with self.assertRaises(ValueError):
                    catalogs.index([{"review":{"entries":[{"sha256":name}]}}],Path(tmp))
            obj={"review":{"entries":[{"sha256":"a"*64}]}}
            catalogs.index([obj],Path(tmp))
            with self.assertRaises(FileExistsError):catalogs.index([obj],Path(tmp))

    def test_plan_binding(self):
        policy={"policy":{"publisher":"pub"}}
        gate=dict(Repository="sadalsuud233/StarAfter",Account="owner",Admin=True,Reviewer=True,TagRestricted=True,Actions=True)
        p=dict(Tag=pipeline.version(),Commit="abc",Policy="approved",Slot="B",Publisher="pub",Targets=["starafter/windows"],
               Expires=101,Dirty=False,Risks=[],Gate=gate,Challenge="0"*64,TestRun="11")
        raw=json.dumps(p).encode()
        env=dict(APPROVAL=base64.b64encode(raw).decode(),PLAN=pipeline.digest(raw),COMMIT="abc",
                 POLICY="approved",SLOT="B",TARGETS="starafter/windows",EXPIRES="101",GITHUB_REPOSITORY=gate["Repository"])
        self.assertEqual(pipeline.match_approval(env,policy),p)
        for k in env:
            with self.assertRaises(ValueError):
                pipeline.match_approval({**env,k:"changed"},policy)
        for bad in ("starafter/unknown","starafter/windows,starafter/windows","../starafter/windows","ALL"):
            with self.assertRaises(ValueError):pipeline.select(bad)

    def test_no_clobber(self):
        asset={"name":"my-file", "state":"uploaded","digest":"sha256:abc"}
        data={"assets":[asset]}
        self.assertEqual(publish.remaining(data,{"my-file":"abc","missing":"123"}),["missing"])
        for k in ("state","digest"):
            with self.assertRaises(ValueError):
                publish.remaining({"assets":[{**asset,k:"unexpected"}]},{"my-file":"abc"})

    def test_draft_and_postcheck(self):
        tag=pipeline.version()
        names=publish.group("starafter","linux",tag)
        expected={n:"a"*64 for n in names}
        state=dict(assets=[],isDraft=True,isPrerelease=False,tagName=tag)
        calls=[]
        def fake(cmd,*args):
            calls.append(cmd)
            if cmd=="view":return json.dumps(state).encode()
            if cmd=="upload":
                state["assets"]=[dict(name=n,digest="sha256:"+expected[n],state="uploaded") for n in names]
            if cmd=="edit":state["isDraft"]=False
            return b""
        with patch.dict(os.environ,PRODUCT="starafter",PLATFORM="linux",RUNNER_TEMP="tmp"), \
             patch.object(publish,"gh",side_effect=fake),patch.object(publish,"check"), \
             patch.object(publish,"verify",return_value=expected),patch("builtins.print"):
            publish.publish()
            self.assertEqual(calls.count("download"),2)
            self.assertLess(calls.index("download"),calls.index("edit"))
            publish.publish()
            self.assertEqual(calls.count("upload"),1)
            state["isPrerelease"]=True
            with self.assertRaises(ValueError):publish.publish()
