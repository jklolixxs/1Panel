# 3x-ui 节点生成对照

此工具在开发仓库运行，生产面板没有拉取上游或替换容器的代码。`workflow.yml.example` 是未启用的 GitHub Actions 示例，支持每日检查或手动指定完整提交。示例保留检查报告，只对通过 Go 测试的白名单改动创建草稿 PR。没有自动合并或发布步骤。

## 本地复查

需要 Node.js 22 以上。先将官方 [3x-ui](https://github.com/MHSanaei/3x-ui) 的参考提交和目标提交分别检出到干净目录。不要在上游目录安装依赖或运行构建脚本。以下命令在本目录执行。

```sh
npm ci --ignore-scripts
THREEXUI_REFERENCE=/tmp/reference npm test
node sync.mjs --base-source /tmp/reference --source /tmp/candidate --commit "$(git -C /tmp/candidate rev-parse HEAD)"
```

- `baseline.json` 记录参考提交、规则版本、目标内核、文件摘要和固定样例结果。`accepted` 为 null 表示尚未确认完整对齐。`out/state.json` 单独保存本次检查位置、已验收提交和待审项。重复检查同一提交不会重复登记，后续无关变更不会清除失败记录。
- 每次扫描协议、入站字段、传输、安全选项、相关依赖、Go 生成和校验函数。表单适配器与 Zod 规则在无宿主接口的 QuickJS 中运行。固定输入经过上游表单转换，按字段类型、数组顺序和规范化对象键做摘要，比较 14 个协议、9 种传输及支持组合。Go 后端按相关函数内容跟踪，不执行上游 Go 代码。此范围不等同于逐行复现 3x-ui 的数据库或服务端流程。
- `unrelated` 只写报告。仅当默认值以外的源码一致、没有其他语义变化，且本地没有分叉时，XHTTP 模式、mKCP MTU、TUN MTU、Shadowsocks 默认方法与监听协议、Tunnel 监听协议 可产生 `out/candidate.patch`。补丁只指向 `core/custom/xray/defaults.json`。新增协议、密钥、依赖、未覆盖字段、规则变更和提取失败返回退出码 2 并留待复核。核对 `report.json` 与按提交命名的摘要。
- 在仓库根目录先运行 `git apply --check custom/xray-sync/out/candidate.patch`。确认后在独立分支应用，检查单入站、两版 Xray 合成样例、兼容性与网站联动。只有这些检查及人工核对都通过后，才把报告中对应的 snapshot、reference、accepted 和回退提交一同纳入版本控制。撤回时回退该变更及其基线，保留本地检查记录。
- 不将真实配置、证书或客户端身份放入样例、报告或 CI。工作流缓存仅便于衔接运行，长期验收记录以仓库内的基线为准。

## 本次复核

`10ab4330ce04937bb71787e836ac933d4c3bc2a4` 到 `5e211451187b830cef7ed683e323ed55389a05ed` 的受跟踪字段及样例无变化，没有生成补丁。回放另覆盖订阅页面、默认值与无关改动混合、共享能力变化、新协议、依赖变化、提取失败及重试。在临时仓库中用 Git 验证了补丁可以应用和反向撤回。
