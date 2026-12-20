<template>
    <span class="personal-mark" :style="{ color: value.color || 'var(--el-color-primary)' }">
        <svg
            viewBox="0 0 24 24"
            width="28"
            height="28"
            stroke="currentColor"
            fill="none"
            stroke-width="1.9"
            stroke-linejoin="round"
            stroke-linecap="round"
            aria-hidden="true"
        >
            <path :d="icons[value.icon] || icons.terminal" />
        </svg>
        <strong v-if="!compact" :title="value.name || '1Panel'">{{ value.name || '1Panel' }}</strong>
    </span>
</template>
<script setup lang="ts">
import type { Look } from './api';
import { icons } from './brand';
defineProps<{ value: Look; compact?: boolean }>();
</script>
<style scoped lang="scss">
.personal-mark {
    display: inline-flex;
    gap: 7px;
    align-items: center;
    padding: 0 9px;
    max-width: 100%;
    min-width: 0;
    box-sizing: border-box;
}
.personal-mark svg {
    flex: none;
}
.personal-mark strong {
    font-size: 18px;
    letter-spacing: -0.35px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    line-height: 1.5;
}
</style>
