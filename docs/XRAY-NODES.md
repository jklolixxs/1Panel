# Xray 三页签源码验证记录

2026-12-22 · 本地工作区 · Linux amd64

[操作手册](PERSONAL.md#打开独立分区) · [协议清单](../core/custom/xray/protocols.json) · [3x-ui 节点生成对照](../custom/xray-sync/README.md)

本次验证使用临时域名、证书、客户端身份、配置目录和数据库。目录同步测试对应 `v2.6.1-xray.3`，其余记录涵盖三页签版本的原有验证。

## 验证结果

| 范围 | 验证方法及结果 |
| --- | --- |
| 目录同步 | 在隔离 Linux Docker 中逐项只读挂载 6 个 JSON 文件，按宿主机和容器目录检查，识别 2 个本地监听。新增文件显示「待挂载」，为第 7 个文件补上挂载并重建后确认第 3 个监听。切换为整目录挂载后，测试保存节点、外部创建 JSONC、改名、删除，清单数量依次为 7、8、9、9、8。 |
| 文件列表 | Chromium 测试覆盖目录预选、路径切换、旧单文件关联、生成后立即显示新文件名、10 秒同步、切回页面更新、管理抽屉同步、请求失败后恢复和 390 像素宽度。 |
| Docker 检测 | 识别 host 网络、容器内版本和 `run -confdir /etc/xray`。容器只读挂载，宿主机可写。核对按容器进程归属识别的监听、挂载路径和文件版本。对 Docker 发布端口另做模拟测试，覆盖无宿主机监听进程的端口转发 |
| 单节点生成 | 14 种协议，65 组协议、传输与安全选项。11 类 Xray 目标逐项断言仅包含一条 `inbounds`。另测 Shadowsocks 各方法与多用户限制、4 种 XHTTP 模式、TCP 与 UDP 选择以及客户端身份隔离 |
| 内核兼容 | 使用 26.10.21 和 26.11.9 的 Windows amd64 Xray，向 `run -test` 标准输入提交合成样例。排除独立服务和启用 VLESS Encryption 的组合。另在 Linux 26.11.9 容器实测分片与基础配置的内存合并、保存和重启 |
| 文件与旧版兼容 | JSON、JSONC、旧双入站、分片识别、只新增、备份恢复、权限和并发修改保护通过。核对单文件直挂载、嵌套挂载、无效目录与外部修改。单独验证仅撤回内容未被修改的新入口 |
| 管理接口 | 本机管理员、CSRF、远程节点限制和禁止缓存测试通过。在 SQLite 样例中区分网站 ID 与域名记录 ID，读取自定义端口和证书名称，清单不返回私钥。读取失败时暂停操作 |
| 浏览器 | Chromium 运行真实 Vue 组件，网站与容器数据由样例接口提供，生成走实际 Go 代码。14 种协议均能生成并遮挡凭据。下载内容与 Go 返回的完整文件逐字相同。桌面和 390 像素宽度检查通过 |
| 网站清单 | 7 个站显示 7 行和 9 个域名。支持勾选网站、展开单选别名、筛选及批选。新增第 8 站后保留原选择，新站未选中。模拟 Agent 断开后保留清单，暂停预览，刷新恢复 |
| 构建 | 前端 Vite 生产构建通过。将新资源嵌入隔离的 Core 源码副本后，使用 Go 1.27.3 编译 Linux amd64 Core 和 Agent 通过。未覆盖仓库内已有构建产物 |

## 多网站实测

在无外部网卡、无宿主机端口转发的临时 QEMU 虚拟机中运行 Alpine Linux 3.23、Docker 29.1.5、Xray 26.11.9、OpenResty 1.27.1.2 和 PHP-FPM 8.4.27。网站清单与证书使用临时数据，容器、文件、重载和 HTTPS 请求都在虚拟机内实际执行。

通过 Xray 的本机 TCP 443 发送普通 HTTPS 请求。仅 `site.test` 属于 REALITY 服务名。9 个域名的根路径 HEAD 都返回 200。另用 GET 读取不同页面标识，核实站点归属与相似路径没有串站。

| 域名 | 来源 | GET 返回标识 |
| --- | --- | --- |
| `site.test` | 静态文件 | `site` |
| `b.test`、`www.b.test`、`more.b.test` | 同一反代站，保留 Host | `proxy-b.test`、`proxy-www.b.test`、`proxy-more.b.test` |
| `site3.test` | PHP-FPM | `php-site3.test` |
| `site4.test` | 独立 HTTPS 端口，校验临时 CA 与来源域名 | `private-tls` |
| `site5.test` 至 `site7.test` | 三个独立站点 | `5`、`6`、`7` |

- **443 交接。** 原有 5 个站点共用 TCP 443，只选 3 个时列全 5 个受影响域名。预览未写文件。本机回落可单独准备，原端口未释放时拒绝保存入口。模拟管理员单独移交原监听后保存同一份草稿，再确认应用及重启。
- **分发和隔离。** 分别验证只挂网站、附加一个后端和多个后端。XHTTP 与 WebSocket 在不同域名使用相同路径，邻近路径仍到达原站。证书验证文件可读取。未知 SNI、SNI 与 Host 不一致的请求均未取得其他站点页面。
- **重建与续签。** 删除测试容器后，使用相同挂载和启动参数重建。手动重新关联后 9 个域名复验通过。同一证书 ID 更新后 9 个域名同时换证。新证书覆盖范围缩小时保留上一版证书。
- **失败恢复。** 预览后修改 OpenResty 配置，旧预览无法提交。复测曾遇到旧工作进程返回 200，导致新配置的 502 被漏判。增加配置版本核对后连续三次把一个来源切到返回 502 的临时端口，每次都触发整批回退，原 9 个域名恢复。网站和内置页的管理检查能核实版本，普通 GET 响应不带版本标记。使用回环 HTTPS 测试服务另测证书指纹、域名不符、缺失 HTTP/2、同地址重定向及 421 响应。另用 Go 测试覆盖配置检查失败与中断恢复，并确认外部改动不会被覆盖。
- **局部与整组解除。** 变更别名记录 ID 后暂停旧映射，停止所属网站后共暂停 3 个域名，其余 6 个域名复验通过。Agent 测试覆盖批量移除最后一组回落域名，以及备用站已停止或被同名重建的情况。Xray 仍持有 443 时拒绝直接解除。交还预留、恢复原站监听并清理专用配置后，GET 取得原站标识 `old-site.test`。

## 独立服务与上游对照

| 目标 | 本次结果 |
| --- | --- |
| MTProto | 生成单密钥 mtg TOML，mtg 2.3.0 在临时回环端口成功启动监听 |
| TUIC | sing-box 1.14.10 的 `check` 通过 |
| AmneziaWG | `awg-quick strip` 和 `awg setconf` 参数解析通过。虚拟机没有对应的内核接口，未建立实际隧道 |
| 3x-ui | 从 [10ab4330](https://github.com/MHSanaei/3x-ui/tree/10ab4330ce04937bb71787e836ac933d4c3bc2a4) 对照到 [5e211451](https://github.com/MHSanaei/3x-ui/tree/5e211451187b830cef7ed683e323ed55389a05ed)。受跟踪内容与样例无变化，未生成补丁。8 项工具测试通过，包括基线回放、相关与无关混合变更、提取失败、重试，以及临时仓库应用与反向撤回补丁 |

## 可重复的仓库检查

以下命令从仓库根目录执行。Go 测试以 Linux 环境为准。前端检查需要项目依赖。上游回放需要一份与基线提交相符的 3x-ui 源码，详见[对照工具说明](../custom/xray-sync/README.md)。

```sh
(cd core && go test ./custom/xray -count=1 && go test ./router -run Xray -count=1)
(cd agent && go test ./app/service -run Xray -count=1)
(cd frontend && node --experimental-strip-types --test tests/xray-sites.test.mjs tests/xray-directory.test.mjs)
(cd frontend && node node_modules/eslint/bin/eslint.js src/views/xray)
(cd frontend && node node_modules/prettier/bin/prettier.cjs --check src/views/xray)
```

可在专用测试环境为 `go test ./custom/xray` 设置 `XRAY_TEST_BINARY` 指向待核对版本的独立可执行文件。测试使用新生成的临时材料，无需提供任何现有配置。以上命令不创建 Docker 容器。多站 Docker、独立服务与浏览器场景在一次性测试环境另行执行。

## 边界和已有问题

- 覆盖所列 14 种节点类型及常用字段。上游全部高级选项、用户管理、订阅、客户端文件及路由编辑不在本次生成器内。上游检查只能自动提议 6 个已映射的默认值，其他差异保留待审。工作流以未启用的示例提供，未运行仓库定时任务、自动合并或发布。
- 未使用真实代理凭据发起流量。未验证公网 DNS、防火墙、客户端连接质量、TUN 设备或所有 OpenResty 版本。独立 VLESS Encryption 只做离线配置管理。内核配置检查不证明公网可用性。
- 相关 Go 包通过 `go vet`，本次涉及的前端文件通过 ESLint 和 Prettier。全项目 `vue-tsc --noEmit` 仍有 [4 个原有页面的 9 处类型错误](XRAY-BUILD.md)，涉及容器网络、进程详情、告警 Webhook 和网站反向代理。前端全量测试 42 项中通过 41 项，原有 DNS 文案测试缺少 `website.dnsRecordHostHelper`。本次新增的 3 项网站分组和兼容性测试全部通过。
