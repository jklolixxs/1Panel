<template>
    <section class="directory" aria-label="配置文件列表">
        <div v-if="!preview || pending" class="buttons file-header">
            <strong v-if="!preview">配置文件（{{ workspace.files.length }}）</strong>
            <span v-if="pending" class="pending">{{ pending }} 个待配置</span>
            <slot />
        </div>
        <div v-if="workspace.files.length" class="file-grid">
            <div
                v-for="file in workspace.files"
                :key="file.name"
                class="file-row"
                :class="{ recent: recent === file.name }"
            >
                <el-icon aria-hidden="true"><Document /></el-icon>
                <span v-if="preview || file.pending" class="wrap">{{ file.name }}</span>
                <button v-else type="button" class="edit-file wrap" @click="$emit('edit', file.name)">
                    {{ file.name }}
                </button>
                <span v-if="file.containerName && file.containerName !== file.name" class="hint wrap">
                    → {{ file.containerName }}
                </span>
                <span v-if="recent === file.name" class="new">新增</span>
                <span v-if="file.pending" class="pending">{{ pendingLabel(workspace, file) }}</span>
            </div>
        </div>
        <p v-else class="hint">目录中还没有 JSON 或 JSONC 文件。</p>
        <p v-if="workspace.grouped" class="hint">{{ directoryHint(workspace) }}</p>
    </section>
</template>
<script setup lang="ts">
import { computed } from 'vue';
import { Document } from '@element-plus/icons-vue';
import { directoryHint, pendingLabel } from './directory';
import type { Workspace } from './api';
const props = defineProps<{ workspace: Workspace; preview?: boolean; recent?: string }>();
defineEmits<{ edit: [name: string] }>();
const pending = computed(() => props.workspace.files.filter((f) => f.pending).length);
</script>
<style scoped>
.directory {
    margin: 16px 0 22px;
}
.file-header {
    margin-bottom: 10px;
}
.file-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 300px), 1fr));
    gap: 1px;
    padding: 1px;
    background: var(--el-border-color-lighter);
    max-height: 288px;
    overflow: auto;
    border-radius: 4px;
}
.file-row {
    display: flex;
    align-items: center;
    gap: 7px;
    padding: 10px 12px;
    font-size: 13px;
    background: var(--el-bg-color);
    min-width: 0;
}
.file-row .el-icon {
    color: var(--el-text-color-secondary);
    flex-shrink: 0;
}
.edit-file {
    cursor: pointer;
    color: var(--el-color-primary);
    font: inherit;
    text-align: left;
    border: 0;
    background: none;
    padding: 0;
    min-width: 0;
}
.edit-file:hover {
    text-decoration: underline;
}
.recent {
    background: var(--el-color-success-light-9);
}
.new,
.pending {
    font-size: 12px;
    flex-shrink: 0;
}
.new {
    color: var(--el-color-success-dark-2);
}
.pending {
    color: var(--el-color-warning-dark-2);
}
</style>
