# 1Panel · 独立 Xray 分区

基于 1Panel 社区版的非官方个人构建，适用于 Linux x86_64。保留官方 HTTP 和 SSL 逻辑。可关联已有 Docker Xray 容器，编辑、生成和导出配置，联动 OpenResty。

**v2.6.1-xray.3** 支持按目录管理 Xray 配置。同一目录下逐个挂载的文件也能一起检查。在「检测状态」查看 JSON 和 JSONC 文件名，保存节点后立即显示新文件。外部新增、改名和删除每 10 秒同步一次。[本版下载](https://github.com/jklolixxs/1Panel/releases/tag/v2.6.1-xray.3) · [操作手册](docs/PERSONAL.md#检测状态) · [验证记录](docs/XRAY-NODES.md)

[最新 Release](https://github.com/jklolixxs/1Panel/releases/latest) · [安装、升级与回退手册](docs/PERSONAL.md) · [功能截图](docs/PERSONAL.md#打开独立分区) · [构建与验收](docs/XRAY-BUILD.md)

**全新安装** · 只在未安装 1Panel 的主机上执行。

```bash
curl -fsSL --proto '=https' --proto-redir '=https' \
  https://github.com/jklolixxs/1Panel/releases/latest/download/1panel-personal.sh \
  -o 1panel-personal.sh && sudo bash 1panel-personal.sh --lang zh
```

**面板内更新** · 从 v2.6.1-xray.2 起，面板会从本仓库的 GitHub 最新正式版检查更新，显示完整的 `v主版本.次版本.补丁号-xray.构建号`。同步上游代码后，需要发布带签名清单的正式安装包，面板才会提示更新。

**脚本升级** · 支持本仓库 `v2.6.1-custom.1`、`v2.6.1-xray.1` 和 `v2.6.1-xray.2` 的标准 systemd 安装。首个 Xray 版本请用脚本迁移。`xray.2` 也可直接使用面板页脚的「更新」。请先备份，升级会短暂重启 Core 和 Agent。末尾追加 `--check` 可只做预检。

```bash
curl -fsSL --proto '=https' --proto-redir '=https' \
  https://github.com/jklolixxs/1Panel/releases/latest/download/1panel-personal.sh \
  -o 1panel-personal.sh && sudo bash 1panel-personal.sh --upgrade
```

这两条命令跟随最新正式版。下方为上游社区版说明，其中的官方安装和更新入口会安装官方版本。

---

<p align="center"><a href="https://1panel.pro"><img src="https://resource.1panel.pro/img/1panel-logo.png" alt="1Panel" width="300" /></a></p>
<p align="center">
  Loved by a global community of <strong>2.5M+</strong> self-hosters.
</p>

<p align="center">
  <a href="https://trendshift.io/repositories/2462" target="_blank"><img src="https://trendshift.io/api/badge/repositories/2462" alt="1Panel-dev%2F1Panel | Trendshift" style="width: 240px; height: auto;" /></a>
</p>

<p align="center">
  <a href="https://www.gnu.org/licenses/gpl-3.0.html"><img src="https://shields.io/github/license/1Panel-dev/1Panel?color=%231890FF" alt="License: GPL v3"></a>
  <a href="https://discord.gg/bUpUqWqdRr"><img src="https://img.shields.io/discord/1318846410149335080?logo=discord&labelColor=%20%235462eb&logoColor=%20%23f5f5f5&color=%20%235462eb" alt="Discord"></a>
  <a href="https://github.com/1Panel-dev/1Panel/releases"><img src="https://img.shields.io/github/v/release/1Panel-dev/1Panel" alt="GitHub release"></a>
  <a href="https://github.com/1Panel-dev/1Panel"><img src="https://img.shields.io/github/stars/1Panel-dev/1Panel?color=%231890FF&style=flat-square" alt="Stars"></a>
</p>

<p align="center">
  <a href="/README.md"><img alt="English" src="https://img.shields.io/badge/English-d9d9d9"></a>
  <a href="/docs/README.zh-Hans.md"><img alt="中文(简体)" src="https://img.shields.io/badge/中文(简体)-d9d9d9"></a>
  <a href="/docs/README.ja.md"><img alt="日本語" src="https://img.shields.io/badge/日本語-d9d9d9"></a>
  <a href="/docs/README.pt-br.md"><img alt="Português (Brasil)" src="https://img.shields.io/badge/Português (Brasil)-d9d9d9"></a>
  <a href="/docs/README.ar.md"><img alt="العربية" src="https://img.shields.io/badge/العربية-d9d9d9"></a>
  <a href="/docs/README.de.md"><img alt="Deutsch" src="https://img.shields.io/badge/Deutsch-d9d9d9"></a>
  <a href="/docs/README.es-es.md"><img alt="Español" src="https://img.shields.io/badge/Español-d9d9d9"></a>
  <a href="/docs/README.fr.md"><img alt="français" src="https://img.shields.io/badge/français-d9d9d9"></a>
  <a href="/docs/README.ko.md"><img alt="한국어" src="https://img.shields.io/badge/한국어-d9d9d9"></a>
  <a href="/docs/README.id.md"><img alt="Bahasa Indonesia" src="https://img.shields.io/badge/Bahasa Indonesia-d9d9d9"></a>
  <a href="/docs/README.zh-Hant.md"><img alt="中文(繁體)" src="https://img.shields.io/badge/中文(繁體)-d9d9d9"></a>
  <a href="/docs/README.tr.md"><img alt="Türkçe" src="https://img.shields.io/badge/Türkçe-d9d9d9"></a>
  <a href="/docs/README.ru.md"><img alt="Русский" src="https://img.shields.io/badge/Русский-d9d9d9"></a>
  <a href="/docs/README.ms.md"><img alt="Bahasa Melayu" src="https://img.shields.io/badge/Bahasa Melayu-d9d9d9"></a>
  <a href="/docs/README.fa.md"><img alt="Persian" src="https://img.shields.io/badge/%D9%81%D8%A7%D8%B1%D8%B3%DB%8C-d9d9d9"></a>
  <a href="/docs/README.lo.md"><img alt="ພາສາລາວ" src="https://img.shields.io/badge/%E0%BA%9E%E0%BA%B2%E0%BA%AA%E0%BA%B2%E0%BA%A5%E0%BA%B2%E0%BA%A7-d9d9d9"></a>
</p>

---

## What is 1Panel?

1Panel is a modern, open-source Linux server management panel and a lightweight AI management platform. Through an intuitive web interface, it provides users with comprehensive, one-stop server management capabilities:
- **AI Management**: Offers a unified management platform from bare metal to agents (Metal-to-Agent). It integrates an AI gateway, and Skills Hub, while supporting centralized management of agents and models.
- **Efficient Visual Operations**: Easily manage Linux servers through a web-based GUI, streamlining tasks such as host monitoring, file management, database management, and container management.
- **Rapid Website Deployment**: Deeply integrates with popular website builders like WordPress and Halo. It enables one-click domain binding and SSL certificate configuration, significantly lowering the barrier to website creation.
- **Curated App Store**: Features a built-in store of high-quality open-source applications, providing one-click installation and upgrade services to effortlessly extend server capabilities.
- **Enterprise-Grade Security**: Deploys applications based on container technology to effectively minimize vulnerability exposure. It also provides security features such as WAF and log auditing to ensure comprehensive server protection.
- **One-Click Data Backup**: Supports one-click backup and restoration, and integrates with various cloud storage solutions to ensure data security and prevent loss.

## Why 1Panel?

| | 1Panel | cPanel / Plesk | aaPanel | Webmin |
|--|--------|----------------|---------|--------|
| Free & open source | ✅ | ❌ | Partial | ✅ |
| AI management | ✅ | ❌ | ❌ | ❌ |
| One-click app marketplace | ✅ 165+ apps | ❌ | ✅ | ❌ |
| Modern UI (post-2020) | ✅ | ❌ | Partial | ❌ |
| Docker / container management | ✅ | ❌ | ❌ | ❌ |
| Active development | ✅ | ✅ | ✅ | Slow |

## Quick Start

Prepare your Linux server and run the following script:

```bash
bash -c "$(curl -sSL https://resource.1panel.pro/v2/quick_start.sh)"
```

After installation, open `http://<your-server-ip>:<port>/<security-path>` in your browser.  
Run `1pctl user-info` via SSH if you need to retrieve your access credentials.

## Screenshot

![1Panel UI](https://resource.1panel.pro/img/overview_en_v2.png)

## Pro Edition

1Panel OSS is free forever. 1Panel Pro and Ent adds features built for teams and production workloads:

| Feature | OSS | Pro | Ent |
|---------|:---:|:---:|:---:|
| One-click app installs | ✅ | ✅ | ✅ |
| AI agents (OpenClaw) | 5 agent | Unlimited | ✅ |
| WAF & advanced security | Basic | ✅ | ✅ |
| Website tamper protection | ❌ | ✅ | ✅ |
| Website uptime monitoring | ❌ | ✅ | ✅ |
| Multi-node management | ❌ | ✅ | ✅ |
| Custom logo & theme | ❌ | ✅ | ✅ |
| KVM Web UI | ❌ | ❌ | ✅ |
| AI Gateway | ❌ | ❌ | ✅ |
| Priority support | ❌ | ❌ | ✅ |

## Community & Support

- **Discord** — [Join the community](https://discord.gg/bUpUqWqdRr) for help, feature requests, and show-and-tell
- **Docs** — [1panel.pro/docs](https://1panel.pro/docs)
- **Issues** — [GitHub Issues](https://github.com/1Panel-dev/1Panel/issues) for bug reports

## Security

Found a vulnerability? Please read [SECURITY.md](/SECURITY.md) before disclosing.

## License

Licensed under the [GNU General Public License v3.0](https://www.gnu.org/licenses/gpl-3.0.html).
