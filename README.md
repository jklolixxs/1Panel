# 1Panel 社区版 · 个人自用分支

本仓库由 [jklolixxs](https://github.com/jklolixxs) 独立维护，仅供个人学习、研究和自用。基于 [1Panel 社区版](https://github.com/1Panel-dev/1Panel) 进行修改，与 1Panel 官方及 FIT2CLOUD 无隶属、合作或背书关系。原项目名称、商标和版权归各自权利人所有。

开发基线为 [v2.6.1](https://github.com/1Panel-dev/1Panel/releases/tag/v2.6.1)。本分支首次启动前生成本机 IP 自签证书，管理端只接受 HTTPS，禁止安装会覆盖定制功能的官方更新包。联动功能与自用运维工具在此分支开发。

## 使用说明

- 仅使用本仓库经过验证的[发行版本](https://github.com/jklolixxs/1Panel/releases)。开源代码的默认分支用于开发。
- 请勿将上游安装脚本用于安装或升级此分支。新装程序在发现已有面板数据时会停止。
- 浏览器默认不信任自签证书。首次登录先通过服务器终端核对 SHA-256 指纹。需要重签时在服务器上使用 `sudo 1pctl reset https [IP ...]`，方括号表示可选参数。
- 修改、反馈及同步请求仅在本仓库内处理。请勿向上游提交本分支的改动，也不要在反馈中粘贴访问入口、密钥或完整配置。

## 来源和许可

沿用 [GPLv3](LICENSE)。自 2026-12-20 起的个人修改见 [Git 历史](https://github.com/jklolixxs/1Panel/commits/main/)。保留 [上游说明](docs/UPSTREAM.en.md) 和 [安装器许可](custom/installer/LICENSE)。版本来源见 [custom/upstream.json](custom/upstream.json)。
