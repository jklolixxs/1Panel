# 自用分支使用手册

适用于 [jklolixxs/1Panel](https://github.com/jklolixxs/1Panel) 首个自用版本 `v2.6.1-custom.1`。仅供个人学习、研究和自用，与 1Panel 官方和 FIT2CLOUD 无隶属、合作或背书关系。以下示例的域名、IP 和端口均为演示值。

## 安装前

- 首版验证系统为 Debian 12 amd64，使用 systemd。请准备 root 权限、Bash、curl、OpenSSL、tar、gzip、coreutils、iproute2、util-linux、Python 3 和 CA 证书。联动安装工具还需要 dpkg-deb 和 xz。请为程序、数据库、网站和回退快照预留磁盘空间。
- 建议从全新系统开始。已有社区版、自用版或其他分支时，请先做可验证的独立备份。本版没有将原版实例直接迁移为自用版的命令。已有面板数据、命令或服务时，安装器将中止。
- 面板管理端口、站点 443、节点通信和应用后端使用各自独立的端口。仅向可信管理网络放行面板端口。安装 Docker 与镜像加速由安装器单独询问，非交互安装默认不代装 Docker。
- 正式包在[本仓库的 Releases](https://github.com/jklolixxs/1Panel/releases)。使用标签下的 `custom/installer/quick_start.sh`，脚本内嵌本分支签名公钥。首次取得脚本与公钥时请通过可信途径核对，之后保留已核对的脚本。

### 在线安装

```bash
curl --proto '=https' --proto-redir '=https' -fL \
  https://raw.githubusercontent.com/jklolixxs/1Panel/v2.6.1-custom.1/custom/installer/quick_start.sh \
  -o 1panel-personal.sh
sudo bash 1panel-personal.sh --lang zh
```

安装器默认从本机接口读取地址，另尝试访问 `https://api64.ipify.org` 获取公网 IP。网络出口地址可能与入站管理地址不同。NAT 或多网卡环境请显式指定真实管理 IP，内网可使用 `local`。只运行下列命令中适合本机的一条，替换示例地址。

```bash
sudo env PANEL_PUBLIC_IP=203.0.113.7 bash 1panel-personal.sh --lang zh
sudo env PANEL_PUBLIC_IP=local bash 1panel-personal.sh --lang zh
```

`--port`、`--install-dir` 可分别指定端口和基础目录，默认基础目录为 `/opt`。`-y` 采用非交互模式，未指定的登录信息由安装器生成。请在私密的服务器终端运行，勿把终端输出上传到公开日志。

### 下载后验证

把同一版本的两个 `.tar.gz` 文件、`SHA256SUMS` 和 `SHA256SUMS.sig` 放在同一空目录，另行准备已核对的 [release.pub](https://github.com/jklolixxs/1Panel/blob/main/custom/release.pub)。先验证清单签名，再验证每个文件。

```bash
openssl dgst -sha256 -verify release.pub -signature SHA256SUMS.sig SHA256SUMS
sha256sum -c SHA256SUMS
```

只在两项均成功后解压二进制包。使用离线下载的包时，先预装所需依赖并禁用自动公网地址发现。面板应用商店、Docker 和可选依赖的联网需求独立于面板安装。

```bash
tar --no-same-owner -xzf 1panel-v2.6.1-custom.1-linux-amd64.tar.gz
cd 1panel-v2.6.1-custom.1-linux-amd64
sha256sum -c --quiet FILES.sha256
sudo env PANEL_PUBLIC_IP=local bash install.sh --lang zh
```

## 首次登录与证书

使用终端输出的完整 `https://地址:端口/安全入口`，IPv6 地址外需要方括号。浏览器默认不信任自签证书。请先核对指纹与实际管理 IP，确认无误后按本机设备的信任策略操作，也可以导入受信任的面板证书。自签仅用于管理入口，网站证书和节点证书分别管理。

默认安装路径下可这样检查。

```bash
sudo 1pctl user-info
sudo openssl x509 -in /opt/1panel/secret/server.crt -noout -fingerprint -sha256 -dates -ext subjectAltName
sudo 1pctl status
```

面板运行时不会回退到明文 HTTP。管理证书无法加载时，Core 会停止启动。先检查系统时间与证书路径，需要恢复时在本机执行下列命令，替换示例地址。该操作会替换当前管理证书及私钥，已导入的证书也会被替换，请预先备份。重签后按新指纹验证。

```bash
sudo 1pctl reset https 203.0.113.7 2001:db8::7
```

面板启动时只对指纹仍匹配自用标记、剩余有效期不足 30 天的自签证书重新签发。长期不停机的服务器请注意移动面板的证书到期提醒。导入的业务证书与管理证书按各自的签发渠道续期。

## 网站与 Xray 联动

联动由 [MyPanel 的专用实例管理](https://github.com/jklolixxs/mypanel/tree/v2.1.1) 移植，管理页在「网站 → Xray 联动」。管理服务使用独立的 systemd 动态用户和本机 Unix 套接字。原有的网站、其他服务和外部配置不会被接管。

1. 在「网站 → 证书」准备覆盖业务域名的有效证书。域名与面板管理域名分开。
2. 在 Debian 12 amd64 终端执行 `sudo 1pctl edge install-deps`。安装器按[固定的下载地址和哈希值](https://github.com/jklolixxs/1Panel/blob/main/custom/edge/tools/deps.py)核对 Node.js、OpenResty、Xray 和运行库。若对应程序路径已经存在，会退出并保留现状。离线准备好同名文件后可传入绝对目录。
3. 执行 `sudo 1pctl edge enable`，刷新页面并创建配置。可以选内置页，也可关联相同域名、处于运行状态的 HTTP 静态站或反向代理站。业务证书更新后，重新选择证书并保存以部署新版本。
4. 首次保存只写入配置。默认仅在本机监听，请先保存新凭据，核对页面的校验结果，再单独确认启动。切换到公网监听需要额外确认。已有网站或外部进程占用同一端口时请选空闲端口。
5. 新配置验证失败时保留或恢复上一版。需要主动回退时在界面选择「回滚到上一版」。服务健康、日志分类和启停结果都在同一页显示。日志省略原始进程输出与敏感字段。

```bash
sudo 1pctl edge status
sudo 1pctl edge disable
```

停用会撤销授权并停止专用实例，配置和历史版本保留在 `/var/lib/1panel-edge`。该目录包含敏感内容，备份时请保护访问权限。此实例不支持自动迁移并共用现有网站的公网 443。

## 移动面板和报表

![手机宽度下的自用增强看板](personal/mobile.png)

「自用增强 → 移动面板」提供资源概况、异常提醒和操作入口。页面可见时每分钟刷新一次。网络、会话和安全入口规则与桌面端相同。在受信任的 HTTPS 环境，可用浏览器的添加到主屏幕功能。没有独立原生客户端、离线凭据缓存或推送服务。

「运维报表」可选近 24 小时或 7 天，按已有监控记录汇总 CPU、内存、登录、管理、任务、备份、证书等，并可下载 CSV。未开启主机监控时没有历史均值和峰值。「界面设置」可更换名称、标志、主题色和登录提示，支持打开原有菜单排序及显隐设置。登录提示在认证前显示，请勿写入私密信息。

「网站监控」读取面板登记站点的当前 `log/access.log`，支持常见 combined 格式及带 `time_iso8601`、`status`、`body_bytes_sent` 的 JSON。每站最多读取末尾 8 MiB，合计最多 48 MiB，不包含已轮转日志。耗时字段使用 `request_time` 或 `rt`，单位为秒。只把有效耗时不低于一秒的记录计为慢请求，缺失字段不作零处理。本机探测对运行中的 HTTP 静态站或反向代理虚拟主机发送 HEAD 请求，不跟随重定向，不代表外网可达性。

## 静态网站文件检查

在「网站防篡改」中选择已登记的静态网站，点击「立即检查」。确认文件来自可信发布后建立基线。系统每 15 分钟复查并在移动面板汇总变化。正常部署后先核对差异，再决定是否更新基线。

- 保护范围为站点默认 `index` 目录。每站最多 3,000 个文件、总计 64 MiB、单文件 8 MiB。跳过 `uploads`、`cache`、`logs`、`node_modules`、`.git`、`.well-known`、链接、特殊文件、`.env*`、`*.key` 和 `*.pem`。
- 检测文件内容、权限和属主的变化。恢复时重新核对当前版本及基线副本校验值。保留原目录的前提下可以恢复被修改或删除的单个文件。新增文件请人工核对，面板不会自动删除。
- 默认基线路径为 `/opt/1panel/personal/integrity`。基线与面板在同一主机，不能代替独立备份，也不能阻止本机进程写文件。

## 防护与无状态应用分流

先启用增强服务。首次启动时只创建本机控制接口与节点身份，配置为空，业务流量和对外监听保持原样。

```bash
sudo 1pctl personal enable
sudo 1pctl personal status
```

编辑 `/etc/1panel/personal.json`。以下示例假设两个独立的 HTTP 应用实例已能通过本机端口访问，且健康路径返回 2xx。只有一个应用时可只填一个后端端口用于防护。

```json
{
  "listen": "",
  "peers": [],
  "gateways": [
    {
      "domain": "app.example.com",
      "port": 18080,
      "backends": [18081, 18082],
      "health": "/health"
    }
  ]
}
```

运行 `sudo 1pctl personal reload`，再用 `curl -i -H 'Host: app.example.com' http://127.0.0.1:18080/` 检查。确认业务正常后，在 1Panel 对应站点中把 OpenResty 反向代理目标设为 `http://127.0.0.1:18080`，保留原 Host。HTTPS 仍在网站入口终止。请勿把面板、节点、联动或代理自身的端口作为业务后端。

- 规则引擎为 Coraza 和 OWASP CRS，默认仅观察。观察正常访问后，可切换至拦截。误拦时可切回观察。代理请求体上限为 8 MiB，适用于普通 HTTP 服务。大文件上传、长连接和特殊协议请先独立验证。页面只显示最近 30 条规则命中摘要，进程重启后计数重置。
- 健康检查每 5 秒运行一次，超时为 2 秒。后端返回非 2xx 或连接失败时退出轮询，恢复后重新接流。维护操作保留最后一个健康实例。所有实例不可用时返回 503。连接失败不会自动重放原请求。
- 仅提供同机无状态实例分流。整机容灾、数据库复制、共享存储和跨主机选主需要单独配置。变更服务配置会重启增强进程。要撤销接入，请先让网站恢复原代理目标。

## 节点配对与资源同步

两端分别执行 `sudo 1pctl personal enable` 和 `sudo 1pctl personal id`，由可信途径交换 `certificate` 字段并核对 SHA-256 指纹。私钥保留在各自节点。身份有效期三年，过期或更换身份需要重新配对。

A 端填写以下示例，保留已有的 `gateways`。B 端对调两端地址，填写 A 的公有证书，名称可用 `node-a`。使用专用网络中的实际 IP，端口只向对端放行。两端均执行 `sudo 1pctl personal reload`。

```json
{
  "listen": "10.0.0.1:19443",
  "peers": [
    {
      "name": "node-b",
      "group": "home",
      "address": "10.0.0.2:19443",
      "certificate": "替换为 B 的 certificate 字段",
      "share": false
    }
  ],
  "gateways": []
}
```

配对节点通过双向 TLS 读取主机健康摘要，无远程终端。`share` 控制是否允许该对端读取**本机**已发布的文件。要从 B 拉到 A，请在 B 的配置中允许 A 读取。所有获准的对端看到同一份发布快照。

1. 在源节点把准许分发的静态文件放入 `/var/lib/1panel-export`，执行 `sudo 1pctl personal publish`。更新源文件后需重新发布。只允许常见静态文件，数量上限 256，合计 8 MiB，单文件 2 MiB。请自行排除任何包含凭据或私人内容的文件。
2. 在接收端选择「资源同步 → 预览差异」，核对新增、替换和移除的文件，确认后应用同步。清单变化或文件校验失败将取消切换。
3. 当前版本位于 `/var/lib/1panel-personal/incoming/节点指纹/current`。上一个版本保留在同一目录的 `previous`。通过「预览回退」核对后恢复，不依赖对端在线。文件只存入隔离目录，部署到业务站点前请独立审查。
4. 使用 `sudo 1pctl personal unpublish` 撤回本机发布，不删除对方已经保存的快照。移除对应节点配置并重新加载可撤销配对。停用全部增强服务用 `sudo 1pctl personal disable`，请先将网站切回原目标。

![测试节点两个版本的资源差异](personal/sync.png)

## 升级与回退

只适用于已安装本分支的服务器。建议先验证站外备份并预留维护窗口，在网站低峰期进行。**升级会短暂停止面板和已经启用的专用服务。** 不要直接运行原版更新包。

把 `PANEL_CUSTOM_VERSION` 设为已核对的自用发行版本。下面用首版演示语法，已经安装同版本时无需重复执行。

```bash
sudo env PANEL_CUSTOM_VERSION=v2.6.1-custom.1 bash 1panel-personal.sh --upgrade
```

签名和清单验证完成后，脚本检查当前服务，再保存旧程序、数据库、管理证书、联动及增强服务状态。默认快照目录为 `/opt/1panel/custom-backups`。替换后检查本机服务和 HTTPS 证书指纹，执行期间失败时尝试自动恢复。验证业务网站和应用是否正常仍需单独进行。

需要手动回退时，在服务器终端执行 `sudo 1pctl restore`。会恢复上一份快照的数据库与相关配置，升级后产生的面板更改可能丢失。只在有可用备份时使用。若当前服务无法启动，先检查 `journalctl -u 1panel-core -u 1panel-agent` 和证书，再处理本地快照。保留快照直到确认可以独立恢复，避免公开包含密钥和数据库的备份。

## 上游更新

[同步工作流](https://github.com/jklolixxs/1Panel/actions/workflows/personal-upstream.yml) 配置在默认分支，每小时第 17 分钟检查官方正式发布及安装器 v2。使用 `workflow_dispatch` 可手动复查并构建当前版本。GitHub 可能延迟调度或因仓库长期无活动暂停任务，维护者可在 Actions 页面查看实际记录并恢复运行。

- 仅从官方项目读取版本、标签和差异。用三方补丁分别处理面板与安装器。已有同一目标提交的候选分支时保留审核中的修改。
- 新版进入本 Fork 的 `sync/…` 分支。仓库权限允许时创建发往本 Fork 的草稿 PR，否则在工作流日志保留对比链接。出现冲突时任务报错，主分支不变。
- 自有路径排除在面板补丁之外，共享路由、菜单、安装器仍需复核。验证任务在只读权限下构建，无法使用发行签名私钥。合并、发布和服务器升级由维护者分别决定。

## 从源码构建

首版使用 Go 1.27.5、Node.js 24.24.0、npm、Python 3.10 或更新版本，以及 Git、Bash、OpenSSL。在 Linux amd64 的干净 Git 检出目录执行以下命令。竞态测试还需要 C 编译器。使用源码归档时可以构建程序，生成带提交溯源的发行包则需对应 Git 历史。

```bash
git clone https://github.com/jklolixxs/1Panel.git
cd 1Panel
git switch --detach v2.6.1-custom.1
bash custom/verify.sh
python3 custom/package.py --bin build --out dist
```

`verify.sh` 会检查关键路径、模拟更新冲突、执行 Go 测试和前端类型检查，然后构建三个 Linux 程序。打包时会核对编译信息中的源码版本。发布清单由维护者在本机签名，仓库只含公钥，自行编译的程序不具有该签名。

可选 KVM 辅助程序是上游单独提供的预编译程序，自用版 Agent 以 `personal_external_kvm` 编译，不将它打入发行包。确有需要时执行 `sudo 1pctl kvm install-helper`，从上游下载 Linux amd64 版本并核对固定校验值。上游文件变化时校验会中止，已有程序不会被覆盖。

沿用 [GPLv3](../LICENSE)，保留上游版权和许可。MyPanel 改动见[联动来源说明](../custom/edge/NOTICE.md)。新增防护服务使用 [Coraza](https://github.com/corazawaf/coraza) 与 [OWASP CRS 的 Go 封装](https://github.com/corazawaf/coraza-coreruleset)。二进制包中的 `THIRD-PARTY-NOTICES.txt` 汇总可获取的依赖许可及版本。可选的 Node.js、OpenResty、Xray 和 KVM 程序由用户按需从各自渠道取得，按各自许可使用。
