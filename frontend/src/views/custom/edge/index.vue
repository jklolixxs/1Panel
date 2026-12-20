<template>
    <div class="edge-page">
        <RouterButton :buttons="tabs" />
        <LayoutContent title="OpenResty 与 Xray">
            <template #title><h2 class="edge-title">OpenResty 与 Xray</h2></template>
            <template #main>
                <section class="edge" v-loading="loading">
                    <el-alert
                        v-if="error || info?.warning"
                        :title="error || info?.warning"
                        :closable="false"
                        type="warning"
                        show-icon
                    />
                    <div v-if="!info?.status" class="welcome">
                        <el-icon class="symbol" :size="30"><Connection /></el-icon>
                        <div>
                            <h3>{{ info?.enabled ? '联动服务未就绪' : '尚未启用联动' }}</h3>
                            <p>在服务器上准备独立的 OpenResty、Xray 和运行环境，再用以下命令授权面板管理专用实例。</p>
                            <div class="command">
                                <code>{{ enableCommand }}</code>
                                <el-button
                                    link
                                    type="primary"
                                    :icon="CopyDocument"
                                    aria-label="复制启用命令"
                                    @click="copy(enableCommand)"
                                />
                            </div>
                            <p>
                                支持 REALITY 与
                                XHTTP。首次保存不会启动服务，默认仅限本机访问。现有网站和外部服务保持原样。
                            </p>
                            <div class="actions">
                                <el-button type="primary" :icon="Refresh" @click="reload">重新检查</el-button>
                                <el-button @click="showDeps = true">查看依赖</el-button>
                            </div>
                        </div>
                    </div>
                    <template v-else>
                        <div class="status">
                            <div>
                                <el-tag :type="statusType" effect="light">{{ stateName[info.status.state] }}</el-tag>
                                <strong v-if="current">
                                    {{ current.config.domain }} · TCP {{ current.config.frontPort }}
                                </strong>
                                <strong v-else-if="info.history?.activeUnavailable">
                                    配置无法读取，可以停止联动或回滚。
                                </strong>
                                <strong v-else>已授权，等待首次配置</strong>
                            </div>
                            <div class="actions">
                                <el-button :icon="Refresh" @click="reload">刷新</el-button>
                                <el-button @click="showDeps = true">查看依赖</el-button>
                            </div>
                        </div>
                        <el-alert
                            v-if="info.status.recovered"
                            type="warning"
                            :closable="false"
                            title="已从备份恢复配置索引。请核对当前版本，确认无误后再启动。"
                        />
                        <div class="processes">
                            <span v-for="key in processKeys" :key="key">
                                <i :class="{ healthy: info.status.processes[key].running }"></i>
                                {{ key === 'web' ? 'OpenResty' : 'Xray' }}
                                {{
                                    info.status.processes[key].running
                                        ? '运行中 · PID ' + info.status.processes[key].pid
                                        : info.status.processes[key].installed
                                          ? '已停止'
                                          : '未安装'
                                }}
                            </span>
                        </div>
                        <p v-if="!current && !info.history?.activeUnavailable">
                            选择业务证书和独立域名。若网站已使用 443，请改用空闲高端口。
                        </p>
                        <dl v-if="current" class="details">
                            <dt>访问范围</dt>
                            <dd>{{ current.config.bind === 'public' ? '全部 IPv4 接口' : '仅本机' }}</dd>
                            <dt>网站来源</dt>
                            <dd>{{ current.originPort ? '本机 HTTP · ' + current.originPort : '内置页面' }}</dd>
                            <dt>内部端口</dt>
                            <dd>OpenResty {{ current.config.webPort }} · XHTTP {{ current.config.xhttpPort }}</dd>
                            <dt>证书到期</dt>
                            <dd>{{ date(current.until) }}</dd>
                            <dt>证书指纹</dt>
                            <dd>
                                <code>{{ current.fingerprint }}</code>
                            </dd>
                            <dt>REALITY 公钥</dt>
                            <dd>
                                <code>{{ current.config.publicKey }}</code>
                                <el-button
                                    link
                                    type="primary"
                                    :icon="CopyDocument"
                                    aria-label="复制公钥"
                                    @click="copy(current.config.publicKey)"
                                />
                            </dd>
                            <dt>配置版本</dt>
                            <dd>{{ date(current.created) }} · {{ current.version.slice(0, 10) }}</dd>
                        </dl>
                        <div class="actions">
                            <el-button type="primary" :disabled="locked" @click="editing = true">
                                {{ current ? '编辑配置' : '创建联动配置' }}
                            </el-button>
                            <el-button
                                v-if="current && !info.status.desired"
                                type="success"
                                plain
                                :disabled="locked"
                                @click="prepare('start')"
                            >
                                启动
                            </el-button>
                            <el-button
                                v-if="current && info.status.desired"
                                :disabled="locked"
                                @click="prepare('restart')"
                            >
                                重启
                            </el-button>
                            <el-button
                                v-if="info.status.desired || info.status.state === 'degraded'"
                                type="danger"
                                plain
                                :disabled="locked"
                                @click="prepare('stop')"
                            >
                                停止
                            </el-button>
                            <el-button v-if="info.history?.previous" :disabled="locked" @click="prepare('rollback')">
                                回滚到上一版
                            </el-button>
                        </div>
                        <el-divider />
                        <h3>运行日志</h3>
                        <el-table :data="info.events" empty-text="尚无运行记录" max-height="340">
                            <el-table-column label="时间" width="178">
                                <template #default="{ row }">{{ date(row.at) }}</template>
                            </el-table-column>
                            <el-table-column label="来源" prop="source" width="106" />
                            <el-table-column label="事件" min-width="240">
                                <template #default="{ row }">
                                    <span :class="{ failed: !row.ok && row.kind !== 'runtime', advisory: row.kind === 'runtime' }">
                                        {{ row.label }}
                                    </span>
                                </template>
                            </el-table-column>
                        </el-table>
                    </template>
                </section>
            </template>
        </LayoutContent>
        <el-drawer v-model="showDeps" title="联动依赖" size="min(560px, 100%)">
            <p>联动运行在独立的 systemd 服务中。安装器不会替换已有程序。</p>
            <div v-for="check in info?.checks" :key="check.name" class="dep">
                <el-tag :type="check.ready ? 'success' : 'info'">{{ check.ready ? '已检测到' : '未检测到' }}</el-tag>
                <strong>{{ check.name }}</strong>
                <code>{{ check.path }}</code>
            </div>
            <p>全新 Debian 12 x86_64 主机可使用固定版本安装工具。已有程序时，请先核对路径和版本。</p>
            <div class="command">
                <code>{{ installCommand }}</code>
                <el-button
                    link
                    type="primary"
                    aria-label="复制安装命令"
                    :icon="CopyDocument"
                    @click="copy(installCommand)"
                />
            </div>
            <p>
                启用后可用
                <code>sudo 1pctl edge status</code>
                检查服务。撤销授权并停止专用实例可用
                <code>sudo 1pctl edge disable</code>
                ，配置仍会保留。
            </p>
        </el-drawer>
        <Editor
            v-model="editing"
            :active="current"
            :inventory="info?.inventory"
            :busy="locked"
            @submit="(p) => prepare('apply', p)"
        />
        <el-dialog
            v-model="confirming"
            :title="'确认' + (plan ? actions[plan.action] : '')"
            width="min(470px, 94vw)"
            :close-on-click-modal="false"
            :show-close="!busy"
            :close-on-press-escape="!busy"
            @closed="clearPlan"
            append-to-body
        >
            <template v-if="plan">
                <el-alert
                    v-if="plan.action === 'apply'"
                    type="success"
                    :closable="false"
                    show-icon
                    title="配置、证书和端口校验通过"
                />
                <p v-if="plan.domain">{{ plan.domain }} · TCP {{ plan.frontPort }}</p>
                <p>{{ note[plan.action] }}</p>
                <p v-if="plan.action === 'rollback'">目标版本 {{ date(info!.history!.previous!.created) }}</p>
                <el-checkbox v-if="plan.credentials" v-model="saved">已妥善保存新凭据</el-checkbox>
                <el-input
                    v-if="plan.public"
                    v-model="confirmDomain"
                    :placeholder="'输入 ' + plan.domain + ' 确认对外开放'"
                />
                <p>请在 60 秒内确认，超时后需重新校验。</p>
            </template>
            <template #footer>
                <el-button :disabled="busy" @click="confirming = false">取消</el-button>
                <el-button type="primary" :disabled="!confirmed" :loading="busy" @click="apply">
                    确认{{ plan ? actions[plan.action] : '' }}
                </el-button>
            </template>
        </el-dialog>
    </div>
</template>
<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { Connection, CopyDocument, Refresh } from '@element-plus/icons-vue';
import { MsgSuccess, MsgError } from '@/utils/message';
import i18n from '@/lang';
import Editor from './editor.vue';
import {
    actions,
    commit,
    loadEdge,
    preview,
    type Page,
    type Profile,
    type Action,
    type Plan,
    type Request,
} from './api';

const tabs = computed(() =>
    [
        ['website', ''],
        ['ssl', '/ssl'],
        ['xray', '/xray'],
        ['dnsRecord', '/dns-record'],
        ['template', '/templates'],
        ['runtime', '/runtimes/php'],
    ].map(([name, path]) => ({ label: i18n.global.t('menu.' + name), ...(path ? { path: '/websites' + path } : { name: 'Website' }) })),
);
const installCommand = 'sudo 1pctl edge install-deps';
const enableCommand = 'sudo 1pctl edge enable';
const stateName = { empty: '待配置', busy: '变更中', degraded: '异常', running: '运行中', stopped: '已停止' };
const processKeys = ['web', 'xray'] as const;
const info = ref<Page>();
const current = computed(() => info.value?.history?.active);
const statusType = computed(() =>
    info.value?.status?.state === 'running' ? 'success' : info.value?.status?.state === 'degraded' ? 'danger' : 'info',
);
const loading = ref(false),
    busy = ref(false),
    showDeps = ref(false),
    editing = ref(false),
    confirming = ref(false);
const error = ref('');
const locked = computed(() => busy.value || info.value?.status?.state === 'busy');
const date = (at: number) => new Date(at).toLocaleString('zh-CN', { hour12: false });
const plan = ref<Plan>(),
    input = ref<Request>(),
    saved = ref(false),
    confirmDomain = ref('');
const confirmed = computed(
    () =>
        !!plan.value &&
        (!plan.value.credentials || saved.value) &&
        (!plan.value.public || confirmDomain.value === plan.value.domain),
);
const note = computed(() => ({
    start: '启动联动会占用所选端口。',
    stop: '停止后，联动入口将不可用，管理面板仍可访问。',
    restart: '重启会中断当前业务连接。',
    rollback: '恢复上一版配置和证书，运行中的连接可能中断。',
    apply: info.value?.status?.desired ? '保存后立即应用。失败时尝试恢复旧版本。' : '保存后保持停止，需另行确认启动。',
}));
function clearPlan() {
    plan.value = undefined;
    input.value = undefined;
    confirmDomain.value = '';
    saved.value = false;
}
async function copy(text: string) {
    try {
        await navigator.clipboard.writeText(text);
        MsgSuccess('已复制');
    } catch {
        MsgError('请选中命令手动复制');
    }
}
async function reload() {
    loading.value = true;
    try {
        info.value = (await loadEdge()).data;
        error.value = info.value.error || '';
    } catch {
        error.value = '无法读取本机联动状态，请稍后重新检查。';
        info.value = undefined;
    } finally {
        loading.value = false;
    }
}
async function prepare(action: Action, config?: Profile) {
    if (locked.value || !info.value?.history) return;
    busy.value = true;
    const request = { action, revision: info.value.history.revision, config };
    try {
        plan.value = (await preview(request)).data;
        input.value = request;
        confirming.value = true;
    } catch {
        clearPlan();
    } finally {
        busy.value = false;
    }
}
async function apply() {
    if (!confirmed.value || !input.value || !plan.value || busy.value) return;
    busy.value = true;
    try {
        await commit(input.value, plan.value.ticket, confirmDomain.value, saved.value);
        MsgSuccess(actions[plan.value.action] + '成功');
        editing.value = false;
    } catch {
        /* The panel interceptor shows the service's redacted error. */
    } finally {
        busy.value = false;
        confirming.value = false;
        await reload();
    }
}
onMounted(reload);
</script>
<style scoped>
.edge-title {
    font-size: 16px;
    font-weight: 600;
    border-inline-start: 4px solid var(--el-color-primary);
    padding-inline-start: 10px;
    line-height: 1.12;
    margin: 0;
}
.edge {
    min-height: 200px;
    overflow-wrap: anywhere;
}
.welcome,
.status,
.processes,
.status > div,
.actions,
.command {
    display: flex;
    align-items: center;
    gap: 12px;
    flex-wrap: wrap;
}
.welcome {
    align-items: flex-start;
    flex-wrap: nowrap;
    gap: 18px;
    padding: 14px 0 20px;
}
.welcome > div {
    min-width: 0;
}
.symbol {
    height: 56px;
    width: 56px;
    flex-shrink: 0;
    border-radius: 12px;
    background: var(--el-color-primary-light-9);
    color: var(--el-color-primary);
}
.edge h3 {
    font-weight: 600;
    font-size: 15px;
    margin: 3px 0 12px;
    color: var(--el-text-color-primary);
}
p {
    line-height: 1.8;
    color: var(--el-text-color-regular);
    margin: 10px 0 12px;
    max-width: 58em;
}
code {
    overflow-wrap: anywhere;
    font-size: 13px;
}
.command {
    display: inline-flex;
    max-width: 100%;
    background: var(--el-fill-color-light);
    border-radius: 5px;
    padding: 5px 12px;
}
.actions {
    gap: 8px;
}
.actions .el-button {
    margin: 0;
}
.status {
    justify-content: space-between;
    margin: 10px 0;
}
.processes {
    gap: 24px;
    color: var(--el-text-color-regular);
    padding: 10px 0;
}
.processes i {
    display: inline-block;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--el-color-info);
    margin-right: 6px;
}
.processes .healthy {
    background: var(--el-color-success);
}
.details {
    display: grid;
    grid-template-columns: 110px minmax(0, 1fr);
    border-block: 1px solid var(--el-border-color-lighter);
    row-gap: 12px;
    padding: 18px 0;
}
dt {
    color: var(--el-text-color-secondary);
}
dd {
    margin: 0;
    max-width: 680px;
    line-height: 1.5;
}
.advisory {
    color: var(--el-color-warning);
}
.failed {
    color: var(--el-color-danger);
}
.dep {
    margin: 16px 0;
}
.dep strong {
    margin-left: 10px;
}
.dep code {
    display: block;
    margin-top: 6px;
}
@media (max-width: 600px) {
    .welcome {
        flex-direction: column;
    }
    .details {
        grid-template-columns: 84px minmax(0, 1fr);
    }
    .command {
        gap: 4px;
    }
    .edge-page :deep(.el-radio-group) {
        gap: 6px;
    }
}
</style>
