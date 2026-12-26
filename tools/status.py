"""Render only complete, already uploaded release groups. Retry README races."""
import base64
import json
import os
from pathlib import Path
import subprocess
import time
import sys
from pipeline import products, systems, version

base = "repos/sadalsuud233/StarAfter"
def gh(*args,data=None):
    return subprocess.check_output(["gh",*args],input=data)

def render(text,tag,assets,zh):
    rows=["| "+("程序" if zh else "Program")+" | Windows | Linux / WSL | macOS |","| --- | --- | --- | --- |"]
    for product,title in products.items():
        row=[title]
        for system in systems:
            suffix=("" if product=="starafter" else product+"-")
            name=f"StarAfter-{suffix}{tag}-{system}.zip"
            sums="SHA256SUMS-"+suffix+system
            binaries={"starafter-"+suffix+system+"-"+arch+(".exe" if system=="windows" else "") for arch in ("amd64","arm64")}
            if {name,name+".sig.json",sums}|binaries <= assets:
                url=f"https://github.com/sadalsuud233/StarAfter/releases/download/{tag}/"
                row.append(f"[ZIP ✓]({url}{name}) · [SIG]({url}{name}.sig.json) · [SHA]({url}{sums})")
            else:row.append("待发布" if zh else "Pending")
        rows.append("| "+" | ".join(row)+" |")
    start,end="<!-- availability -->","<!-- /availability -->"
    head,rest=text.split(start,1)
    _,tail=rest.split(end,1)
    return head+start+"\n\n"+"\n".join(rows)+"\n\n"+end+tail

if __name__=="__main__":
    tag=version()
    for filename in ("README.md","README.zh-CN.md","DOWNLOADS.md"):
        zh=filename!="README.md"
        if "--init" in sys.argv:
            p=Path(filename)
            p.write_text(render(p.read_text(encoding="utf8"),tag,set(),zh),encoding="utf8",newline="\n")
            continue
        if os.environ.get("GITHUB_REF")!="refs/tags/"+tag:
            raise ValueError("unexpected tag")
        path=base+"/contents/"+filename
        for attempt in range(6):
            try:
                current=base64.b64decode(gh("api",base+"/contents/VERSION","--jq",".content")).decode().strip()
                if "v"+current!=tag:break
                doc=json.loads(gh("api",path))
                text=base64.b64decode(doc["content"]).decode()
                rel=json.loads(gh("api",base+"/releases/tags/"+tag))
                if rel["draft"] or rel["prerelease"]:break
                assets={a["name"] for a in rel["assets"] if a["state"]=="uploaded"}
                new=render(text,tag,assets,zh)
                if text!=new:
                    data=dict(sha=doc["sha"],branch="main",message=f"Update {tag} downloads in {filename}",content=base64.b64encode(new.encode()).decode())
                    gh("api","-X","PUT",path,"--input","-",data=json.dumps(data).encode())
                break
            except subprocess.CalledProcessError:
                if attempt==5:raise
                time.sleep(2**attempt)
