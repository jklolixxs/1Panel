<template>
    <div class="overview-grid">
        <section class="summary-card">
            <h3>容器状态</h3>
            <el-tag :type="current?.state === 'running' ? 'success' : 'info'">
                {{ current ? stateName(current.state) : '未检测到容器' }}
            </el-tag>
            <p class="hint">
                {{ page.report?.version ? 'Xray ' + page.report.version : '内核版本待检测' }} /
                {{ current?.network || '网络模式待检测' }}
            </p>
            <p class="hint">启动 {{ page.report?.started ? time(page.report.started) : '时间待检测' }}</p>
        </section>
        <section class="summary-card">
            <h3>入站监听健康度</h3>
            <el-tag :type="health">{{ listening }} / {{ nodes.length }} 监听中</el-tag>
            <p class="hint">{{ occupied }} 个端口占用 / {{ missing }} 个未监听</p>
            <p v-if="page.report?.time" class="hint">检测于 {{ time(page.report.time) }}</p>
        </section>
        <section class="summary-card">
            <h3>待生效变更 / 待配置</h3>
            <el-tag :type="pending || page.report?.changed ? 'warning' : 'info'">{{ pending }} 个待配置文件</el-tag>
            <p class="hint">
                {{
                    page.report?.changed
                        ? '容器启动后有配置修改'
                        : page.report
                          ? '未检测到待生效变更'
                          : '变更状态待检测'
                }}
            </p>
        </section>
        <section class="summary-card">
            <h3>443 联动状态</h3>
            <el-button type="primary" link @click="$emit('gateway')">{{ linkState }} ›</el-button>
            <p v-if="page.linkWarning" class="warning wrap">{{ page.linkWarning }}</p>
            <p v-else-if="page.active?.verified" class="hint">已核对 {{ time(page.active.verified) }}</p>
            <p v-else class="hint">{{ page.active ? '本机 443 待核对' : 'OpenResty 联动' }}</p>
        </section>
    </div>
    <div v-if="page.workspace?.single && group && !page.active" class="buttons toolbar">
        <el-button link type="primary" @click="$emit('directory')">切换到整个目录</el-button>
        <span class="hint wrap">检查 {{ group }} 下的全部配置</span>
    </div>
    <el-alert v-for="msg in page.report?.errors" :key="msg" type="warning" :title="msg" :closable="false" show-icon />
    <slot />
    <FileList
        v-if="page.workspace"
        :workspace="page.workspace"
        :recent="recent"
        :checking="checking"
        :can-check="canCheck"
        :verified-file="verifiedFile"
        :sync-error="syncError"
        @edit="$emit('edit', $event)"
        @restore="$emit('restore', $event)"
        @check="$emit('check', $event)"
        @create="$emit('create')"
        @refresh="$emit('refresh')"
    >
        <el-button @click="$emit('generate')">生成配置</el-button>
    </FileList>
    <h3>入站监听</h3>
    <ul v-if="mobile && nodes.length" class="listener-cards">
        <li v-for="row in nodes" :key="JSON.stringify([row.file, row.tag, row.port, row.listen])" class="listener-card">
            <div class="listener-head">
                <strong class="wrap">{{ row.tag || '未命名' }}</strong>
                <el-tag :type="listenerState(row).type">{{ listenerState(row).label }}</el-tag>
            </div>
            <div class="hint wrap">
                <code>{{ row.file }}</code>
            </div>
            <div class="listener-details">
                <span>{{ protocolDetails(row) }}</span>
                <code v-if="row.port">{{ endpoint(row.listen, row.port) }}</code>
            </div>
            <p class="hint listener-role">
                {{ roleLabel(row) }}
                <code v-if="row.role === 'web'">{{ row.path }}</code>
            </p>
            <NodeActions
                :node="row"
                compact
                :can-check="canCheck(row.file)"
                :checking="checking"
                @act="act(row, $event)"
            />
        </li>
    </ul>
    <el-empty v-else-if="mobile" description="未识别到入站，请检查配置文件或生成节点" />
    <el-table v-else :data="nodes" size="small" empty-text="未识别到入站，请检查配置文件或生成节点">
        <el-table-column label="节点 / 文件" :min-width="compact ? 132 : 180">
            <template #default="{ row }">
                <strong class="wrap">{{ row.tag || '未命名' }}</strong>
                <div class="hint wrap">
                    <code>{{ row.file }}</code>
                </div>
                <div v-if="compact" class="hint wrap">{{ protocolDetails(row) }}</div>
            </template>
        </el-table-column>
        <el-table-column v-if="!compact" label="协议与传输" min-width="132">
            <template #default="{ row }">
                {{ row.protocol.toUpperCase() }}
                <div class="hint">
                    {{ networkLabel(row.network) }} {{ row.security !== 'none' ? row.security.toUpperCase() : '' }}
                </div>
            </template>
        </el-table-column>
        <el-table-column label="监听地址" :min-width="compact ? 104 : 145">
            <template #default="{ row }">
                <code>{{ row.port ? endpoint(row.listen, row.port) : '—' }}</code>
                <div class="hint">{{ row.transport.toUpperCase() }}</div>
            </template>
        </el-table-column>
        <el-table-column label="监听状态" :min-width="compact ? 108 : 116">
            <template #default="{ row }">
                <el-tag :type="listenerState(row).type">{{ listenerState(row).label }}</el-tag>
            </template>
        </el-table-column>
        <el-table-column v-if="!compact" label="联动用途" min-width="140">
            <template #default="{ row }">
                <template v-if="row.role">
                    {{ roleLabel(row) }}
                    <div v-if="row.role === 'web'" class="hint wrap">
                        <code>{{ row.path }}</code>
                    </div>
                </template>
                <span v-else class="hint wrap">{{ row.reason || '独立使用' }}</span>
            </template>
        </el-table-column>
        <el-table-column label="操作" :fixed="compact ? false : 'right'" :min-width="compact ? 118 : 302">
            <template #default="{ row }">
                <NodeActions
                    :node="row"
                    :compact="compact"
                    :can-check="canCheck(row.file)"
                    :checking="checking"
                    @act="act(row, $event)"
                />
            </template>
        </el-table-column>
    </el-table>
    <p class="hint">监听状态来自本机套接字。公网可用性需另行确认。</p>
    <el-dialog
        :model-value="!!connection"
        title="连接信息"
        width="min(500px, 94%)"
        class="xray-dialog"
        @close="connection = undefined"
    >
        <template v-if="connection">
            <el-descriptions :column="1" border>
                <el-descriptions-item label="节点">{{ connection.tag || connection.file }}</el-descriptions-item>
                <el-descriptions-item label="本机监听">
                    <code>{{ endpoint(connection.listen, connection.port) }}</code>
                </el-descriptions-item>
                <el-descriptions-item label="协议 / 传输">
                    {{ connection.protocol }} / {{ networkLabel(connection.network) || connection.transport }}
                </el-descriptions-item>
                <el-descriptions-item label="安全方式">{{ connection.security }}</el-descriptions-item>
                <el-descriptions-item v-if="connection.names?.length || connection.host" label="服务名 / Host">
                    {{ connection.names?.join('、') || connection.host }}
                </el-descriptions-item>
                <el-descriptions-item v-if="connection.path" label="路径 / 服务名">
                    <code>{{ connection.path }}</code>
                </el-descriptions-item>
            </el-descriptions>
            <p class="hint">检测结果仅提供监听参数。分享链接需要公网服务器地址及对应客户端凭据。</p>
        </template>
    </el-dialog>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import { useMediaQuery } from '@vueuse/core';
import {
    networkLabel,
    endpoint,
    stateName,
    time,
    type ConfigFile,
    type Container,
    type Inbound,
    type Page,
} from './api';
import FileList from './file-list.vue';
import NodeActions from './node-actions.vue';
import { containingDirectory } from './directory';

const props = defineProps<{
    page: Page;
    current?: Container;
    recent?: string;
    syncError?: boolean;
    checking?: string;
    canCheck: (name: string) => boolean;
    verifiedFile: (file: ConfigFile) => boolean;
}>();
const emit = defineEmits<{
    directory: [];
    refresh: [];
    create: [];
    generate: [];
    gateway: [];
    edit: [file: string];
    check: [file: string];
    restore: [file: string];
    linkNode: [node: Inbound];
}>();
const group = computed(() => containingDirectory(props.current, props.page.binding.path));
const compact = useMediaQuery('(width < 1200px)');
const mobile = useMediaQuery('(width < 768px)');
const connection = ref<Inbound>();
const nodes = computed(() => props.page.report?.nodes || []);
const count = (state: Inbound['state']) => nodes.value.filter((node) => !node.offline && node.state === state).length;
const listening = computed(() => count('listening'));
const occupied = computed(() => count('occupied'));
const missing = computed(() => count('missing'));
const health = computed(() =>
    occupied.value
        ? 'danger'
        : missing.value
          ? 'warning'
          : nodes.value.length && listening.value === nodes.value.length
            ? 'success'
            : 'info',
);
const pending = computed(() => props.page.workspace?.files.filter((f) => f.pending).length || 0);
const linkState = computed(() => {
    const active = props.page.active;
    return active?.handoff ? '交接中' : active?.prepared ? '回落已准备' : active ? '已应用' : '未开启';
});
const socketState = {
    unknown: { label: '未检测', type: 'info' },
    missing: { label: '未监听', type: 'warning' },
    listening: { label: '监听中', type: 'success' },
    occupied: { label: '其他进程占用', type: 'danger' },
} as const;
function listenerState(node: Inbound) {
    return node.offline ? { label: '仅离线', type: 'info' as const } : socketState[node.state] || socketState.unknown;
}
function protocolDetails(row: Inbound) {
    return [
        row.protocol.toUpperCase(),
        networkLabel(row.network) || row.transport.toUpperCase(),
        row.security !== 'none' ? row.security.toUpperCase() : '',
    ]
        .filter(Boolean)
        .join(' / ');
}
function roleLabel(row: Inbound) {
    if (row.role === 'entry') return 'REALITY 入口 · 回落 ' + row.webPort;
    if (row.role === 'web') return 'Web 后端';
    return row.reason || '独立使用';
}
function act(row: Inbound, command: string) {
    if (command === 'edit') emit('edit', row.file);
    if (command === 'check') emit('check', row.file);
    if (command === 'details') connection.value = row;
    if (command === 'link') emit('linkNode', row);
}
</script>

<style scoped>
.overview-grid {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 12px;
    margin: 12px 0;
}
.summary-card {
    min-width: 0;
    padding: 14px;
    border: 1px solid var(--el-border-color);
    border-radius: var(--el-border-radius-base);
    background: var(--el-bg-color);
}
.summary-card h3 {
    font-size: 14px;
    margin: 0 0 10px;
    color: var(--el-text-color-primary);
}
.summary-card p {
    margin: 6px 0 0;
}
.listener-cards {
    display: grid;
    gap: 10px;
    padding: 0;
    list-style: none;
}
.listener-card {
    min-width: 0;
    padding: 12px;
    border: 1px solid var(--el-border-color);
    border-radius: var(--el-border-radius-base);
    background: var(--el-bg-color);
}
.listener-head,
.listener-details {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
}
.listener-head .el-tag {
    flex-shrink: 0;
}
.listener-details {
    flex-wrap: wrap;
    margin-top: 8px;
}
.listener-role {
    margin: 4px 0 8px;
}
.toolbar {
    margin: 14px 0;
}
@media (max-width: 900px) {
    .overview-grid {
        grid-template-columns: repeat(2, minmax(0, 1fr));
    }
}
@media (max-width: 480px) {
    .overview-grid {
        grid-template-columns: minmax(0, 1fr);
    }
}
</style>
