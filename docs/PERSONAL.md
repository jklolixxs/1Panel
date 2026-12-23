# 1Panel · 独立 Xray 分区

这是基于 [1Panel 社区版 v2.6.1](https://github.com/1Panel-dev/1Panel/tree/6a889e606473884bf3e8f9730584147d9a67efb6) 的个人构建，沿用 GPLv3，与 1Panel 官方及 FIT2CLOUD 无隶属关系。Xray 使用本机管理员会话。网站板块增加了联动影响提示与 TCP 443 冲突保护。

[最新正式版](https://github.com/jklolixxs/1Panel/releases/latest) · [在线脚本](../custom/installer/quick_start.sh) · [发布公钥](../custom/release.pub) · [构建与验证](XRAY-BUILD.md) · [旧版手册](https://github.com/jklolixxs/1Panel/blob/v2.6.1-custom.1/docs/PERSONAL.md)

## 面板内更新

从 v2.6.1-xray.2 起，面板在管理员打开面板时检查更新，也可以手动点击页脚的「更新」。版本记录和说明取自 [jklolixxs/1Panel 的 Releases](https://github.com/jklolixxs/1Panel/releases)。检查时验证最新正式版的 `SHA256SUMS` 和对应标签下的 `SHA256SUMS.sig`，下载后校验安装包哈希。网络或签名异常时请稍后重新检查。发布说明暂时无法获取时，仍会显示已验证的新版本和对应链接。

**发布约定** · 同步上游后，在本仓库发布正式 Release 并设为 Latest。标签、包内 `source.json` 的 `build`、`1pctl` 的 `ORIGINAL_VERSION` 使用相同的完整版本号。上游版本不变时递增构建号，例如从 `v2.6.1-xray.1` 到 `v2.6.1-xray.2`。上游升级时可从 `v2.6.2-xray.1` 重新计数。沿用 `1panel-<标签>-linux-amd64.tar.gz` 的命名、签名清单和固定脚本。仅合并分支或推送标签不会触发面板更新。

## 固定命令

脚本在每次执行时读取本仓库最新正式版的清单。版本号只出现在发布文件中，下列命令可以直接保存。任选与主机相符的一种操作。首次执行前请核对脚本和公钥。请在自己控制的服务器目录中操作，避免覆盖同名脚本。已是 root 时可去掉 `sudo`。

### 升级已有安装

**此命令会把已安装的个人版升级到脚本下载并验签的最新正式版。** 它会备份原程序和数据库、更新 Core、Agent 与 1pctl，验证服务可用，并在失败时恢复。首次从旧版迁入仍支持本仓库 v2.6.1-custom.1、v2.6.1-xray.1 和 v2.6.1-xray.2 的标准 systemd 安装。需要 Linux x86_64、Python 3.9+（含 SQLite、SSL）和 diffutils。请先做好独立备份，保留 SSH 会话并预留短暂的面板维护窗口。

```bash
curl -fsSL --proto '=https' --proto-redir '=https' \
  https://github.com/jklolixxs/1Panel/releases/latest/download/1panel-personal.sh \
  -o 1panel-personal.sh && sudo bash 1panel-personal.sh --upgrade
```

- 想先检查时，在末尾追加 `--check`。脚本会校验安装包，检查原版本、服务和 SSL 状态，保留现有程序。使用同一命令去掉 `--check` 即可迁移。
- 从旧自用版迁入时会先检查附加服务。若 `1panel-edge` 或 `1panel-personal` 还在运行或已启用自启，脚本会停止。请先确认业务已切换，再按旧版手册处理相应服务。脚本不会代你停掉这些服务。
- 通过检查后会短暂重启 Core 和 Agent，在原面板目录的 `xray-migrations` 下备份原程序、1pctl 和 Core 数据库。**记下终端显示的本次备份路径。** 如果切换期间服务检查失败，工具会尝试恢复原程序。从旧自用版迁入时，旧版附加功能入口会移除，旧业务文件和已有 Docker 容器保留。
- **继续用原登录地址和账号**。升级保留管理端口、安全入口和 SSL 选择。原来用 HTTPS 的服务器升级后仍使用 HTTPS。确需改回 HTTP 时，可在可信管理网络或隧道中执行 `sudo 1pctl reset https`，再把原地址的协议改为 HTTP。
- 再次执行时，如果 Core 和 Agent 均与最新包相同，会提示无需升级。以后可用同一命令安装后续个人版正式更新。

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

如需离线校验或回退，请使用[迁移时安装的那个 Release](https://github.com/jklolixxs/1Panel/releases)。在同一空目录准备 `1panel-personal.sh`、两个 tar.gz 压缩包、`xray-only.patch`、`SHA256SUMS`、`SHA256SUMS.sig` 及已核对的公钥 `release.pub`。发布公钥文件的 SHA-256 为 `0f34aae203f2e04feb49570f1f47c1d7cd9c13a3c27c2b920f8c7d90f85b8835`，沿用旧自用版公钥。下方以首个 Xray 版为例，校验其他版本时请替换两处文件名中的版本号。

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

使用本机管理员会话，在「网站」与「数据库」之间打开 **Xray**。本页使用你自己部署的 Docker Xray。面板不安装内核、不替换镜像、不改 Compose。下面介绍当前源码中的三个页签，已发布旧版的界面可能不同。

### 检测状态

![在宿主机目录中检查六个逐项挂载的配置文件](xray/directory.png)

1. 选择 Xray 容器，指定宿主机目录（如 `/opt/proxy/xray`）或对应的容器内目录（如 `/etc/xray`）。同一对目录下的逐项挂载可以一起检查。点击「检查整个目录」或「检查路径」，核对清单后点「确认关联」。旧版已关联单文件时，点击「切换到整个目录」或「更换关联」可重新选择。要继续管理单个文件，展开「查看挂载明细」选择该文件。
2. 版本来自所选容器的 Xray 命令。入站表按配置内容识别标签、协议、监听地址和用途，监听状态按容器进程拥有的本机套接字判断。启动后修改过文件时，先核实是否已加载。未检测表示没有足够依据，不能用作可达性证明。
3. 打开「配置文件管理」查看和编辑现有 JSON 或 JSONC。支持 UTF-8、行注释及块注释，单文件上限 2 MiB。容器内只读挂载仍可从有权限的宿主机侧编辑。保存检查语法并保留原文件的权限、属主和上一版备份。点击「恢复上一版」时也会备份当前内容。备份与关联记录在面板数据目录的 `xray` 子目录，切勿公开。
4. 单独点击「校验」时，通过标准输入调用已运行容器的内核检查所选文件。依赖基础配置的分片可能无法单独校验。旧组合文件和独立 VLESS Encryption 不执行该项检查。独立 Encryption 仅作离线管理，不进行探测、测速或健康检查。
5. 「重启容器」需要另行确认，会中断现有连接并按原有启动命令加载文件。单文件直挂载仍显示旧版本时，请从原 Compose 项目重建容器并重新核对关联。只想解除关联时，请先处理已有的 OpenResty 联动。
6. 更新镜像后若原容器 ID 已失效，在「检测状态」中重新选择容器并检查路径。原容器已移除、仍使用 host 网络、两端挂载路径与联动入站一致时，可确认关联并保留原网站。重新关联后请重新核对本机 443。

![检测状态显示已关联的六个文件和新增的待挂载文件](xray/status-nodes.png)

「检测状态」和「配置文件管理」显示所选目录第一层的普通 `.json`、`.jsonc` 文件。面板保存节点后立即显示文件名并标记「新增」。查看列表时每 10 秒同步一次，切回页面也会检查。编辑期间暂停同步。点「立即刷新」可手动检测。

| Docker 和 Xray 的加载方式 | 新增文件如何生效 |
| --- | --- |
| 挂载整个目录，并使用 `run -confdir /etc/xray` | 保存到目录后检查文件和入站，确认重启 Xray 后核对监听。 |
| 逐个挂载文件 | 新文件先显示「待挂载」。在原 Docker 或 Compose 配置中增加挂载，核对启动参数，重建容器并重新关联。单纯重启只会沿用原挂载。 |
| 用 `-c` 或 `-config` 点名加载文件 | 已挂载但未列入命令的文件显示「待加入启动参数」。补充文件路径后按原部署方式更新容器。 |

待配置的文件只显示文件名、大小和修改时间。入站检测、校验、编辑和 OpenResty 联动使用已确认的配置文件。仅下载到浏览器的文件需要先放到服务器目录中。

### 配置生成

![单节点生成和遮挡凭据的预览](xray/node-generator.png)

无需先关联容器。一次选择一个节点，填写传输、安全方式和客户端或对端，生成后可预览、下载。生成的凭据默认隐藏，切换页签保留草稿。修改参数会清除预览，重新生成会创建新的随机凭据。完整文件含私密信息，请使用 HTTPS 并妥善保管。页面刷新前请先下载需要保留的草稿。

| 生成目标 | 节点 | 用法 |
| --- | --- | --- |
| Docker Xray | VLESS、VMess、Trojan、Shadowsocks、Hysteria 2、WireGuard、MASQUE | 一个 JSON 文件，一条入站。可按协议配置多位客户端或对端 |
| 本机入口 | HTTP、Mixed、Tunnel、TUN | TUN 需容器具备设备和网络管理权限。为避免公开本机服务，请核实监听地址 |
| 独立服务 | MTProto、AmneziaWG、TUIC | 分别下载 mtg TOML、awg-quick CONF 和 sing-box JSON，不写入 Xray 目录。mtg 使用单个密钥 |

VLESS 的 REALITY Vision、XHTTP、Encryption 和 LAN 是四个独立预设。要得到四个文件，分别生成四次。每个 Xray 文件顶层只有 `inbounds`，数组长度为 1。不会附带日志、出站、路由、DNS、分享链接或客户端文件。多客户端共用当前入站。

确认通过 `-confdir` 加载的目录后，可「另存到配置目录」。对于逐个挂载或逐个指定启动文件的目录，选择「保存到宿主机目录」并按上表完成配置。保存时会拒绝覆盖同名文件。普通分片将与原有基础配置在内存中合并做内核校验，已有入站不参与内核测试。缺少 `outbounds`、路径无法核实或发生冲突时，可以先下载。文件编号只作排序，联动按文件、标签和内容版本识别。对整目录加载的 REALITY 草稿，保存后先回联动页确认应用，再重启。若确认启动失败，只撤回本次新增且未被修改的入口，备份留在面板数据目录。

### OpenResty 联动

![按网站分组并单独勾选别名](xray/sites.png)

1. 本机 Xray 和 OpenResty 需要 host 网络。选择对外监听 TCP 443 的 REALITY RAW 入口，回落目标使用 `127.0.0.1` 的独立高端口。至少一个选中域名要匹配入口的 `serverNames`。普通网站域名可以与 REALITY 服务名不同。联动不会改写入站或自动创建节点。
2. 网站清单按网站 ID 分组，展开可以单选别名。网站与证书仍在原板块管理。优先选择网站绑定的有效证书，也可以从覆盖域名的证书中改选。支持独立的本机 HTTP 来源或开启证书验证的 HTTPS 来源。强制跳转到同一公网入口的 HTTP 来源需要先调整。
3. 仅选择网站即可联动。可按域名额外选择已创建的 XHTTP、WebSocket、gRPC 或 HTTPUpgrade 明文回环入站。同一网站内避免相互覆盖和抢占业务路径。若原站引用外部配置或正则路径，请手动核对。不同域名可以复用同一路径。
4. 点击「预览联动」只读检查。原有 443 仍在服务时，可以从生成页带入 REALITY 草稿，再单独确认「准备并验证本机回落」。这会重载 OpenResty 并检查各域名的本机回落，不会保存入口草稿。先记录原监听、证书和恢复步骤，核对所有共用 443 的网站，包括没有勾选的站点。预检也会检查 Docker 发布到宿主机的端口。HTTP/3 的 UDP 443 需要另外安排。
5. 在网站板块安排好替代入口后释放原 TCP 443，回到生成页保存同一份草稿。重新预览并确认应用，按需单独重启 Xray。专用文件为 `1panel-xray-link.conf` 及受管证书副本。检查失败时回退本次受管配置，手工调整的原站监听需按之前记录恢复。若操作中断，可从联动页核对并恢复最近提交的版本。
6. 「核对本机 443」检查域名证书、TLS、HTTP/2 及根路径 HEAD 响应，不跟随重定向。新联动还会核对当前配置的版本标记，避免 OpenResty 重载期间把旧响应当作新配置生效。公网 DNS、外部防火墙和实际客户端可达性需分别确认。本机检查不使用代理客户端凭据。
7. 同一证书 ID 续签后，Core 后台每分钟按指纹核对覆盖范围，更新专用副本。新建网站、增加别名或更换证书 ID 不会自动加入。停站、删除或域名解绑会暂停相应映射，重新启用须再次确认。移除最后一个回落域名前请先选替代服务名。批量停站和批量删除也会检查本批操作完成后是否还有可用回落域名。
8. 解除某个域名时从选择中移除并重新预览。整组解除前先移交 Xray 占用的 TCP 443，再交还预留，确认原站独立入口已恢复后清理。保留网站、证书库及 Xray 文件。

旧联动按原域名记录、名称和来源端口反查，升级不会重启服务或拆分旧文件。旧入口没有使用 443 或映射有歧义时，需要先核对再应用。

[源码验证记录](XRAY-NODES.md) · [3x-ui 对照工具](../custom/xray-sync/README.md)
