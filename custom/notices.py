"""Collect third-party notices and record exact binary dependencies at packaging time."""
import json
import os
from pathlib import Path
import re
import subprocess


def run(*args, cwd=None):
    return subprocess.check_output(args, cwd=cwd, encoding="utf-8", env={**os.environ, "GOOS":"linux","GOARCH":"amd64","CGO_ENABLED":"0"})


def notices(bindir, commit):
    go = run("go", "env", "GOROOT").strip()
    runtime = Path(go) / "LICENSE"
    yield "Go runtime", runtime.read_text(encoding="utf-8")
    seen = set()
    for executable, path, entry in (("1panel-core","core","./cmd/server"),("1panel-agent","agent","./cmd/server"),("1panel-personal","custom/services",".")):
        meta = run("go", "version", "-m", str((bindir/executable).resolve()))
        if "vcs.revision="+commit not in meta or "vcs.modified=false" not in meta:
            raise ValueError(executable+" must be built from the current clean commit")
        if executable == "1panel-agent" and "personal_external_kvm" not in meta:
            raise ValueError("Build the personal agent using -tags personal_external_kvm")
        if "GOOS=linux" not in meta or "GOARCH=amd64" not in meta:
            raise ValueError("Expected linux/amd64")
        short = [line.strip() for line in meta.splitlines() if line.startswith(("\tmod\t","\tdep\t","\t=>\t"))]
        yield executable, "\n".join(short)
        mods = run("go", "list", "-deps", "-tags", "personal_external_kvm", "-f",
                   "{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}{{end}}", entry, cwd=path)
        for row in sorted(set(mods.splitlines())):
            if not row.strip():
                continue
            key, version, directory = row.split("\t")
            if (key,version) in seen or not directory:
                continue
            seen.add((key,version))
            for name, text in read_licenses(Path(directory)):
                yield key+" "+version+" / "+name,text
    frontend = Path("frontend")
    lock = json.loads((frontend/"package-lock.json").read_text(encoding="utf-8"))
    for relative, info in sorted(lock["packages"].items()):
        if not relative or info.get("dev"):
            continue
        directory = frontend / relative
        if not directory.is_dir() or directory.is_symlink():
            continue
        resolved = directory.resolve()
        if not resolved.is_relative_to((frontend/"node_modules").resolve()):
            raise ValueError("Unexpected frontend package path")
        key = relative.split("node_modules/")[-1]
        version = info.get("version","")
        if (key,version) in seen:
            continue
        seen.add((key,version))
        yield "npm "+key+" "+version, info.get("license") or "See package documentation"
        for name, text in read_licenses(directory):
            yield "npm "+key+" "+version+" / "+name,text


def read_licenses(directory):
    for f in sorted(directory.iterdir()):
        if not re.fullmatch(r"(?i)(licen[cs]e|notice|copying|copyright|authors)([-.][a-z0-9.-]+)?", f.name):
            continue
        if f.is_symlink() or not f.is_file() or f.stat().st_size > 1024*1024:
            continue
        data = f.read_bytes()
        if b"\0" not in data:
            yield f.name,data.decode("utf-8",errors="replace")


def generate(bindir, commit):
    return "".join("\n\n---- "+label+" ----\n\n"+str(body).strip()+"\n" for label,body in notices(bindir,commit)).encode("utf-8")
