# 1Panel · 独立 Xray 分区

这是基于 [1Panel 社区版 v2.6.1](https://github.com/1Panel-dev/1Panel/tree/6a889e606473884bf3e8f9730584147d9a67efb6) 的个人构建，沿用 GPLv3，与 1Panel 官方及 FIT2CLOUD 无隶属关系。**本版只对面板增加 Xray 分区及必要接入点**。管理入口、SSL、登录、网站和升级沿用上游逻辑。面板内显示 v2.6.1，发行标签为 `v2.6.1-xray.1`。

[最新正式版](https://github.com/jklolixxs/1Panel/releases/latest) · [在线脚本](../custom/installer/quick_start.sh) · [发布公钥](../custom/release.pub) · [构建与验证](XRAY-BUILD.md) · [旧版手册](https://github.com/jklolixxs/1Panel/blob/v2.6.1-custom.1/docs/PERSONAL.md)

## 固定命令

脚本在每次执行时读取本仓库最新正式版的清单。版本号只出现在发布文件中，下列命令可以直接保存。任选与主机相符的一种操作。首次执行前请核对脚本和公钥。请在自己控制的服务器目录中操作，避免覆盖同名脚本。已是 root 时可去掉 `sudo`。

### 旧版升级

**仅支持本仓库 v2.6.1-custom.1 的标准 systemd 安装。** 需要 Linux x86_64、Python 3.9+（含 SQLite、SSL）和 diffutils。请先做好独立备份，保留 SSH 会话并预留短暂的面板维护窗口。官方版及其他分支请勿使用本迁移流程。

```bash
curl -fsSL --proto '=https' --proto-redir '=https' \
  https://github.com/jklolixxs/1Panel/releases/latest/download/1panel-personal.sh \
  -o 1panel-personal.sh && sudo bash 1panel-personal.sh --upgrade
```

- 想先检查时，在末尾追加 `--check`。脚本会校验安装包，检查原版本、服务和 SSL 状态，保留现有程序。使用同一命令去掉 `--check` 即可迁移。
- 迁移会先检查旧附加服务。若 `1panel-edge` 或 `1panel-personal` 还在运行或已启用自启，脚本会停止。请先确认业务已切换，再按旧版手册处理相应服务。脚本不会代你停掉这些服务。
- 通过检查后会短暂重启 Core 和 Agent，在原面板目录的 `xray-migrations` 下备份原程序、1pctl 和 Core 数据库。**记下终端显示的本次备份路径。** 如果切换期间服务检查失败，工具会尝试恢复原程序。旧版的附加功能入口将移除，旧业务文件和已有 Docker 容器保留。
- **继续用原登录地址和账号**。升级保留管理端口、安全入口和 SSL 选择。原来用 HTTPS 的服务器升级后仍使用 HTTPS。确需改回 HTTP 时，可在可信管理网络或隧道中执行 `sudo 1pctl reset https`，再把原地址的协议改为 HTTP。
- 再次执行时，如果 Core 和 Agent 均与最新包相同，会提示无需升级。官方面板的在线更新会替换本构建，保留独立分区请使用本仓库发布的升级入口。

### 全新安装

**适用于尚未安装过 1Panel 的 Linux x86_64 主机**。已在 Debian 12、systemd 下验证。准备 Bash、curl、CA 证书、OpenSSL、tar、gzip、coreutils、awk、util-linux、iproute2 和管理员权限。安装时已有 Docker 可以沿用。

```bash
curl -fsSL --proto '=https' --proto-redir '=https' \
  https://github.com/jklolixxs/1Panel/releases/latest/download/1panel-personal.sh \
  -o 1panel-personal.sh && sudo bash 1panel-personal.sh --lang zh
```

默认安装到 `/opt/1panel`，可在命令末尾加 `--install-dir /srv` 改为 `/srv/1panel`。目标目录已经存在时会停止。按提示设置端口、安全入口、账号和密码。脚本会关闭安装器的 Docker 镜像加速配置选项。已有容器和 Xray 配置需要安装后手动关联。

新装后使用终端给出的完整 HTTP 登录地址。请限制管理端口的访问范围。远程管理请使用面板 SSL 或可信隧道，避免把明文管理入口暴露到公网。

### 下载、验签与回退

固定下载地址为 [1panel-personal.sh](https://github.com/jklolixxs/1Panel/releases/latest/download/1panel-personal.sh)。如果已经保存了核对过的新版脚本，可以直接复用。

```bash
bash 1panel-personal.sh --verify
sudo bash 1panel-personal.sh --upgrade --check
```

第一条验证签名、安装包哈希和包内文件，不执行安装。第二条用于已装旧版的服务器。脚本将校验清单、签名和安装包限定到同一版本。下载或校验失败会中止。脚本结束时清理临时下载。

如需离线校验或回退，请使用[本次迁移对应的 Release](https://github.com/jklolixxs/1Panel/releases/tag/v2.6.1-xray.1)。在同一空目录准备 `1panel-personal.sh`、两个 tar.gz 压缩包、`xray-only.patch`、`SHA256SUMS`、`SHA256SUMS.sig` 及已核对的公钥 `release.pub`。发布公钥文件的 SHA-256 为 `0f34aae203f2e04feb49570f1f47c1d7cd9c13a3c27c2b920f8c7d90f85b8835`，沿用旧自用版公钥。

```bash
openssl dgst -sha256 -verify release.pub -signature SHA256SUMS.sig SHA256SUMS &&
sha256sum -c SHA256SUMS &&
tar -xzf 1panel-v2.6.1-xray.1-linux-amd64.tar.gz --no-same-owner &&
cd 1panel-v2.6.1-xray.1-linux-amd64 &&
sha256sum --check --quiet FILES.sha256
```

安装包内的 `START.md` 说明了离线安装和手动迁移。若需**回退到旧自用版**，先在面板上解除本模块已应用的 OpenResty 联动。将以下示例路径换成升级时打印的实际路径，在上面已解压并完成校验的目录执行。

```bash
sudo python3 -I migrate.py --rollback /opt/1panel/xray-migrations/switch-实际目录名
```

回退会还原旧程序、菜单、版本号和原 SSL 选择。后续编辑的业务文件仍保留，不会用旧数据库覆盖新的账号和网站数据。请妥善保护备份，避免外泄。

## 打开独立分区

使用主节点管理员账号登录，在左侧「网站」和「数据库」之间打开 **Xray**。已有服务端可以直接关联，跳过配置生成。安装包不含 Xray、OpenResty 和业务配置。

![独立 Xray 菜单与配置列表](xray/files.png)

## 直接使用现有配置

1. 进入 **Xray → 配置文件**。只有一个候选容器时会预填路径，出现多个时请选服务端。使用 `-confdir /etc/xray` 的项目可直接填 `/etc/xray`，也能选「宿主机路径」并输入实际挂载目录的绝对路径。Compose 中的相对路径 `./xray` 需要换成对应的绝对路径。检查预览后再「确认关联」。
2. 在列表中点文件名打开编辑器。支持 UTF-8 JSON、JSONC 和注释（`//`、`#`、`/* … */`），单文件上限 2 MiB。只读挂载由面板从宿主机侧编辑。保存会校验语法，保留旧文件的权限和属主，备份上一版。发生并发改动时请先重新读取。备份和关联记录保存在面板数据目录的 `xray` 子目录中。
3. 保存只改磁盘文件。请在确认入站、端口和路由兼容之后，按需要单独「重启容器」。重启会按容器原来的启动命令加载所有生效文件，已有连接会中断。单个文件直接挂载时，如果重启后仍加载旧文件，可能需要原 Compose 项目重新创建容器，再回到面板重新选择。
4. 想再关联别的容器或路径，使用「更换关联」。已应用网关时先按需解除联动，再解除容器关联。解除容器关联只清空容器和路径记录，保留已编辑的文件与备份。

[查看关联界面](xray/bind.png) · [查看编辑器](xray/edit.png)

## OpenResty 联动

用本机 Docker 的 host 网络运行 Xray 和 OpenResty。联动管理一组业务域名和两个入站。原项目中的其他配置文件不会因预览或应用联动而被改写。

| 联动选项 | 建议选择 |
| --- | --- |
| REALITY / Vision 配置 | `03_VLESS_Reality_Vision.json` |
| XHTTP 配置 | `04_VLESS_XHTTP.json` |
| OpenResty 容器 | 使用 host 网络、运行中的 OpenResty 服务 |
| 容器内的 conf.d 目录 | 1Panel 常用 `/usr/local/openresty/nginx/conf/conf.d`，以实际挂载及 include 为准 |
| 业务域名 | 可留空自动识别，也可填同时匹配 REALITY serverNames 和 XHTTP host 的域名 |
| 网站来源 | 同一域名、运行中的 HTTP 静态站或反代站，也可选内置页面 |
| 1Panel 业务证书 | 选覆盖该域名、未过期且私钥配对的证书 |

![选择入站、网站和业务证书](xray/gateway.png)

1. 普通网站请求经 Xray 的 REALITY 回落到本机 OpenResty，再交给来源站或内置页面。指定路径转到本机 XHTTP 入站。Xray 自己处理 Vision 连接。业务入口和管理面板端口必须分开。
2. 回落目标须为 `127.0.0.1:高端口`，支持 `target` 或 `dest`，PROXY 版本可为 0、1 或 2。XHTTP 在 `127.0.0.1` 上明文监听，使用单独的路径。两个入站也可以位于同一份完整配置中。
3. 如果旧 Nginx 已占用回落端口，可在编辑器里仅把 REALITY 的回落目标调整为**另一个空闲的回环高端口**，保存后暂不重启。重新预览并应用 OpenResty，确认就绪后再重启 Xray。不要让新旧两套 Web 服务同时占用同一监听地址和端口。联动不会代替你停掉原 Nginx。
4. 确认后只写入专用 `1panel-xray-link.conf` 及该站点的证书副本，检测 OpenResty 配置、重载并核对本机 TLS 证书和 HTTP/2。失败时尝试恢复原配置。已应用的文件遭外部修改时会停止覆盖。证书续期或入站变化后需重新预览、应用。
5. 「解除联动」会清除本模块的专用配置与证书副本并重新加载 OpenResty。依赖这条回落链路的请求会中断，请提前安排替代入口。

[联动预览](xray/plan.png) · [端口冲突提示](xray/conflict.png) · [应用后](xray/applied.png) · [手机宽度](xray/mobile.png)

## 在面板生成新配置

参考了 [3x-ui](https://github.com/MHSanaei/3x-ui/tree/10ab4330ce04937bb71787e836ac933d4c3bc2a4) 的多客户端和配置生成流程。[生成器](xray/generator.png)独立工作，不需要安装另一个面板。选择「入站分片」可以沿用其他配置文件的出站、DNS 和路由。选择「完整配置」将额外生成日志和直连出站。

![为两个客户端生成并分开导出](xray/exports.png)

- 指定域名、入口、两个回环端口、路径和 1 至 100 个客户端。默认只监听本机，需接受外部连接时自行选择监听范围。生成器每次创建新的 UUID、密钥及短 ID。生成预览不会修改服务器。
- 下载服务端 JSON，再选择具体客户端分别下载 Vision 或 XHTTP。两份客户端文件默认都使用 `127.0.0.1:10808` 的 SOCKS 入口，请按需分别运行。预览默认隐藏凭据，下载文件包含实际凭据。
- 关联目录后可另存为新文件，不能覆盖同名文件。保存后点击[「用此文件联动 OpenResty」](xray/created.png)即可带入两个入站。若已有相同的入站标签或端口，请勿把重复配置放进现有生效目录。只想保留原来的客户端身份时请直接编辑原文件。
- 截图中所有域名、证书、账号、路径和容器均来自隔离测试环境。
