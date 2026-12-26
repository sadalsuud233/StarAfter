"""Shared release checks and bilingual reports. No credentials are read here."""
from pathlib import Path
import argparse
import base64
import urllib.request
import hashlib
import json
import os
import re
import subprocess
import time

products = {"starafter": "StarAfter", "key-manager": "Key Manager", "release-assistant": "Release Assistant"}
systems = {"windows": "windows-latest", "linux": "ubuntu-latest", "darwin": "macos-latest"}
units = {p+"/"+s: dict(product=p,platform=s,runner=runner) for p in products for s,runner in systems.items()}

def digest(b):
    return hashlib.sha256(b).hexdigest()

def require(ok, why):
    if not ok:
        raise ValueError(why)

def version():
    v=Path("VERSION").read_text().strip()
    require(re.fullmatch(r"(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)",v),"production requires a stable version")
    return "v"+v

def select(spec):
    keys=sorted(units) if spec=="all" else spec.split(",")
    require(keys and len(set(keys))==len(keys) and all(k in units for k in keys),"unexpected release targets")
    return [units[k] for k in keys]

def match_approval(e, policy):
    raw = base64.b64decode(e["APPROVAL"], validate=True)
    require(len(raw) <= 32768 and digest(raw) == e["PLAN"], "approval digest mismatch")
    plan = json.loads(raw)
    gate = plan["Gate"]
    require(plan["Tag"] == version() and plan["Commit"] == e["COMMIT"] and
            plan["Slot"] == e["SLOT"] and plan["Policy"] == e["POLICY"] and
            plan["Publisher"] == policy["policy"]["publisher"] and
            ",".join(plan["Targets"]) == e["TARGETS"] and str(plan["Expires"]) == e["EXPIRES"]
            and not plan["Dirty"] and not plan["Risks"], "plan changed")
    require(gate["Repository"] == e["GITHUB_REPOSITORY"] and gate["Account"] and
            all(gate[k] for k in ("Admin","Reviewer","TagRestricted","Actions")),
            "unapproved environment")
    require(re.fullmatch("[a-f0-9]{64}", plan["Challenge"]) and
            re.fullmatch("[0-9]{1,24}", plan["TestRun"]), "missing signing probe")
    return plan

def check():
    e=os.environ
    require(e["GITHUB_REPOSITORY"]=="sadalsuud233/StarAfter","unexpected repository")
    require(e["GITHUB_REF"]=="refs/tags/"+version(),"unexpected ref")
    require(e["GITHUB_RUN_ATTEMPT"]=="1","a retry needs a fresh approval")
    require(e["COMMIT"]==e["GITHUB_SHA"]==subprocess.check_output(["git","rev-parse","HEAD"]).decode().strip(),"source changed")
    subprocess.run(["git","merge-base","--is-ancestor","HEAD","origin/main"],check=True)
    require(re.fullmatch("[a-f0-9]{64}",e["PLAN"]),"missing approval")
    require(time.time()<int(e["EXPIRES"])<=time.time()+86500,"review expired")
    policy=json.loads(Path("internal/update/trust.json").read_text())
    plan = match_approval(e, policy)
    require(plan["Tree"] == subprocess.check_output(["git","rev-parse","HEAD^{tree}"]).decode().strip(), "tree changed")
    require(digest(policy["signature"].encode())==e["POLICY"],"authority changed")
    with urllib.request.urlopen("https://api.github.com/repos/sadalsuud233/StarAfter/contents/internal/update/trust.json?ref=main", timeout=20) as response:
        active = json.loads(base64.b64decode(json.load(response)["content"]))
    require(active == policy, "latest authorization differs, review again")
    require(policy["policy"]["from"]<=time.time()<policy["policy"]["until"],"expired authorization")
    require(e["SLOT"] in ("A","B"),"invalid secret slot")
    if e.get("PRODUCT"):
        require(e["PRODUCT"]+"/"+e["PLATFORM"] in e["TARGETS"].split(","),"unapproved target")
    return select(e["TARGETS"])

def output(text):
    if os.environ.get('GITHUB_OUTPUT'):
        with open(os.environ["GITHUB_OUTPUT"],"a",encoding="utf8") as f:
            print(text,file=f)
    else:
        print(text)

def notes(path):
    previous=subprocess.run(["git","describe","--tags","--abbrev=0","--match","v*","--exclude",version()],capture_output=True,text=True)
    baseline=previous.stdout.strip() if previous.returncode==0 else "HEAD"
    files=subprocess.check_output(["git","diff","--name-only",baseline,"--"]).decode().splitlines()
    files += subprocess.check_output(["git","ls-files","-o","--exclude-standard"]).decode().splitlines()
    rows=["# StarAfter ⭐ "+version(),"","Deploy with AI. Give back with a Star.","让每一次成功部署，都成为对开源的支持。","","## Changes · 变更",""]
    for area,text in [
        ("internal/agents","Installer checks, recovery and DSH compatibility · 安装检查、备份恢复与 DSH 兼容"),
        ("internal/bridge","Bilingual intent filters · 中英文意图识别"),
        ("internal/keymanager","Offline key management and backup drills · 离线密钥管理和双盘演练"),
        ("internal/releaseops","Release approval and verification · 发布审批及核验"),
        ("internal/update","Signed updates and timestamp evidence · 签名升级与时间戳证明"),
        (".github/","Independent builds · 独立构建与发布")]:
        if any(f.startswith(area) for f in files):rows.append("- "+text)
    rows+=["","## Downloads · 下载","","For personal installs choose **StarAfter**. Key Manager and Release Assistant are optional maintainer tools.","普通用户请选择 StarAfter。两款管理工具供维护者单独下载。","", "## Review · 风险复核",""]
    if any(x.startswith(("internal/update","internal/custody","internal/operator",".github/","tools/")) for x in files):
        rows.append("- Review signing, key handling and workflow permissions · 请核对签名、密钥处理和工作流权限。")
    rows.append("- Only published platforms are available. Verify the ZIP and its signed sidecar before use. · 仅已发布平台可用，请先核验 ZIP 及签名文件。")
    Path(path).write_text("\n".join(rows)+"\n",encoding="utf8")

def tests(src,path):
    counts={"pass":0,"skip":0,"fail":0}
    fail=set()
    for line in Path(src).read_text(encoding="utf8").splitlines():
        d=json.loads(line)
        a=d["Action"]
        if d.get("Test") and a in counts:counts[a]+=1
        if a=="fail":fail.add(d["Package"])
    Path(path).write_text("# Tests · 测试\n\nPassed / 通过 %d  \nSkipped / 跳过 %d  \nFailed / 失败 %d\n\n%s\n"%(counts["pass"],counts["skip"],counts["fail"],"\n".join(sorted(fail))),encoding="utf8")
    require(not fail and counts["pass"]>0,"tests failed or no tests ran")

if __name__=="__main__":
    p=argparse.ArgumentParser()
    p.add_argument("command",choices=("gate","notes","tests","preview"))
    p.add_argument("--out",default="notes.md")
    p.add_argument("--infile",default="tests.json")
    args=p.parse_args()
    if args.command=="gate":
        output("matrix="+json.dumps({"include":check()},separators=(",",":")))
    elif args.command=="preview":
        output("matrix="+json.dumps({"include":select("all")},separators=(",",":")))
    elif args.command=="notes":notes(args.out)
    else: tests(args.infile,args.out)
