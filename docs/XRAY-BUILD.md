# 构建与验收记录

> 下文保留首次发布的 `v2.6.1-xray.1` 验收结果。当前源码已经改为三个页签，单节点生成、多网站联动及上游对照的验证见[新版记录](XRAY-NODES.md)。

本次面板以 [官方 v2.6.1](https://github.com/1Panel-dev/1Panel/tree/6a889e606473884bf3e8f9730584147d9a67efb6) 为基线。源码使用上游 GPLv3 许可证。包名中的 xray.1 用于区分个人构建，面板版本仍为 v2.6.1。[下载对应的安装包、源码包、补丁与签名](https://github.com/jklolixxs/1Panel/releases/tag/v2.6.1-xray.1)。

## 范围核对

- 源码树为 `6a7a1560bec7fbccf0c336837d8f03d82d2824e7`。[面板源码提交](https://github.com/jklolixxs/1Panel/commit/29ff1f032f7a8cc4ddf027aa5a050a3ac15a750a) 与附件中的源码包一致。从指定基线应用 [xray-only.patch](https://github.com/jklolixxs/1Panel/releases/download/v2.6.1-xray.1/xray-only.patch) 后，得到相同的 Git 树。共 2,191 个文件，36 个变更文件，3,561 行新增，无删除。此比较基准为上游 v2.6.1。以上仅统计面板源码。发布标签另含安装脚本、迁移工具、签名公钥和文档。和上一版 v2.6.1-custom.1 比较时，撤销旧版功能也会出现在差异中。
- 新文件集中在 `core/custom/xray`、Xray 的路由与测试、`frontend/src/views/xray` 和路由定义。其余接入点限于菜单及迁移、路径白名单、操作日志和菜单名。分区内文案使用简体中文，菜单名各语言统一为 Xray。
- 核对 Agent、登录、网站、设置、首页、管理 SSL、控制台命令及升级逻辑，均与该官方版本一致。官方安装器取自仓库保留的上游副本，`1pctl` 版本占位符填为 v2.6.1。自用版旧附加服务未打入新包。[迁移程序](../custom/installer/migrate.py) 随安装包提供，仅在明确要求升级时执行。
- 参考 [3x-ui 的配置生成逻辑](https://github.com/MHSanaei/3x-ui/blob/10ab4330ce04937bb71787e836ac933d4c3bc2a4/internal/web/service/xray.go) 独立实现表单、服务端生成和分客户端导出。没有嵌入第三方面板或接管用户的 Xray 进程。

## 版本与验证方式

测试在无外部网络的 Debian 12 虚拟机内完成，使用 Docker Engine 29.10.2、Xray 26.11.9、Firefox、临时域名 site.test 和测试证书。测试站点由同一个 OpenResty 容器提供。OpenResty 主配置及挂载结构参照 [1Panel 应用商店](https://github.com/1Panel-dev/appstore/tree/4e3a5c81dfcb5a52c6abbfbe62ac326c62dc60a9/apps/openresty)，未开启额外的 WAF 规则。

| 1Panel OpenResty 镜像 | XHTTP 上游 | 网页 HTTPS | Vision | XHTTP |
| --- | --- | --- | --- | --- |
| 1.31.9.1-2-1-noble | HTTP/2 | 通过 | 通过 | 通过 |
| 1.27.1.2-5-1-focal | HTTP/1.1 | 通过 | 通过 | 通过 |
| 1.21.4.3-3-3-focal | HTTP/1.1 | 通过 | 通过 | 通过 |

客户端使用生成器产出的配对身份。隔离测试把连接地址替换为本机，为 XHTTP 加入临时证书信任，并为两份客户端分配不同 SOCKS 端口。测试服务端仅允许访问虚拟机内指定的测试站点。通过两种客户端各自读取站点正文。部署环境中的公网 DNS、防火墙、现有 Nginx 占用和实际证书未做在线验证。没有接触实际节点的网络服务。

| 项目 | 核对内容 |
| --- | --- |
| 安装 | 校验包内文件清单，使用安装器全新安装，确认默认 HTTP 登录、主节点会话、独立菜单和刷新直达。 |
| 关联与编辑 | 选择多个容器中的服务端，使用含空格的宿主机路径，验证只读目录挂载、单文件识别、持久化。非法 JSON 被拒绝并保留在编辑器。保存带注释的内容，恢复上一版，核对文件校验和、权限及属主。 |
| 配置生成 | 生成双客户端完整配置，切换凭据遮挡，逐字核对服务端与两类客户端下载，切换第二个客户端，阻止同名覆盖。用 Xray 的单文件语法检查实际读取生成文件。 |
| 联动 | 新文件带入两个入站。端口被占时禁止确认。重新选择两个分片，绑定同域名 HTTP 站和业务证书。核对普通网页、相似路径、两种客户端、切换内置页面、解除联动、解除容器关联。原站点和原配置文件保持一致，容器仍运行。 |
| 保护 | Go 测试覆盖会话、权限、跨节点、CSRF、路径范围、文件版本、菜单迁移、证书变化与配置失败恢复。专用配置和证书副本在解除联动后清除，抽检的服务端私钥未出现在关联记录和 Core 数据库中。 |
| 旧版切换 | 在虚拟机安装 v2.6.1-custom.1 原发行包。检查、迁移、回退、再次迁移均完成，原程序回退校验一致。保留证书后运行官方 `1pctl reset https`，重启后仍可用原账号经 HTTP 登录并生成配置。密集切换曾触发官方 systemd 启动频率限制，复测时仅在测试机重置计数。 |

[使用手册](PERSONAL.md)中的截屏均来自隔离环境。

## 安装及发布验证

[固定入口](../custom/installer/quick_start.sh)从最新正式版读取清单，选择一个格式受限的 Linux amd64 文件名。签名和二进制包按同一标签下载，先用内嵌公钥验签，再核对压缩包及包内文件。测试使用隔离 Debian 12 虚拟机和本地 HTTPS 镜像，客户端保持相同的脚本文件和参数。

- 新装测试确认已有目录、无有效包名的清单、签名错误和安装包校验失败均会停止。使用已有 Docker 完成安装后，daemon.json 校验值一致，Docker 服务仍在运行。
- 旧自用版启用了附加服务自启时，升级在替换程序前停止。关闭该测试服务后，检查、升级、重复执行和回退均按预期完成。重复执行未再产生迁移快照。
- 该版本的发布公钥与 v2.6.1-custom.1 一致。已核对脚本内公钥和仓库中的 [release.pub](../custom/release.pub)。校验和离线回退步骤见[手册](PERSONAL.md#下载验签与回退)。

## 独立构建

从源码包解压到空目录，按锁文件安装前端依赖，生产构建后编译 Core 和 Agent。独立构建结果与交付包内两份程序的 SHA-256 均逐字一致。构建环境使用 Go 1.27.5、Node.js 24.24.0、npm 11.21.3，目标平台 linux/amd64，CGO 关闭。官方 KVM 辅助文件按 `agent/utils/vm/helper/prepare.sh` 的来源单独准备。

| 程序 | SHA-256 |
| --- | --- |
| 1panel-core | `96d410046eaa127c03a4acf830d36f1eaf42c8c9a245b4462b7a8c89abbaf822` |
| 1panel-agent | `75868d99db6f3590a7312261310d06a6f93bc228738394cd9b959797d00100b0` |
| 1panel-kvm-amd64 | `506a0724b65b50632198b2e2bf53d4063b8bbc0bfef15c1c2fca0536939b54b6` |

以下是在 Linux 的**临时源码副本**里复建的主要命令。Go 依赖、npm 缓存及 KVM 辅助文件需事先备好或可联网获取。若全局禁止安装脚本，必须运行上游 package.json 允许的两个 Vue Office 初始化脚本。

```bash
set -e
cd 1panel-v2.6.1-xray.1-source
(
  cd frontend
  npm ci --ignore-scripts --no-audit --no-fund
  (cd node_modules/@vue-office/docx && node lib/script/postinstall.js)
  (cd node_modules/@vue-office/excel && node lib/script/postinstall.js)
  node --max-old-space-size=8192 node_modules/vite/bin/vite.js build --mode production
)
bash agent/utils/vm/helper/prepare.sh
export GOOS=linux GOARCH=amd64 CGO_ENABLED=0
for mod in core agent; do
  (
    cd "$mod"
    sed -i 's/^  mode: dev$/  mode: stable/' cmd/server/conf/app.yaml
    go build -mod=readonly -buildvcs=false -trimpath -ldflags '-s -w' -o "../1panel-$mod" ./cmd/server/main.go
  )
done
(
  cd core
  go test ./custom/xray
  go test -run Standalone ./init/migration/migrations
  go test -run Xray ./router
)
```

## 已知边界

- 生产构建、Xray 文件 ESLint、Prettier 和相关 Go 包的 go vet 通过。全项目 vue-tsc 在上游四个页面已有 9 处类型错误，与基线逐项一致。涉及容器网络、进程详情、告警 Webhook 和网站反向代理。保留原代码。
- 隔离环境应用商店无可用数据时，官方首页应用列表出现空值遍历异常。独立 Xray 页面录制的测试流程没有 JavaScript 异常。未改首页。
- 同时管理一组本机容器和一份 OpenResty 联动。编辑支持 Docker 已挂载的普通 JSON/JSONC 文件，不会从容器内部未挂载的路径复制文件。保存只做语法校验。启动和重启会加载容器自身指定的配置。OpenResty 1.21 和 1.27 已验证自动模式和生成的配对客户端。依赖 HTTP/2 上游的其他传输模式需采用支持该功能的版本。
- 证书副本不会自动续期。原证书变化后需重新预览并应用。发布清单沿用旧版发布公钥验签。
