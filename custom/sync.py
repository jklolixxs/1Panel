#!/usr/bin/env python3
"""Check stable 1Panel releases and the separate v2 installer. No upstream writes."""
import argparse
import json
import os
import re
import subprocess
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
FORK = "jklolixxs/1Panel"
DEST = "https://github.com/" + FORK + ".git"
PANEL = "https://github.com/1Panel-dev/1Panel.git"
INSTALLER = "https://github.com/1Panel-dev/installer.git"
PROTECTED = (".github/", "core/custom/", "frontend/src/views/custom/", "custom/",
             "agent/app/service/custom_edge.go", "core/router/ro_custom.go", "core/router/ro_personal.go",
             "core/init/migration/migrations/personal.go", "core/init/migration/helper/personal",
             "frontend/src/routers/modules/personal.ts", "frontend/public/static/personal", "README.md")
STATE = Path("custom/upstream.json")


def call(*args, directory=ROOT, data=None, binary=False):
    p = subprocess.run(args, cwd=directory, input=data, stdout=subprocess.PIPE, check=True)
    return p.stdout if binary else p.stdout.decode("utf-8").strip()


def git(*args, **kw):
    return call("git", *args, **kw)


def sha(value):
    if not re.fullmatch("[a-f0-9]{40}", value):
        raise ValueError("Invalid commit identifier")
    return value


def latest():
    tag = call("gh", "api", "repos/1Panel-dev/1Panel/releases/latest", "--jq", ".tag_name")
    if not re.fullmatch(r"v\d+\.\d+\.\d+", tag):
        raise ValueError("Unexpected stable tag: " + tag)
    refs = git("ls-remote", PANEL, "refs/tags/"+tag, "refs/tags/"+tag+"^{}")
    panel = sha(refs.splitlines()[-1].split()[0])
    installer = sha(git("ls-remote", INSTALLER, "refs/heads/v2").split()[0])
    return {"tag": tag, "panel": panel, "installer": installer}


def ensure_destination():
    if os.environ.get("GITHUB_REPOSITORY") != FORK or os.environ.get("GITHUB_REF") != "refs/heads/main":
        raise SystemExit("Only the main branch of " + FORK + " can write candidates")
    if git("remote", "get-url", "--push", "--all", "origin") != DEST:
        raise SystemExit("Unexpected push destination")
    if git("rev-parse", "HEAD") != os.environ.get("GITHUB_SHA"):
        raise SystemExit("Only the checked-out main commit can prepare updates")


def stage(path, kind, before, after, info):
    od, nd = sha(before[kind]), sha(after[kind])
    source = PANEL if kind == "panel" else INSTALLER
    git("fetch", "--no-tags", "--no-recurse-submodules", "--depth=1", source, od, nd)
    if kind == "panel":
        excludes = [":(exclude)" + item.rstrip("/") for item in PROTECTED]
        patch = git("diff", "--binary", od, nd, "--", ".", *excludes, binary=True)
        changed = git("diff", "--name-only", od, nd).splitlines()
        ignored = [name for name in changed if name.startswith(PROTECTED)]
        if ignored:
            print("Excluded from upstream patch:", ", ".join(ignored))
        args = []
        info["tag"] = after["tag"]
        info["version"] = after["tag"] + "-custom.1"
    else:
        patch = git("diff", "--binary", od, nd, binary=True)
        args = ["--directory=custom/installer"]
    if patch:
        git("apply", "--3way", "--index", "--whitespace=nowarn", *args, "-", directory=path, data=patch)
    # Verify all changed paths before updating our own release metadata.
    names = git("diff", "--cached", "--name-only", "-z", directory=path).split("\0")
    for name in filter(None, names):
        if (kind == "panel" and name.startswith(PROTECTED)) or (
            kind == "installer" and not name.startswith("custom/installer/")
        ):
            raise ValueError("Protected file changed: " + name)
    info[kind] = nd
    (path/STATE).write_text(json.dumps(info, indent=2)+"\n", encoding="utf-8", newline="\n")
    ctl = path/"custom/installer/1pctl"
    content, count = re.subn("^ORIGINAL_VERSION=.*$", "ORIGINAL_VERSION="+info["version"],
                             ctl.read_text(encoding="utf-8"), flags=re.M)
    if count != 1:
        raise ValueError("Installer version field missing")
    ctl.write_text(content, encoding="utf-8", newline="\n")
    quick = path/"custom/installer/quick_start.sh"
    content = quick.read_text(encoding="utf-8")
    quick.write_text(content.replace("PANEL_CUSTOM_VERSION:-"+before["version"], "PANEL_CUSTOM_VERSION:-"+info["version"]), encoding="utf-8", newline="\n")
    git("add", "--", str(STATE), "custom/installer/1pctl", "custom/installer/quick_start.sh", directory=path)
    git("diff", "--cached", "--stat", directory=path)


def propose(kind, before, after, publish):
    branch = "sync/"+kind+"-"+sha(after[kind])[:12]
    title = "Sync " + kind + " " + (after["tag"] if kind == "panel" else after[kind][:12])
    ref = "refs/heads/"+branch
    if git("ls-remote", "--heads", DEST, ref):
        print(branch, "already exists; preserving local review edits")
        return
    with tempfile.TemporaryDirectory(prefix="personal-1panel-") as tmp:
        tree = Path(tmp)/"candidate"
        git("worktree", "add", "--detach", str(tree), "HEAD")
        try:
            stage(tree, kind, before, after, dict(before))
            if not publish:
                print("Dry run:", branch)
                return
            ensure_destination()
            git("-c", "user.name=github-actions[bot]", "-c",
                "user.email=41898282+github-actions[bot]@users.noreply.github.com",
                "commit", "-m", title, directory=tree)
            commit = sha(git("rev-parse", "HEAD", directory=tree))
            git("push", "origin", commit+":"+ref, directory=tree)
            print("Candidate:", "https://github.com/"+FORK+"/compare/main..."+branch)
            try:
                call("gh", "api", "--method", "POST", "repos/"+FORK+"/pulls",
                     "-f", "head="+branch, "-f", "base=main", "-f", "title="+title,
                     "-F", "draft=true", "-f", "body=仅在个人 Fork 内同步。合并前检查构建结果、HTTPS 与联动回归。")
            except subprocess.CalledProcessError:
                print("::warning::Draft PR unavailable. Candidate is available on the fork.")
            return commit
        finally:
            git("worktree", "remove", "--force", str(tree))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--publish", action="store_true", help="Only available on the fork's main workflow")
    parser.add_argument("--kind", choices=["panel", "installer", "all"], default="all")
    opts = parser.parse_args()
    if opts.publish:
        ensure_destination()
    before = json.loads((ROOT/STATE).read_text(encoding="utf-8"))
    after = latest()
    print("Current upstream:", after)
    errors = []
    commits = []
    for kind in ("panel", "installer"):
        if opts.kind not in (kind, "all"):
            continue
        if before[kind] == after[kind]:
            print(kind, "up to date")
            continue
        if kind == "panel":
            def version(tag):
                return tuple(map(int, tag[1:].split(".")))
            if version(after["tag"]) <= version(before["tag"]):
                raise SystemExit("Refusing an upstream downgrade or retag")
        try:
            candidate = propose(kind, before, after, opts.publish)
            if candidate:
                commits.append(candidate)
        except (ValueError, subprocess.CalledProcessError) as exc:
            errors.append(kind)
            print("::error::", kind, str(exc))
    if opts.publish:
        if not commits and os.environ.get("GITHUB_EVENT_NAME") == "workflow_dispatch":
            commits.append(sha(os.environ["GITHUB_SHA"]))
        with open(os.environ["GITHUB_OUTPUT"], "a", encoding="utf-8") as out:
            print("commits="+json.dumps(commits), file=out)
    if errors:
        raise SystemExit("Review required: " + ", ".join(errors))


if __name__ == "__main__":
    main()
