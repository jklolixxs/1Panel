<template>
    <div class="row-actions">
        <el-button link type="primary" @click="$emit('act', 'edit')">编辑文件</el-button>
        <el-dropdown v-if="compact" trigger="click" @command="$emit('act', $event)">
            <el-button link type="primary" :aria-label="'更多操作：' + (node.tag || node.file)">更多</el-button>
            <template #dropdown>
                <el-dropdown-menu>
                    <el-dropdown-item command="check" :disabled="!canCheck || !!checking">内核校验</el-dropdown-item>
                    <el-dropdown-item command="details" :disabled="!node.port">连接信息</el-dropdown-item>
                    <el-dropdown-item v-if="node.role" command="link">发起联动</el-dropdown-item>
                </el-dropdown-menu>
            </template>
        </el-dropdown>
        <template v-else>
            <el-button
                link
                type="primary"
                :loading="checking === node.file"
                :disabled="!canCheck || !!checking"
                @click="$emit('act', 'check')"
            >
                内核校验
            </el-button>
            <el-button link type="primary" :disabled="!node.port" @click="$emit('act', 'details')">连接信息</el-button>
            <el-button v-if="node.role" link type="primary" @click="$emit('act', 'link')">发起联动</el-button>
        </template>
    </div>
</template>

<script setup lang="ts">
import type { Inbound } from './api';

defineProps<{ node: Inbound; compact: boolean; canCheck: boolean; checking?: string }>();
defineEmits<{ act: [command: string] }>();
</script>
