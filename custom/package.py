#!/usr/bin/env python3
"""Package a clean, tested checkout and a matching GPL source archive."""
import argparse
import gzip
import hashlib
import io
import json
import os
import re
import subprocess
import tarfile

from notices import generate
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
os.chdir(ROOT)


def run(*args):
    return subprocess.check_output(args).decode("utf-8").strip()


def digest(file):
    with file.open("rb") as stream:
        result = hashlib.sha256()
        for chunk in iter(lambda: stream.read(1024 * 1024), b""):
            result.update(chunk)
        return result.hexdigest()


def archive(path, prefix, files, epoch):
    with path.open("wb") as dest, gzip.GzipFile(filename="", fileobj=dest, mode="wb", mtime=epoch, compresslevel=6) as gz:
        with tarfile.open(fileobj=gz, mode="w|") as tar:
            for name, content in sorted(files.items()):
                info = tarfile.TarInfo(prefix + "/" + name)
                info.mtime = epoch
                info.mode = 0o755 if name.endswith(".sh") or name in ("1panel-core","1panel-agent","1pctl","personal/1panel-personal") else 0o644
                if isinstance(content, Path):
                    info.size = content.stat().st_size
                    with content.open("rb") as f:
                        tar.addfile(info, f)
                else:
                    info.size = len(content)
                    tar.addfile(info, io.BytesIO(content))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--bin", default=ROOT/"build", type=Path)
    parser.add_argument("--out", default=ROOT/"dist", type=Path)
    args = parser.parse_args()
    if run("git","status","--porcelain","--untracked-files=no"):
        raise SystemExit("Commit the tested source first")
    manifest = json.loads(Path("custom/upstream.json").read_text(encoding="utf-8"))
    epoch = int(run("git","show","-s","--format=%ct","HEAD"))
    commit = run("git","rev-parse","HEAD")
    version = manifest["version"]
    if not re.fullmatch(r"v\d+\.\d+\.\d+-custom\.\d+", version):
        raise ValueError("Invalid version")
    prefix = "1panel-" + version
    package = prefix + "-linux-amd64"
    args.out.mkdir(parents=True,exist_ok=True)
    source = args.out/(prefix+"-source.tar.gz")
    binary = args.out/(package+".tar.gz")
    subprocess.run(["git","archive","--format=tar.gz","--prefix="+prefix+"-source/","-o",str(source),commit],check=True)
    files = {}
    for item in run("git","ls-files","custom/installer","custom/edge").splitlines():
        p = Path(item)
        if p.name in (".gitignore","README.md","quick_start.sh"):
            continue
        name = item.removeprefix("custom/installer/").removeprefix("custom/")
        files[name] = p
    for name in ("1panel-core","1panel-agent"):
        p = args.bin/name
        with p.open("rb") as f:
            elf = f.read(20)
        if elf[:5] != b"\x7fELF\x02" or elf[18:20] != b"\x3e\x00":
            raise ValueError("Expected linux/amd64 binary: "+name)
        files[name]=p
    files["personal/1panel-personal"]=args.bin/"1panel-personal"
    for name in ("1panel-personal.service","control.sh"):
        files["personal/"+name]=Path("custom/services")/name
    files["LICENSE"]=Path("LICENSE")
    files["README.md"]=Path("README.md")
    for name in ("docs/PERSONAL.md","docs/UPSTREAM.en.md","custom/edge/NOTICE.md","custom/installer/LICENSE",
                 "custom/installer/quick_start.sh","custom/release.pub","custom/upstream.json",".github/workflows/personal-upstream.yml"):
        files[name]=Path(name)
    for name in run("git","ls-files","docs/personal").splitlines():
        files[name]=Path(name)
    files["THIRD-PARTY-NOTICES.txt"]=generate(args.bin,commit)
    files["kvm.sha256"]=Path("custom/kvm.sha256")
    files["release.pub"]=Path("custom/release.pub")
    files["source.json"]=(json.dumps(dict(manifest,commit=commit),indent=2)+"\n").encode()
    hashes = [(digest(v) if isinstance(v,Path) else hashlib.sha256(v).hexdigest())+"  "+k+"\n" for k,v in sorted(files.items())]
    files["FILES.sha256"]="".join(hashes).encode()
    archive(binary,package,files,epoch)
    (args.out/"SHA256SUMS").write_text("".join(digest(p)+"  "+p.name+"\n" for p in (binary,source)), encoding="utf-8", newline="\n")
    print("Packaged", version, "at", commit, "in", args.out)


if __name__=="__main__":
    main()
