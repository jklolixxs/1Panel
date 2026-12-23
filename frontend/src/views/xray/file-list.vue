<template>
    <section class="directory">
        <div class="file-header buttons">
            <h3>
                配置文件
                <el-tag type="info" size="small" round>{{ workspace.files.length }}</el-tag>
            </h3>
            <template v-if="!preview">
                <el-button v-if="!workspace.single && !workspace.grouped" type="primary" @click="$emit('create')">
                    新建配置
                </el-button>
                <el-button @click="$emit('refresh')">刷新文件</el-button>
                <slot />
            </template>
        </div>
        <div v-if="!preview" class="file-meta buttons hint">
            <span class="wrap">
                <code>{{ workspace.hostPath }}</code>
                →
                <code>{{ workspace.path }}</code>
            </span>
            <span v-if="syncError" class="warning">同步失败，保留上次结果</span>
            <span v-else>{{ workspace.single ? '单文件挂载' : '每 10 秒同步文件列表' }}</span>
            <span v-if="workspace.readOnly">容器只读</span>
        </div>
        <el-table :data="workspace.files" row-key="name" size="small" empty-text="目录中还没有 JSON 或 JSONC 文件">
            <el-table-column label="文件名" min-width="180">
                <template #default="{ row }">
                    <code class="wrap">{{ row.name }}</code>
                    <el-tag v-if="row.name === recent" size="small" type="success">新增</el-tag>
                    <div v-if="row.pending" class="warning">{{ pendingLabel(workspace, row) }}</div>
                </template>
            </el-table-column>
            <el-table-column label="大小" width="90">
                <template #default="{ row }">
                    {{ row.size < 1024 ? row.size + ' B' : (row.size / 1024).toFixed(1) + ' KB' }}
                </template>
            </el-table-column>
            <el-table-column label="最后修改" min-width="165">
                <template #default="{ row }">{{ time(row.modified) }}</template>
            </el-table-column>
            <el-table-column v-if="!preview" label="操作" fixed="right" :width="small ? 94 : 228">
                <template #default="{ row }">
                    <el-dropdown
                        v-if="small && (!row.pending || row.backup)"
                        trigger="click"
                        @command="act(row.name, $event)"
                    >
                        <el-button type="primary" link>操作</el-button>
                        <template #dropdown>
                            <el-dropdown-menu>
                                <el-dropdown-item v-if="!row.pending" command="edit">编辑</el-dropdown-item>
                                <el-dropdown-item v-if="canCheck?.(row.name)" command="check" :disabled="!!checking">
                                    {{ verifiedFile?.(row) ? '校验通过' : '内核校验' }}
                                </el-dropdown-item>
                                <el-dropdown-item v-if="row.backup" command="restore">恢复上一版</el-dropdown-item>
                            </el-dropdown-menu>
                        </template>
                    </el-dropdown>
                    <div v-else class="row-actions">
                        <el-button v-if="!row.pending" type="primary" link @click="$emit('edit', row.name)">
                            编辑
                        </el-button>
                        <el-button
                            v-if="canCheck?.(row.name)"
                            type="primary"
                            link
                            :loading="checking === row.name"
                            :disabled="!!checking"
                            @click="$emit('check', row.name)"
                        >
                            {{ verifiedFile?.(row) ? '校验通过' : '内核校验' }}
                        </el-button>
                        <el-button v-if="row.backup" type="primary" link @click="$emit('restore', row.name)">
                            恢复上一版
                        </el-button>
                    </div>
                </template>
            </el-table-column>
        </el-table>
        <p v-if="workspace.grouped" class="hint">{{ directoryHint(workspace) }}</p>
        <p v-else-if="!preview && (workspace.directBind || workspace.individual)" class="hint">
            单文件挂载在容器重启后重新加载。若仍为旧版本，请通过原 Compose 项目重新创建容器。
        </p>
    </section>
</template>

<script setup lang="ts">
import { useMediaQuery } from '@vueuse/core';
import { directoryHint, pendingLabel } from './directory';
import { time, type ConfigFile, type Workspace } from './api';

defineProps<{
    workspace: Workspace;
    preview?: boolean;
    recent?: string;
    syncError?: boolean;
    checking?: string;
    canCheck?: (name: string) => boolean;
    verifiedFile?: (file: ConfigFile) => boolean;
}>();
const emit = defineEmits<{
    edit: [name: string];
    check: [name: string];
    restore: [name: string];
    create: [];
    refresh: [];
}>();
const small = useMediaQuery('(max-width: 720px)');
function act(name: string, command: string) {
    if (command === 'edit') emit('edit', name);
    if (command === 'check') emit('check', name);
    if (command === 'restore') emit('restore', name);
}
</script>

<style scoped>
.directory {
    margin: 16px 0 20px;
}
.file-header {
    justify-content: flex-end;
}
.file-header h3 {
    margin: 0 auto 0 0;
    display: flex;
    align-items: center;
    gap: 6px;
}
.file-meta {
    margin: 8px 0;
}
</style>
