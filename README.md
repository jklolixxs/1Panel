# 1Panel 社区版 · 个人自用增强分支

[下载自用版](https://github.com/jklolixxs/1Panel/releases) · [安装与使用手册](docs/PERSONAL.md) · [更新检查与构建记录](https://github.com/jklolixxs/1Panel/actions/workflows/personal-upstream.yml) · [原项目](https://github.com/1Panel-dev/1Panel)

本项目由 [jklolixxs](https://github.com/jklolixxs) 在 1Panel 社区版基础上独立修改，仅用于个人学习、研究和自用。**与 1Panel 官方及 FIT2CLOUD 无隶属、合作或授权背书关系。** 原项目名称、商标及版权归各自权利人所有。原版的下载、文档和支持请前往官方渠道。

本分支保留社区版的授权检查。新增的「自用增强」独立实现个人需要的功能，沿用面板登录和操作审计。仓库以 [上游稳定版 v2.6.1](https://github.com/1Panel-dev/1Panel/releases/tag/v2.6.1) 为首版基线。

## 主要改动

- **首次启动就使用 HTTPS**。每台主机独立生成 IP 自签证书，支持 IPv4、IPv6 和指定公网 IP。明文 HTTP 无法打开管理页。可在面板中换证，也可在服务器终端重签。
- **网站 → Xray 联动**。从 [MyPanel v2.1.1](https://github.com/jklolixxs/mypanel/tree/v2.1.1) 移植专用实例管理。支持业务证书、站点关联、REALITY 与 XHTTP、配置校验、启停、日志和上一版回滚。默认关闭，首次保存不会启动服务。
- **自用增强**。九个独立页面覆盖移动查看、网站与主机运维、节点概况和界面设置。下表列出实际可用范围。

![网站监控页面，使用隔离测试站生成的访问数据](docs/personal/monitor.png)

| 入口 | 已实现 | 使用范围 |
| --- | --- | --- |
| 移动面板 | 主机指标、异常提示、管理快捷入口、主屏幕图标 | 响应式网页，需联网和有效登录 |
| WAF | Coraza 与 OWASP CRS，观察、拦截、切回观察、规则命中记录 | 仅处理已接入本机 HTTP 代理的流量 |
| 多机管理 | 双向 TLS 配对、分组、负载、内存、磁盘和健康状态 | 只读总览，无远程命令执行 |
| 运维报表 | 近 24 小时或 7 天的资源、访问、登录、任务和备份汇总，导出 CSV | 使用已有记录，未采集的指标显示为缺失 |
| 网站监控 | 请求量、流量、状态码、慢请求、证书到期、本机 HTTP 探测 | 读取当前访问日志，探测只针对已登记的本机 HTTP 站点 |
| 资源同步 | 已授权静态文件的差异预览、校验、拉取与版本回退 | 独立目录，需手动发布，不覆盖生产网站 |
| 网站防篡改 | 静态站点基线、定时比对、变化提示、单文件恢复 | 能发现变更，不阻止写入 |
| 应用高可用 | 多实例轮询、健康摘除、恢复、手动维护 | 本机无状态 HTTP 应用，无法接管整机或数据库故障 |
| 界面设置 | 自定义名称、图标、主题色、登录提示和菜单显隐排序 | 登录提示对访客可见，请勿填写敏感信息 |

## 新装

首个发行包面向 **Linux x86_64**，在 Debian 12、systemd 环境验收。建议使用全新服务器。已安装官方版、其他分支或已有面板数据时请勿覆盖安装。请先核对[安装脚本](custom/installer/quick_start.sh)及[签名公钥](custom/release.pub)，再以管理员身份运行。

```bash
curl -fL --proto '=https' --proto-redir '=https' \
  https://raw.githubusercontent.com/jklolixxs/1Panel/v2.6.1-custom.1/custom/installer/quick_start.sh \
  -o 1panel-personal.sh
sudo bash 1panel-personal.sh --lang zh
```

安装程序仅从本 Fork 下载发行包，验证签名和校验值后执行。默认尝试识别公网 IP。NAT、多网卡环境可改用 `sudo env PANEL_PUBLIC_IP=实际管理IP bash 1panel-personal.sh --lang zh`。只用内网时将该值设为 `local`，跳过公网 IP 查询。

安装结束后，请保管终端显示的 **HTTPS 地址、随机安全入口、初始账号和密码**。浏览器默认不信任自签证书，首次登录前请通过可信终端核对 SHA-256 指纹。面板证书与网站证书分别管理。

## 按需启用

联动使用独立的 systemd 服务。自动依赖安装功能目前仅适用于 Debian 12 amd64，发现已有同路径程序时会停止。

```bash
sudo 1pctl edge install-deps
sudo 1pctl edge enable
```

打开「网站 → Xray 联动」。请选择独立的业务域名和网站证书。已有网站使用 443 时请为联动选择空闲端口。不会自动接管现有站点或外部实例。

![网站菜单中的 Xray 联动，首次配置前](docs/personal/xray.png)

本机的网站监控、报表、文件检查、移动页面和界面设置可直接使用。WAF、双实例分流、节点配对和资源同步需要 `sudo 1pctl personal enable`，初始配置不会新增对外监听。详见[节点与代理配置](docs/PERSONAL.md)。

## 更新与回退

[GitHub Actions](.github/workflows/personal-upstream.yml) 计划每小时第 17 分钟检查官方正式版本和安装器，并支持手动运行。发现新版本时，脚本把变更拉到本仓库的 `sync/…` 候选分支，排除自有模块和工作流，分别运行构建和回归检查。冲突留待本仓库处理。**不会自动覆盖 main、推送到原仓库、向原仓库提交 PR 或升级你的服务器。** GitHub 的调度可能延迟。

服务器使用本仓库签名包升级。请阅读[升级、备份与回退](docs/PERSONAL.md#升级与回退)，不要使用上游安装命令覆盖本分支。管理页保留更新提示，后端禁用会覆盖定制程序的原版更新包。

## 源码与许可

沿用 [GPLv3](LICENSE)。自 2026 年 12 月 20 日起的个人修改见[提交历史](https://github.com/jklolixxs/1Panel/commits/main)。保留了[原项目说明](docs/UPSTREAM.en.md)、[安装器许可](custom/installer/LICENSE)、[联动来源说明](custom/edge/NOTICE.md)和[上游版本记录](custom/upstream.json)。每次发布附上对应源码、构建脚本、校验清单和签名。依赖许可与复现方法见[手册](docs/PERSONAL.md#从源码构建)。

请只在本 Fork 内处理个人改动。反馈时请隐去真实地址、凭据、安全入口和完整配置。
