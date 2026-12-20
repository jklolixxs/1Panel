<template>
    <div class="personal-page">
        <div class="wide-tabs"><RouterButton :buttons="tabs" :active-path="route.path" /></div>
        <el-select class="small-tabs" :model-value="route.path" @change="go" aria-label="自用增强">
            <el-option v-for="tab in tabs" :key="tab.path" :label="tab.label" :value="tab.path" />
        </el-select>
        <section class="surface" v-loading="busy">
            <header class="op-header">
                <div>
                    <h2>{{ currentTitle }}</h2>
                    <p v-if="description[section]">{{ description[section] }}</p>
                </div>
                <div class="op-actions">
                    <el-radio-group v-if="['reports', 'monitor'].includes(section)" v-model="days" @change="reload()">
                        <el-radio-button :value="1">近 24 小时</el-radio-button>
                        <el-radio-button :value="7">近 7 天</el-radio-button>
                    </el-radio-group>
                    <el-button :icon="Refresh" :disabled="busy" @click="reload()">刷新</el-button>
                </div>
            </header>
            <el-alert v-if="error" :title="error" type="error" :closable="false" show-icon />
            <template v-else>
                <ReportView
                    v-if="report && ['mobile', 'reports', 'monitor'].includes(section)"
                    :section="section"
                    :report="report"
                    :days="days"
                    :services="services"
                />
                <Integrity v-else-if="report && section === 'integrity'" :report="report" :key="loadedAt" />
                <ServicesView
                    v-else-if="services && servicePages.includes(section)"
                    :section="section"
                    :value="services"
                    :peers="peers"
                    @update="reload"
                />
                <Appearance v-else-if="section === 'appearance' && look" :value="look" :key="loadedAt" />
                <footer v-if="loadedAt && section !== 'appearance'">
                    <span>本机数据 · {{ time(loadedAt) }}</span>
                    <span v-if="section === 'mobile'">页面可见时每 60 秒刷新</span>
                </footer>
            </template>
        </section>
    </div>
</template>

<script lang="ts" setup>
import { ref, computed, watch, onBeforeUnmount, onDeactivated, onActivated } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { Refresh } from '@element-plus/icons-vue';
import i18n from '@/lang';
import ReportView from './report.vue';
import ServicesView from './services.vue';
import Appearance from './appearance.vue';
import Integrity from './integrity.vue';
import {
    getReport,
    getServices,
    getPeers,
    getLook,
    time,
    type Section,
    type Look,
    type Report,
    type Services,
    type Peer,
} from './api';

const route = useRoute();
const router = useRouter();
const servicePages: Section[] = ['waf', 'nodes', 'sync', 'availability'];
const all: Section[] = [
    'mobile',
    'waf',
    'nodes',
    'reports',
    'monitor',
    'sync',
    'integrity',
    'availability',
    'appearance',
];
const tabs = computed(() =>
    all.map((s) => ({
        label: i18n.global.t('menu.Personal' + s[0].toUpperCase() + s.slice(1)),
        path: '/personal/' + s,
    })),
);
const currentTitle = computed(() => tabs.value.find((t) => t.path === route.path)?.label);
const description: Record<Section, string> = {
    mobile: '资源使用、站点告警和常用操作',
    monitor: '按站点汇总当前访问日志，探测请求仅发往本机。',
    reports: '依据保留的监控样本和操作记录生成，可导出为 CSV 文件。',
    integrity: '保护静态站点的 index 目录，每 15 分钟比对文件内容、权限和属主。',
    waf: '使用 Coraza 与 OWASP CRS 检查经过本机代理的请求。',
    nodes: '通过双向 TLS 读取已配对节点的主机和后端状态。',
    sync: '将授权的静态文件拉取到本机独立目录，保存前可核对每项改动。',
    availability: '在本机 HTTP 实例间轮询分流，每 5 秒检查一次健康状态。',
    appearance: '调整侧栏标识、登录页和主题色，设置对本机面板的所有访问者生效。',
};
const go = (path: string) => router.push(path);
const section = computed(() => route.path.split('/')[2] as Section);
const report = ref<Report>();
const services = ref<Services>();
const peers = ref<Peer[]>([]);
const look = ref<Look>();
const loadedAt = ref(0);
const days = ref(1);
const busy = ref(false);
const error = ref('');
let seq = 0;
let active = true;
const reload = async (silent = false) => {
    const n = ++seq;
    const page = section.value;
    if (!all.includes(page)) return;
    error.value = '';
    busy.value = silent !== true;
    try {
        if (['mobile', 'reports', 'monitor', 'integrity'].includes(page)) {
            const r = await getReport(['reports', 'monitor'].includes(page) ? days.value : 1);
            if (n !== seq) return;
            report.value = r.data;
        }
        if (servicePages.includes(page) || page === 'mobile') {
            const s = await getServices();
            if (n !== seq) return;
            services.value = s.data;
            if (s.data.enabled && ['sync', 'nodes'].includes(page)) {
                const list = await getPeers();
                if (n !== seq) return;
                peers.value = list.data;
            }
        }
        if (page === 'appearance') {
            const res = await getLook();
            if (n !== seq) return;
            look.value = res.data;
        }
        loadedAt.value = Date.now();
    } catch (e) {
        if (n === seq)
            error.value = e instanceof Error && e.message ? e.message : '无法获取本机数据，请检查服务状态后刷新。';
    } finally {
        if (n === seq) busy.value = false;
    }
};
watch(
    section,
    () => {
        if (active && all.includes(section.value)) {
            report.value = undefined;
            services.value = undefined;
            loadedAt.value = 0;
            reload();
        }
    },
    { immediate: true },
);
const timer = setInterval(() => {
    if (active && !document.hidden && section.value === 'mobile' && !busy.value) reload(true);
}, 60000);
onActivated(() => {
    const returning = !active;
    active = true;
    if (returning && all.includes(section.value)) reload();
});
onDeactivated(() => {
    active = false;
    seq++;
});
onBeforeUnmount(() => {
    clearInterval(timer);
    seq++;
});
</script>

<style lang="scss">
.personal-page {
    --line: var(--el-border-color-lighter);
    --muted: var(--el-text-color-regular);
    --faint: var(--el-fill-color-lighter);
    --accent: var(--el-color-primary);
    min-width: 0;
    font-size: 14px;
    color: var(--el-text-color-primary);
    .small-tabs {
        display: none;
    }
    .surface {
        margin-top: 12px;
        border: 1px solid var(--line);
        border-radius: 5px;
        background: var(--el-bg-color);
        padding: 22px;
        box-shadow: var(--el-box-shadow-light);
        min-height: 310px;
    }
    h2,
    h3,
    p {
        margin: 0;
    }
    h2 {
        font-size: 18px;
        font-weight: 600;
        line-height: 1.45;
        display: flex;
        align-items: center;
        gap: 10px;
    }
    h2::before {
        content: '';
        height: 18px;
        border-left: 3px solid var(--accent);
        border-radius: 2px;
    }
    h3 {
        font-size: 15px;
        font-weight: 600;
        line-height: 1.65;
    }
    p {
        font-size: 13px;
        color: var(--muted);
        line-height: 1.8;
        overflow-wrap: anywhere;
    }
    .op-header,
    .op-row,
    footer {
        display: flex;
        align-items: center;
        justify-content: space-between;
        flex-wrap: wrap;
        gap: 12px;
    }
    .op-header {
        border-bottom: 1px solid var(--line);
        padding-bottom: 18px;
        margin-bottom: 20px;
    }
    .op-header p {
        margin: 6px 0 0 13px;
    }
    .op-actions {
        display: flex;
        gap: 10px;
        align-items: center;
        flex-wrap: wrap;
    }
    .op-actions .el-button + .el-button {
        margin: 0;
    }
    .op-actions .el-select {
        width: 230px;
        max-width: 100%;
    }
    .op-block {
        margin-top: 22px;
        min-width: 0;
    }
    .op-block > h3,
    .op-block > .op-row {
        margin-bottom: 12px;
    }
    .op-metrics {
        display: grid;
        gap: 14px;
        grid-template-columns: repeat(auto-fit, minmax(min(180px, 100%), 1fr));
        margin-top: 16px;
    }
    .op-metric {
        padding: 16px 18px;
        border-radius: 6px;
        border: 1px solid var(--line);
        min-width: 0;
        display: grid;
        gap: 9px;
        align-content: start;
    }
    .op-metric > span {
        font-size: 13px;
        color: var(--muted);
    }
    .op-metric strong {
        font-size: 25px;
        font-weight: 600;
        letter-spacing: -0.4px;
        overflow-wrap: anywhere;
        line-height: 1.3;
        font-variant-numeric: tabular-nums;
    }
    .op-metric strong.warn,
    .warn {
        color: var(--el-color-danger);
    }
    .op-metric small,
    small {
        font-size: 12px;
        color: var(--muted);
        line-height: 1.7;
        overflow-wrap: anywhere;
    }
    .tinted {
        background: var(--faint);
        border-radius: 6px;
        padding: 15px 17px;
    }
    .op-empty {
        padding: 25px 4px;
        max-width: 760px;
    }
    .op-empty p,
    .op-empty pre {
        margin: 10px 0;
    }
    .op-split {
        display: grid;
        grid-template-columns: 1.4fr 1fr;
        gap: 24px;
    }
    .op-split > * {
        min-width: 0;
    }
    .op-list {
        border-top: 1px solid var(--line);
        margin-top: 10px;
    }
    .op-list > .op-row {
        padding: 12px 0;
        border-bottom: 1px solid var(--line);
    }
    .op-list > .op-row > span {
        overflow-wrap: anywhere;
        min-width: 0;
    }
    code,
    pre,
    .mono {
        font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
        overflow-wrap: anywhere;
        white-space: pre-wrap;
        line-height: 1.75;
        font-size: 13px;
    }
    code {
        color: var(--el-text-color-primary);
        background: var(--el-fill-color-light);
        padding: 2px 5px;
        border-radius: 3px;
    }
    pre {
        background: var(--faint);
        padding: 14px 16px;
        border: 1px solid var(--line);
        border-radius: 6px;
        max-width: 100%;
    }
    footer {
        margin-top: 24px;
        padding-top: 15px;
        border-top: 1px solid var(--line);
        color: var(--muted);
        font-size: 12px;
    }
    .el-alert + .el-alert {
        margin-top: 8px;
    }
    .el-table {
        font-variant-numeric: tabular-nums;
    }
    .el-alert__title {
        line-height: 1.6;
    }
    .op-text {
        overflow-wrap: anywhere;
    }
    .op-text-right {
        font-variant-numeric: tabular-nums;
        text-align: right;
    }
    @media (max-width: 1120px) {
        .small-tabs {
            display: inline-flex;
            width: 100%;
            .el-select__wrapper {
                width: 100%;
                min-height: 40px;
            }
        }
        .wide-tabs {
            display: none;
        }
        .op-split {
            grid-template-columns: 1fr;
            gap: 0;
        }
    }
    @media (max-width: 720px) {
        .op-metrics {
            grid-template-columns: repeat(2, minmax(0, 1fr));
            gap: 9px;
        }
        .op-metric {
            padding: 12px;
            gap: 6px;
        }
        .op-metric strong {
            font-size: 20px;
        }
        .surface {
            padding: 14px;
        }
        .op-header {
            margin-bottom: 12px;
            padding-bottom: 12px;
            gap: 10px;
        }
        .op-header p {
            margin-left: 0;
        }
        .op-header .op-actions {
            gap: 6px;
        }
        .op-header .el-radio-button__inner {
            padding: 8px;
        }
        .op-actions .el-select {
            width: 100%;
        }
    }
}
</style>
