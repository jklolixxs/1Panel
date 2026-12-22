#!/usr/bin/python3
"""从本仓库的旧发行包升级，保留原配置并支持回退。以 python3 -I 运行。"""
import fcntl
import hashlib
import json
import os
import platform
import re
import shutil
import signal
import socket
import sqlite3
import ssl
import subprocess
import sys
import tempfile
import time
from pathlib import Path

PKG = Path(__file__).resolve().parent
BIN = Path("/usr/local/bin")
NAMES = ("1panel-core", "1panel-agent", "1pctl")
LEGACY = "v2.6.1-custom.1"
# v2.6.1-xray.1 used the stock version string. Identify both installed
# executables by their signed release hashes before allowing migration.
XRAY_BUILDS = {
    "v2.6.1": {
        "1panel-core": "96d410046eaa127c03a4acf830d36f1eaf42c8c9a245b4462b7a8c89abbaf822",
        "1panel-agent": "75868d99db6f3590a7312261310d06a6f93bc228738394cd9b959797d00100b0",
    },
    "v2.6.1-xray.2": {
        "1panel-core": "c0e76a854b9f546c9d7947e97880f243e7b90c573ff9c6088ea2d63e263132e8",
        "1panel-agent": "3d4469b1e49e24ebdb9cc4743075c0d03fa0b4757f52b7a70e9ea2a0be36f5d1",
    },
}
ROW = "20261221-standalone-xray"
os.environ["PATH"] = "/usr/sbin:/usr/bin:/sbin:/bin"
os.umask(0o077)


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def check_source(version):
    if version in XRAY_BUILDS:
        for name, digest in XRAY_BUILDS[version].items():
            require(hashlib.sha256((BIN / name).read_bytes()).hexdigest() == digest,
                    "当前程序与原 Xray 发行包不一致，已停止。")
        return "from-xray"
    require(version == LEGACY, "仅支持 v2.6.1-custom.1、v2.6.1-xray.1 或 v2.6.1-xray.2。新版请使用面板内更新。")
    origin = json.loads(Path("/usr/local/lib/1panel-custom/source.json").read_text())
    require(origin.get("version") == LEGACY and origin.get("commit") == "56a4e767f19e0af8820a719a936fa6aa5146f348",
            "当前程序与旧自用版发行记录不一致。")
    return "from-custom"


def systemctl(*args, check=True):
    return subprocess.run(["systemctl", *args], check=check,
                          stdout=subprocess.DEVNULL, stderr=None if check else subprocess.DEVNULL, timeout=180).returncode == 0


def preferences(database):
    with sqlite3.connect(database.as_uri() + "?mode=ro", uri=True) as conn:
        return dict(conn.execute("SELECT key, value FROM settings WHERE key IN "
                                 "('SSL','BindAddress','ServerPort','HideMenu','SystemVersion')"))


def ready(database, expected_ssl, retries):
    for _ in range(retries):
        try:
            info = preferences(database)
            addr = info["BindAddress"] or "127.0.0.1"
            addr = {"0.0.0.0": "127.0.0.1", "::": "::1"}.get(addr, addr)
            if (info["SSL"] == expected_ssl and Path("/etc/1panel/agent.sock").is_socket()
                    and all(systemctl("is-active", "--quiet", n, check=False) for n in NAMES[:2])):
                with socket.create_connection((addr, int(info["ServerPort"])), 2) as conn:
                    if expected_ssl == "Enable":
                        # 仅核对本机面板能完成 TLS 握手。无需登录或发送任何凭据。
                        ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
                        ctx.check_hostname = False
                        ctx.verify_mode = ssl.CERT_NONE
                        with ctx.wrap_socket(conn) as tls:
                            if tls.getpeercert(binary_form=True):
                                return
                    else:
                        conn.sendall(b"GET / HTTP/1.0\r\nHost: localhost\r\n\r\n")
                        if conn.recv(5) == b"HTTP/":
                            return
        except (OSError, sqlite3.Error):
            pass
        time.sleep(1)
    raise RuntimeError("无法确认面板及 Agent 的运行状态，请检查日志。")


def atomic(src, dest, mode):
    fd, temp = tempfile.mkstemp(dir=dest.parent)
    try:
        with os.fdopen(fd, "wb") as out, src.open("rb") as reader:
            shutil.copyfileobj(reader, out)
            os.fchmod(out.fileno(), mode)
            os.fsync(out.fileno())
        os.replace(temp, dest)
    finally:
        if os.path.exists(temp):
            os.unlink(temp)


def snapshot(database, parent):
    backup = Path(tempfile.mkdtemp(prefix="switch-", dir=parent))
    for n in NAMES:
        shutil.copy2(BIN / n, backup / n)
    with sqlite3.connect(database.as_uri()+"?mode=ro", uri=True) as src, sqlite3.connect(backup/"core.db") as dst:
        src.backup(dst)
    print("本次备份", backup, flush=True)
    return backup


def restore(backup, database):
    for n in NAMES:
        atomic(backup / n, BIN / n, (backup / n).stat().st_mode & 0o777)
    # 只回退菜单、版本和本模块的迁移记录，保留后续产生的用户和站点数据。
    old = preferences(backup / "core.db")
    with sqlite3.connect(backup / "core.db") as src, sqlite3.connect(database) as conn:
        for key in ("HideMenu", "SystemVersion", "SSL"):
            conn.execute("UPDATE settings SET value=? WHERE key=?", (old[key], key))
        conn.execute("DELETE FROM migrations WHERE id=?", (ROW,))
        if src.execute("SELECT 1 FROM migrations WHERE id=?", (ROW,)).fetchone():
            conn.execute("INSERT INTO migrations(id) VALUES(?)", (ROW,))


def main():
    require(os.geteuid() == 0 and platform.machine() == "x86_64" and Path("/run/systemd/system").is_dir(),
            "需要 Linux x86_64、systemd 和 root。")
    args = sys.argv[1:] or ["--check"]
    undo = len(args) == 2 and args[0] == "--rollback"
    require(args in (["--check"], ["--apply"]) or undo,
            "用法为 --check、--apply 或 --rollback /绝对路径/备份目录")
    lock = open("/run/1panel-custom-upgrade.lock", "a")
    fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
    subprocess.run(["sha256sum", "--check", "--quiet", "FILES.sha256"], check=True, cwd=PKG)
    for n in NAMES:
        existing = BIN / n
        require(existing.is_file() and not existing.is_symlink() and existing.stat().st_uid == 0,
                "未识别标准的本机安装文件。")
    for unit in ("1panel-edge", "1panel-personal"):
        if systemctl("is-active", "--quiet", unit, check=False) or systemctl("is-enabled", "--quiet", unit, check=False):
            raise RuntimeError("旧版附加服务仍在运行或已设为开机启动，请先完成业务切换。未停止 " + unit)
    text = (BIN/"1pctl").read_text()
    vals = dict(x.split("=", 1) for x in text.splitlines() if re.match(r"^[A-Z_]+=", x))
    root = Path(vals["BASE_DIR"]) / "1panel"
    database = root / "db/core.db"
    require(root.is_absolute() and database.resolve() == database and database.is_file(), "无法确认原安装目录。")
    parent = root / "xray-migrations"
    require(not parent.is_symlink(), "备份目录不能是软链接。")
    info = preferences(database)
    build = json.loads((PKG / "source.json").read_text())["build"]
    template = (PKG / "1pctl").read_text().splitlines()
    require(re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+-xray\.[0-9]+", build)
            and "ORIGINAL_VERSION=" + build in template, "安装包的发行标签与 1pctl 不一致。")
    if undo:
        src = Path(args[1])
        marker = "from-xray" if (src / "from-xray").is_file() else "from-custom"
        require(src.is_absolute() and src.resolve() == src and src.parent == parent and src.name.startswith("switch-")
                and (src / marker).is_file() and src.stat().st_uid == 0 and not src.stat().st_mode & 0o077,
                "请指定本工具创建的原始备份。")
        require(vals["ORIGINAL_VERSION"] == build, "安装版本不匹配。")
        for n in NAMES[:2]:
            require(hashlib.sha256((BIN/n).read_bytes()).digest() == hashlib.sha256((PKG/n).read_bytes()).digest(),
                    "程序已变更，不能直接回退。")
        if marker == "from-custom":
            binding = root / "xray/binding.json"
            require(not binding.exists() or not json.loads(binding.read_bytes()).get("Active"), "回退前请先在面板解除 OpenResty 联动。")
        previous = preferences(src / "core.db")
        target_ssl = previous["SSL"]
        target_version = LEGACY
        if marker == "from-xray":
            target_version = previous["SystemVersion"]
            require(target_version in XRAY_BUILDS, "无法识别备份中的版本。")
    else:
        marker = check_source(vals["ORIGINAL_VERSION"])
        keys = ("BASE_DIR", "ORIGINAL_PORT", "ORIGINAL_ENTRANCE", "ORIGINAL_USERNAME", "ORIGINAL_PASSWORD", "LANGUAGE", "PANEL_EDITION")
        control = "".join((k+"="+vals[k] if k in keys else line)+"\n"
                          for line in template for k in (line.split("=", 1)[0],))
        target_ssl = info["SSL"]
        target_version = build
    ready(database, info["SSL"], 4)
    if args == ["--check"]:
        print("旧版检查通过。未替换程序。迁移会保留面板的 SSL 选择。")
        return
    parent.mkdir(mode=0o700, exist_ok=True)
    require(parent.stat().st_uid == 0 and not parent.stat().st_mode & 0o077, "请检查备份目录权限。")
    signal.signal(signal.SIGTERM, lambda *_: sys.exit(1))
    backup = None
    try:
        systemctl("stop", *NAMES[:2])
        backup = snapshot(database, parent)
        if undo:
            restore(src, database)
        else:
            (backup/"official-1pctl").write_text(control)
            subprocess.run(["bash", "-n", str(backup/"official-1pctl")], check=True)
            for n in NAMES[:2]:
                atomic(PKG / n, BIN / n, 0o755)
            atomic(backup/"official-1pctl", BIN/"1pctl", 0o700)
        systemctl("start", *NAMES[:2])
        ready(database, target_ssl, 50)
        after = preferences(database)
        require(("Xray-Menu" in after["HideMenu"]) == (target_version != LEGACY) and
                after["SystemVersion"] == target_version, "版本或菜单校验失败。")
        if not undo:
            (backup / marker).touch()
    except BaseException:
        signal.signal(signal.SIGTERM, signal.SIG_IGN)
        signal.signal(signal.SIGINT, signal.SIG_IGN)
        if backup:
            systemctl("stop", *NAMES[:2])
            restore(backup, database)
        systemctl("start", *NAMES[:2])
        ready(database, info["SSL"], 50)
        print("已重新启动切换前的版本。", file=sys.stderr)
        raise
    print("已回退到旧版，请使用原入口登录。" if undo else "迁移成功。请用原入口登录，侧栏可见 Xray。")


if __name__ == "__main__":
    try:
        main()
    except (RuntimeError, KeyError, ValueError, OSError, sqlite3.Error, subprocess.SubprocessError) as exc:
        sys.exit("切换中止，请核对面板服务和备份。" + str(exc))
