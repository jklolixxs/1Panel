<template>
    <div class="buttons toolbar">
        <el-button type="primary" @click="$emit('files')">配置文件管理</el-button>
        <el-button @click="$emit('generate')">生成配置</el-button>
        <span class="hint" v-if="page.report">上次检测 {{ time(page.report.time) }}</span>
    </div>
    <el-descriptions v-if="page.workspace" :column="small ? 1 : 2" border class="summary">
        <el-descriptions-item label="容器内核">
            {{ page.report?.version ? 'Xray ' + page.report.version : '未检测到版本' }} ·
            {{ current?.network || '未知网络' }}
        </el-descriptions-item>
        <el-descriptions-item label="启动时间">
            {{ page.report?.started ? time(page.report.started) : '未检测' }}
        </el-descriptions-item>
        <el-descriptions-item label="配置挂载">
            <code>{{ page.workspace.hostPath }}</code>
            →
            <code>{{ page.workspace.path }}</code>
            {{ page.workspace.readOnly ? '（容器只读）' : '' }}
        </el-descriptions-item>
        <el-descriptions-item label="配置文件">
            {{ page.workspace.files.filter((file) => !file.pending).length }} 个参与检测 ·
            {{ page.report?.errors?.length ? '存在配置问题' : 'JSON 语法与入站检查完成' }}
            <span v-if="page.report?.changed" class="pending">· 启动后有修改</span>
        </el-descriptions-item>
        <el-descriptions-item label="OpenResty 联动" :span="2">
            <el-button link type="primary" @click="$emit('gateway')">
                {{
                    page.active?.prepared
                        ? '回落已准备'
                        : page.active
                          ? '已配置 ' +
                            (page.active.domains?.length ?? (page.active.suspended?.length ? 0 : 1)) +
                            ' 个域名'
                          : '未开启'
                }}
            </el-button>
            <span v-if="page.linkWarning" class="pending wrap">{{ page.linkWarning }}</span>
            <span v-else-if="page.active?.verified" class="hint">
                本机入口已核对 · {{ time(page.active.verified) }}
            </span>
            <span v-else-if="page.active" class="hint">本机 443 页面尚未复验</span>
        </el-descriptions-item>
    </el-descriptions>
    <el-alert v-for="msg in page.report?.errors" :key="msg" type="warning" :title="msg" :closable="false" />
    <div v-if="page.workspace?.single && group && !page.active" class="buttons">
        <span class="hint wrap">当前只关联了一个文件，可检查 {{ group }} 下的全部配置。</span>
        <el-button type="primary" link @click="$emit('directory')">切换到整个目录</el-button>
    </div>
    <slot />
    <FileList v-if="page.workspace" :workspace="page.workspace" :recent="recent" @edit="$emit('edit', $event)">
        <span v-if="syncError" class="pending">同步失败，保留上次结果</span>
        <span v-else-if="!page.workspace.single" class="hint">每 10 秒同步文件列表</span>
        <el-button link type="primary" @click="$emit('refresh')">立即刷新</el-button>
    </FileList>
    <h3>入站监听</h3>
    <el-table :data="page.report?.nodes || []" empty-text="未识别到入站，请检查配置文件或生成节点">
        <el-table-column label="节点 / 文件" min-width="208">
            <template #default="{ row }">
                <strong class="wrap">{{ row.tag || '未命名' }}</strong>
                <div>
                    <el-button class="file-name" type="primary" link @click="$emit('edit', row.file)">
                        {{ row.file }}
                    </el-button>
                </div>
            </template>
        </el-table-column>
        <el-table-column label="协议与传输" min-width="145">
            <template #default="{ row }">
                {{ row.protocol.toUpperCase() }}
                <div class="hint">
                    {{ networkLabel(row.network) }} {{ row.security !== 'none' ? row.security.toUpperCase() : '' }}
                </div>
            </template>
        </el-table-column>
        <el-table-column label="监听地址" min-width="158">
            <template #default="{ row }">
                <code>{{ row.port ? endpoint(row.listen, row.port) : '—' }}</code>
                <div class="hint">{{ row.transport.toUpperCase() }}</div>
            </template>
        </el-table-column>
        <el-table-column label="监听状态" min-width="112">
            <template #default="{ row }">
                <el-tag
                    :type="
                        row.state === 'listening'
                            ? 'success'
                            : row.state === 'occupied'
                              ? 'danger'
                              : row.state === 'missing'
                                ? 'warning'
                                : 'info'
                    "
                >
                    {{ row.offline ? '仅离线' : socketState[row.state] }}
                </el-tag>
            </template>
        </el-table-column>
        <el-table-column label="联动用途" min-width="140">
            <template #default="{ row }">
                <template v-if="row.role">
                    {{ row.role === 'entry' ? 'REALITY 入口' : 'Web 后端' }}
                    <div class="hint wrap">{{ row.role === 'entry' ? '回落 ' + row.webPort : row.path }}</div>
                </template>
                <span v-else class="hint wrap">{{ row.reason || '独立使用' }}</span>
            </template>
        </el-table-column>
    </el-table>
    <p class="hint">监听状态来自容器进程的本机套接字，公网可用性需另行确认。可在配置文件管理中逐个执行内核校验。</p>
</template>
<script setup lang="ts">
import { useMediaQuery } from '@vueuse/core';
import { networkLabel, endpoint, time, type Page, type Container } from './api';
import { computed } from 'vue';
import FileList from './file-list.vue';
import { containingDirectory } from './directory';
const props = defineProps<{ page: Page; current?: Container; recent?: string; syncError?: boolean }>();
const group = computed(() => containingDirectory(props.current, props.page.binding.path));
defineEmits<{ directory: []; refresh: []; files: []; generate: []; gateway: []; edit: [file: string] }>();
const small = useMediaQuery('(max-width:720px)');
const socketState: Record<string, string> = {
    unknown: '未检测',
    missing: '未监听',
    listening: '监听中',
    occupied: '其他进程占用',
};
</script>
<style scoped>
.pending {
    color: var(--el-color-warning);
    margin-left: 6px;
}
.summary {
    margin-bottom: 18px;
}
.summary :deep(.el-descriptions__label) {
    width: 146px;
    white-space: nowrap;
}
.toolbar {
    margin: 12px 0 20px;
}
.file-name {
    max-width: 100%;
    white-space: normal;
    text-align: left;
    overflow-wrap: anywhere;
}
code {
    overflow-wrap: anywhere;
}
</style>
