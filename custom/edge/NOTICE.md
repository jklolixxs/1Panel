# Xray 联动组件

基于 [jklolixxs/mypanel v2.1.1](https://github.com/jklolixxs/mypanel/tree/a018c48fbffeb1cdfc8879b11a6600ac75123e59) 中的联动模块修改，按 [GPLv3](../../LICENSE) 提供。原作者及贡献者保留其版权。修改起始日期为 2026-12-20。

沿用配置生成与验证、进程监督、配置版本、恢复逻辑、Linux 验收测试及依赖校验工具。移除原面板登录、Caddy、管理代理与通用任务接口，使用 1Panel Core 的本地管理员会话和独立的 Unix 套接字。新增自选入口端口、业务证书和网站关联、单独的 systemd 授权及专用 Node.js 运行环境。

Node.js、OpenResty、Xray-core 及其依赖均为独立项目，默认安装不会下载这些组件。运行依赖安装命令时，工具根据固定版本及 SHA-256 从各项目发布渠道下载并保留许可。已安装的外部服务不属于本面板的管理范围。
