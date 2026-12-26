"""One group at a time. Never replace an uploaded file or promote a prerelease."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile
import time
from pipeline import check, require, version

def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()

def group(product, platform, tag):
    suffix = "" if product == "starafter" else product + "-"
    target = suffix + platform
    archive = f"StarAfter-{suffix}{tag}-{platform}.zip"
    return [archive, archive+".sig.json", "SHA256SUMS-"+target] + [
        f"starafter-{target}-{arch}" + (".exe" if platform == "windows" else "")
        for arch in ("amd64", "arm64")]

def verify(folder, names, product, platform, tag, tool):
    archive, sidecar, sums, *programs = names
    subprocess.run([tool, "-product", product, "-platform", platform, "-version", tag,
                    "-file", folder/archive], check=True)
    signed = json.loads((folder/sidecar).read_bytes())["manifest"]["sha256"]
    for name in programs + [archive]:
        require(sha(folder/name) == signed[name], "program differs from signed manifest")
    want = "".join(f"{signed[name]}  {name}\n" for name in programs+[archive])
    require((folder/sums).read_bytes() == want.encode(), "checksum file differs")
    return {name: sha(folder/name) for name in names}

def gh(*args):
    return subprocess.check_output(["gh", "release", *args])

def state(tag):
    data = json.loads(gh("view", tag, "--json", "assets,isDraft,isPrerelease,tagName"))
    require(not data["isPrerelease"] and data["tagName"] == tag, "wrong release channel")
    return data

def remaining(data, expected):
    present = set()
    for a in data["assets"]:
        n = a["name"]
        if n in expected:
            require(a["state"] == "uploaded" and a.get("digest") == "sha256:"+expected[n],
                    "conflicting or incomplete public asset: " + n)
            present.add(n)
    return [n for n in expected if n not in present]

def publish():
    check()
    e = os.environ
    p, s, tag = e["PRODUCT"], e["PLATFORM"], version()
    root, temp = Path("dist"), Path(e["RUNNER_TEMP"])
    names = group(p,s,tag)
    expected = verify(root, names, p,s,tag,temp/"verify")
    try:
        data = state(tag)
    except subprocess.CalledProcessError:
        try:
            gh("create", tag, "--draft", "--verify-tag", "--title", "StarAfter ⭐ "+tag,
               "--notes-file", temp/"notes.md")
        except subprocess.CalledProcessError:
            time.sleep(3)  # A parallel platform may have opened the draft.
        data = state(tag)
    missing = remaining(data, expected)
    if missing:
        gh("upload", tag, *[root/n for n in missing])
    require(not remaining(state(tag), expected), "missing uploads")
    def download_and_verify():
        with tempfile.TemporaryDirectory() as scratch:
            gh("download", tag, "--dir", scratch, *[v for n in names for v in ("--pattern",n)])
            require(verify(Path(scratch),names,p,s,tag,temp/"verify") == expected, "remote mismatch")
    download_and_verify()
    check()
    if state(tag)["isDraft"]:
        gh("edit", tag, "--draft=false")
    require(not state(tag)["isDraft"], "release still in draft")
    download_and_verify()
    print("Published and verified / 已发布并核验", p,s,tag)

if __name__ == "__main__":
    publish()
