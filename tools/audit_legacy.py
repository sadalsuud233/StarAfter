"""Read-only comparison. Does not run downloaded code or authorize releases."""
import argparse, hashlib, io, json, pathlib, subprocess, zipfile
from concurrent.futures import ThreadPoolExecutor

repo = "sadalsuud233/StarAfter"

def gh(*args):
    for attempt in range(3):
        try:
            return subprocess.check_output(["gh", *args], timeout=150)
        except (subprocess.CalledProcessError, subprocess.TimeoutExpired):
            if attempt==2: raise

def digest(data):
    return hashlib.sha256(data).hexdigest()

def audit(tag, folder):
    version = tag[1:]
    rel = json.loads(gh("api", "repos/"+repo+"/releases/tags/"+tag))
    assert rel["tag_name"] == tag and not rel["draft"] and not rel["prerelease"]
    sha = json.loads(gh("api","repos/"+repo+"/commits/"+tag))["sha"]
    assert subprocess.check_output(["git","rev-parse",tag+"^{commit}"]).decode().strip() == sha
    def download(a):
        data = gh("api", "repos/"+repo+"/releases/assets/"+str(a["id"]), "-H", "Accept: application/octet-stream")
        if "sha256:"+digest(data) != a["digest"] or len(data) != a["size"]:
            raise ValueError("asset mismatch: "+a["name"])
        return a["name"], data
    with ThreadPoolExecutor(max_workers=3) as pool:
        assets = dict(pool.map(download, rel["assets"]))
    covered = set()
    for line in assets["SHA256SUMS"].decode().splitlines():
        h, n = line.split()
        assert h == digest(assets[n])
        covered.add(n)
    bundle = "StarAfter-"+tag+"-full.zip"
    matches, different, line_endings = [], [], []
    with zipfile.ZipFile(io.BytesIO(assets[bundle])) as z:
        assert len(z.namelist())==len(set(z.namelist())) and sum(i.file_size for i in z.infolist()) < 150*1024**2
        tree = subprocess.check_output(["git","ls-tree","-r","--name-only",sha]).decode().splitlines()
        for n in z.namelist():
            assert n.startswith("StarAfter/") and ".." not in n and "\\" not in n
            f=n[len("StarAfter/"):]
            if f.startswith("dist/"):
                key=f[5:]
                if key=="SHA256SUMS":
                    for l in z.read(n).decode().splitlines():
                        h, name=l.split()
                        assert digest(assets[name])==h
                else:
                    assert z.read(n)==assets[key] and key in covered
                continue
            original = subprocess.check_output(["git","show",sha+":"+f]) if f in tree else None
            current=z.read(n)
            if original is not None and current.replace(b"\r\n",b"\n")==original.replace(b"\r\n",b"\n"):
                if original!=current:
                    line_endings.append(f)
                matches.append(f)
            else:
                different.append(f)
    binaries = {n for n in assets if n.startswith("starafter-")}
    if not binaries.issubset(covered) or len(binaries)!=4:
        raise ValueError("unexpected binary set")
    report=dict(tag=tag,commit=sha,assets=len(assets),covered=sorted(covered),source_matches=len(matches),line_endings=line_endings,different=different,missing=sorted(set(tree)-set(matches)-set(different)),approved=False)
    (folder/(tag+"-audit.json")).write_text(json.dumps(report,indent=2))
    if not report["missing"] and all(f in {"README.md","README.zh-CN.md","INSTALL.md","docs/development.md"} for f in different):
        draft=dict(at=0,entries=[dict(version=version,target=n,sha256=digest(assets[n])) for n in sorted(covered|{bundle})])
        (folder/(tag+"-review-request.json")).write_text(json.dumps(draft,indent=2))
    print(json.dumps(report))

if __name__=="__main__":
    p=argparse.ArgumentParser()
    p.add_argument("folder",type=pathlib.Path)
    args=p.parse_args()
    args.folder.mkdir(parents=True,exist_ok=True)
    for tag in ("v0.1.1","v0.1.2"):
        audit(tag,args.folder)
