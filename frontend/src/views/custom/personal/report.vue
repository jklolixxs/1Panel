<template>
    <div>
        <el-alert
            v-for="warning in report.warnings"
            :key="warning"
            :title="warning"
            type="warning"
            :closable="false"
            show-icon
        />
        <template v-if="section === 'mobile'">
            <div class="op-row">
                <span class="op-actions">
                    <el-tag type="success">本机在线</el-tag>
                    <strong>{{ report.version }}</strong>
                </span>
                <small>已运行 {{ uptime(report.current.uptime) }}</small>
            </div>
            <div class="op-metrics">
                <div class="op-metric" v-for="v in resources" :key="v.name">
                    <span>{{ v.name }}</span>
                    <strong :class="{ warn: v.value >= 90 }">{{ pct(v.value) }}</strong>
                    <el-progress
                        :show-text="false"
                        :stroke-width="5"
                        :percentage="Math.min(100, Math.max(0, v.value))"
                        :color="v.value >= 90 ? 'var(--el-color-danger)' : 'var(--el-color-primary)'"
                    />
                    <small>{{ v.detail }}</small>
                </div>
                <div class="op-metric">
                    <span>运行中的应用</span>
                    <strong>{{ num(report.running) }} / {{ num(report.apps) }}</strong>
                    <small>网站 {{ traffic.sites.length }} 个</small>
                </div>
            </div>
            <div class="op-block">
                <div class="op-row">
                    <h3>需要关注</h3>
                    <small>最近 24 小时</small>
                </div>
                <div v-if="issues.length" class="op-list">
                    <div class="op-row" v-for="(issue, i) in issues" :key="i">
                        <span>{{ issue.label }}</span>
                        <el-button type="primary" link @click="router.push(issue.path)">
                            查看
                            <el-icon><ArrowRight /></el-icon>
                        </el-button>
                    </div>
                </div>
                <el-alert v-else title="当前记录中没有需要处理的异常" type="success" show-icon :closable="false" />
            </div>
            <div class="op-block">
                <h3>常用操作</h3>
                <div class="shortcuts">
                    <button v-for="item in shortcuts" :key="item.name" @click="router.push(item.path)">
                        <el-icon :size="19"><component :is="item.icon" /></el-icon>
                        <span>{{ item.name }}</span>
                    </button>
                </div>
            </div>
            <div class="op-block tinted">
                <h3>在手机上使用</h3>
                <p>
                    通过受信任的 HTTPS
                    地址打开面板，使用浏览器菜单中的“添加到主屏幕”。首次连接请从服务器终端核对证书指纹。登录过期后，从原安全入口重新登录。
                </p>
            </div>
        </template>
        <template v-else>
            <div class="op-row">
                <p>{{ time(traffic.start) }} 至 {{ time(traffic.end) }}</p>
                <el-button :icon="Download" type="primary" plain @click="download">导出 CSV</el-button>
            </div>
            <div class="op-metrics">
                <div class="op-metric">
                    <span>请求总数</span>
                    <strong>{{ num(traffic.requests) }}</strong>
                    <small>{{ traffic.sites.length }} 个站点 · {{ reporting }} 个有数据</small>
                </div>
                <div class="op-metric">
                    <span>响应流量</span>
                    <strong>{{ bytes(traffic.bytes) }}</strong>
                    <small>按访问日志中的响应字节统计</small>
                </div>
                <div class="op-metric">
                    <span>服务端错误率</span>
                    <strong :class="{ warn: traffic.codes[4] > 0 }">
                        {{ ratio(traffic.codes[4], traffic.requests) }}
                    </strong>
                    <small>{{ num(traffic.codes[4]) }} 次 5xx</small>
                </div>
                <div class="op-metric">
                    <span>慢请求 ≥ 1 秒</span>
                    <strong>{{ traffic.timed ? num(traffic.slow) : '—' }}</strong>
                    <small>
                        {{ traffic.timed ? '已记录耗时 ' + num(traffic.timed) + ' 次' : '没有可用的耗时字段' }}
                    </small>
                </div>
            </div>
            <div class="op-split">
                <div class="op-block">
                    <div class="op-row">
                        <h3>访问趋势</h3>
                        <small>每{{ days === 1 ? '小时' : ' 24 小时' }}请求数</small>
                    </div>
                    <div class="chart" v-if="traffic.requests">
                        <div class="plot">
                            <el-tooltip
                                v-for="(point, index) in traffic.trend"
                                :key="point.time"
                                placement="top"
                                :content="
                                    time(point.time) +
                                    ' 起 · ' +
                                    num(point.requests) +
                                    ' 次 · ' +
                                    num(point.codes[4]) +
                                    ' 次 5xx'
                                "
                            >
                                <button
                                    :aria-label="time(point.time) + ' 起 ' + point.requests + ' 次请求'"
                                    :style="{
                                        '--bar': (100 * point.requests) / peak + '%',
                                        '--errors': (100 * point.codes[4]) / peak + '%',
                                    }"
                                >
                                    <span v-if="index === peakIndex">{{ num(point.requests) }}</span>
                                </button>
                            </el-tooltip>
                        </div>
                        <div class="axis">
                            <span>{{ tick(traffic.start) }}</span>
                            <span>{{ tick((traffic.end + traffic.start) / 2) }}</span>
                            <span>{{ tick(traffic.end) }}</span>
                        </div>
                    </div>
                    <p class="tinted" v-else>所选时间内暂无可统计的访问。请检查站点是否开启了访问日志。</p>
                </div>
                <div class="op-block">
                    <h3>响应状态码</h3>
                    <div class="status-line" v-for="(n, i) in traffic.codes" :key="i">
                        <span>{{ i + 1 }}xx</span>
                        <div>
                            <i
                                :style="{
                                    background: colors[i],
                                    width: traffic.requests ? ratio(n, traffic.requests) : '0%',
                                }"
                            ></i>
                        </div>
                        <strong>{{ num(n) }}</strong>
                        <small>{{ ratio(n, traffic.requests) }}</small>
                    </div>
                </div>
            </div>
            <template v-if="section === 'reports'">
                <div class="op-split">
                    <div class="op-block">
                        <h3>主机资源</h3>
                        <el-table :data="resources" size="small">
                            <el-table-column prop="name" label="资源" min-width="108" />
                            <el-table-column label="当前" min-width="85">
                                <template #default="{ row }">{{ pct(row.value) }}</template>
                            </el-table-column>
                            <el-table-column label="均值" min-width="85">
                                <template #default="{ row }">{{ report.usage.samples ? pct(row.avg) : '—' }}</template>
                            </el-table-column>
                            <el-table-column label="峰值" min-width="85">
                                <template #default="{ row }">{{ report.usage.samples ? pct(row.peak) : '—' }}</template>
                            </el-table-column>
                        </el-table>
                        <p>
                            {{
                                report.usage.samples
                                    ? '主机监控样本 ' + num(report.usage.samples) + ' 条'
                                    : '暂无历史样本。可在「系统 → 监控」中启用主机监控。'
                            }}
                        </p>
                    </div>
                    <div class="op-block">
                        <h3>运维记录</h3>
                        <el-table :data="counts" size="small">
                            <el-table-column prop="title" label="项目" />
                            <el-table-column label="总数">
                                <template #default="{ row }">{{ num(row.value.total) }}</template>
                            </el-table-column>
                            <el-table-column label="失败">
                                <template #default="{ row }">
                                    <span :class="{ warn: row.value.failed > 0 }">{{ num(row.value.failed) }}</span>
                                </template>
                            </el-table-column>
                        </el-table>
                    </div>
                </div>
                <section class="op-block">
                    <div class="op-row">
                        <h3>运行概况</h3>
                        <el-button link type="primary" @click="router.push('/personal/monitor')">
                            查看网站明细
                        </el-button>
                    </div>
                    <p>
                        自用版 {{ report.version }} · {{ num(report.running) }} / {{ num(report.apps) }} 个应用运行中 ·
                        根分区剩余 {{ bytes(report.current.free) }}
                    </p>
                    <p v-for="n in report.integrity" :key="n.site">
                        {{ n.domain }} · 文件检查{{ n.problem ? '失败' : '发现 ' + n.changes + ' 项变化' }} ·
                        {{ time(n.last) }}
                    </p>
                </section>
            </template>
            <section v-else class="op-block">
                <div class="op-row">
                    <h3>站点明细</h3>
                    <el-input v-model="filter" placeholder="按域名筛选" style="max-width: 230px" clearable />
                </div>
                <el-table :data="filtered" empty-text="暂无匹配的网站" row-key="id">
                    <el-table-column label="域名" min-width="190">
                        <template #default="{ row }">
                            <div class="op-text">{{ row.domain }}</div>
                            <small>{{ row.missing || (row.last ? '最后访问 ' + time(row.last) : '暂无访问') }}</small>
                            <small class="warn" v-if="row.partial || row.skipped">
                                {{ row.partial ? '仅读取部分日志 ' : ''
                                }}{{ row.skipped ? '跳过 ' + num(row.skipped) + ' 行' : '' }}
                            </small>
                        </template>
                    </el-table-column>
                    <el-table-column label="请求" min-width="86" sortable prop="requests">
                        <template #default="{ row }">
                            {{ row.missing && !row.requests ? '—' : num(row.requests) }}
                        </template>
                    </el-table-column>
                    <el-table-column label="响应流量" min-width="108" sortable prop="bytes">
                        <template #default="{ row }">
                            {{ row.missing && !row.requests ? '—' : bytes(row.bytes) }}
                        </template>
                    </el-table-column>
                    <el-table-column label="4xx / 5xx" min-width="100">
                        <template #default="{ row }">
                            {{ row.missing && !row.requests ? '—' : row.codes[3] + ' / ' + row.codes[4] }}
                        </template>
                    </el-table-column>
                    <el-table-column label="慢请求" min-width="80">
                        <template #default="{ row }">{{ row.timed ? row.slow : '—' }}</template>
                    </el-table-column>
                    <el-table-column label="本机探测" min-width="165">
                        <template #default="{ row }">
                            <template
                                v-if="
                                    row.status === 'Running' &&
                                    row.protocol === 'HTTP' &&
                                    row.port &&
                                    ['static', 'proxy'].includes(row.type)
                                "
                            >
                                <el-button type="primary" link :loading="testing === row.id" @click="test(row.id)">
                                    检查
                                </el-button>
                                <small v-if="results[row.id]">
                                    {{ results[row.id].code || '无响应' }} · {{ results[row.id].ms }} ms
                                </small>
                            </template>
                            <small v-else>{{ row.status === 'Running' ? '不适用' : '未运行' }}</small>
                        </template>
                    </el-table-column>
                </el-table>
                <p>探测仅对本机已登记的 HTTP 虚拟主机发送 HEAD 请求，不跟随跳转。</p>
            </section>
            <section class="op-block">
                <div class="op-row">
                    <h3>证书到期</h3>
                    <el-button link type="primary" @click="router.push('/websites/ssl')">管理网站证书</el-button>
                </div>
                <div class="op-list">
                    <div class="op-row" v-for="(c, i) in certificates" :key="i">
                        <span>{{ c.domain }}</span>
                        <div class="op-actions">
                            <small>{{ time(c.expires) }}</small>
                            <el-tag :type="c.expires - Date.now() < 30 * 86400000 ? 'warning' : 'success'">
                                {{ left(c.expires) }}
                            </el-tag>
                        </div>
                    </div>
                </div>
            </section>
            <p class="op-block">
                仅统计当前 access.log，每站最多 8 MiB，每次合计最多 48
                MiB。已轮转、未记录或格式不匹配的数据不计入。未采集的数据用“—”表示。
            </p>
        </template>
    </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRouter } from 'vue-router';
import { Download, Connection, Monitor, DataAnalysis, Files, ArrowRight, Lock, SetUp } from '@element-plus/icons-vue';
import {
    bytes,
    time,
    num,
    pct,
    left,
    uptime,
    probe,
    exportCSV,
    type Section,
    type Report,
    type Services,
    type Probe,
} from './api';

const props = defineProps<{ report: Report; section: Section; days: number; services?: Services }>();
const router = useRouter();
const traffic = computed(() => props.report.traffic);
const reporting = computed(() => traffic.value.sites.filter((s) => s.requests > 0).length);
const filter = ref('');
const filtered = computed(() =>
    traffic.value.sites.filter((s) => s.domain.toLowerCase().includes(filter.value.trim().toLowerCase())),
);
const resources = computed(() => {
    const r = props.report;
    return [
        { name: 'CPU', value: r.current.cpu, avg: r.usage.avgCpu, peak: r.usage.peakCpu, detail: '即时使用率' },
        {
            name: '内存',
            value: r.current.memory,
            avg: r.usage.avgMemory,
            peak: r.usage.peakMemory,
            detail: '即时使用率',
        },
        { name: '根分区', value: r.current.disk, avg: -1, peak: -1, detail: '剩余 ' + bytes(r.current.free) },
    ];
});
const counts = computed(() => [
    { title: '面板登录', value: props.report.accounts },
    { title: '管理操作', value: props.report.operations },
    { title: '任务', value: props.report.tasks },
    { title: '备份记录', value: props.report.backups },
]);
const certificates = computed(() =>
    [{ domain: '面板 HTTPS', expires: props.report.panelExpiry }, ...props.report.certificates].sort(
        (a, b) => a.expires - b.expires,
    ),
);
const shortcuts = [
    { name: '网站监控', path: '/personal/monitor', icon: Monitor },
    { name: '运维报表', path: '/personal/reports', icon: DataAnalysis },
    { name: 'Xray 联动', path: '/websites/xray', icon: Connection },
    { name: '后端管理', path: '/personal/availability', icon: SetUp },
    { name: '文件检查', path: '/personal/integrity', icon: Files },
    { name: '网站证书', path: '/websites/ssl', icon: Lock },
];
const issues = computed(() => {
    const list: { label: string; path: string }[] = [];
    for (const c of certificates.value)
        if (c.expires && c.expires - Date.now() <= 30 * 86400000)
            list.push({
                label: c.domain + ' · 证书' + (c.expires < Date.now() ? '已过期' : '剩余 ' + left(c.expires)),
                path: c.domain === '面板 HTTPS' ? '/settings/safe' : '/websites/ssl',
            });
    for (const r of resources.value)
        if (r.value >= 90) list.push({ label: r.name + ' 使用率 ' + pct(r.value), path: '/personal/reports' });
    for (const c of counts.value)
        if (c.value.failed > 0)
            list.push({ label: c.title + '失败 ' + c.value.failed + ' 次', path: '/personal/reports' });
    for (const i of props.report.integrity)
        if (i.problem || i.changes || Date.now() - i.last > 35 * 60000)
            list.push({
                label:
                    i.domain +
                    (i.problem ? ' · 未完成检查' : i.changes ? ' · ' + i.changes + ' 项文件变化' : ' · 检查结果已过期'),
                path: '/personal/integrity',
            });
    for (const g of props.services?.data?.gateways || [])
        if (g.nodes.some((n) => !n.healthy && !n.drained))
            list.push({ label: g.domain + ' · 存在不可用的后端', path: '/personal/availability' });
    if (traffic.value.codes[4] > 0)
        list.push({ label: num(traffic.value.codes[4]) + ' 次网站 5xx 响应', path: '/personal/monitor' });
    return list;
});
const peak = computed(() => Math.max(1, ...traffic.value.trend.map((p) => p.requests)));
const peakIndex = computed(() => traffic.value.trend.findIndex((p) => p.requests === peak.value));
const colors = ['#8395ad', '#109b7a', '#3478ef', '#dd8c20', '#dc4b51'];
const ratio = (value: number, total: number) => (total ? pct((value / total) * 100) : '—');
const tick = (ms: number) =>
    props.days === 1
        ? new Date(ms).toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit', hour12: false })
        : new Date(ms).toLocaleDateString('zh-CN', { month: 'numeric', day: 'numeric' });
const testing = ref(0);
const results = ref<Record<number, Probe>>({});
const test = async (id: number) => {
    testing.value = id;
    try {
        results.value[id] = (await probe(id)).data;
    } finally {
        testing.value = 0;
    }
};
function download() {
    const t = traffic.value;
    const rows: (string | number)[][] = [
        ['统计开始', '统计结束', '面板版本'],
        [time(t.start), time(t.end), props.report.version],
        [],
        [
            '站点',
            '请求',
            '字节',
            '1xx',
            '2xx',
            '3xx',
            '4xx',
            '5xx',
            '慢请求',
            '计时请求',
            '跳过行数',
            '仅读取部分',
            '备注',
        ],
        ...t.sites.map((s) => [
            s.domain,
            s.requests,
            s.bytes,
            ...s.codes,
            s.slow,
            s.timed,
            s.skipped,
            s.partial ? '是' : '否',
            s.missing || '',
        ]),
        [],
        ['起始时间', '请求', '字节', '1xx', '2xx', '3xx', '4xx', '5xx'],
        ...t.trend.map((p) => [time(p.time), p.requests, p.bytes, ...p.codes]),
        [],
        ['证书', '到期时间'],
        ...certificates.value.map((c) => [c.domain, time(c.expires)]),
    ];
    if (props.section === 'reports') {
        rows.push(
            [],
            ['资源', '当前', '均值', '峰值'],
            ...resources.value.map((v) => [
                v.name,
                pct(v.value),
                props.report.usage.samples ? pct(v.avg) : '—',
                props.report.usage.samples ? pct(v.peak) : '—',
            ]),
            [],
            ['记录', '总数', '失败'],
            ...counts.value.map((c) => [c.title, c.value.total, c.value.failed]),
            [],
            ['文件检查', '检查时间', '变化数量'],
            ...props.report.integrity.map((i) => [i.domain, time(i.last), i.problem ? '检查失败' : i.changes]),
        );
    }
    exportCSV(
        (props.section === 'reports' ? '运维报表' : '网站监控') +
            '-' +
            props.days +
            '天-' +
            new Date().toISOString().slice(0, 10),
        rows,
    );
}
</script>

<style scoped lang="scss">
.shortcuts {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(138px, 1fr));
    gap: 10px;
}
.shortcuts button {
    display: flex;
    align-items: center;
    justify-content: flex-start;
    gap: 10px;
    border: 1px solid var(--line);
    color: var(--el-text-color-primary);
    border-radius: 6px;
    padding: 15px;
    cursor: pointer;
    background: transparent;
}
.shortcuts button:hover {
    background: var(--faint);
    border-color: var(--accent);
}
.shortcuts .el-icon {
    color: var(--accent);
}
.status-line {
    display: grid;
    grid-template-columns: 38px 1fr minmax(44px, auto) 58px;
    align-items: center;
    gap: 12px;
    font-size: 13px;
    height: 31px;
    font-variant-numeric: tabular-nums;
}
.status-line > div {
    height: 7px;
    background: var(--el-fill-color-light);
    border-radius: 4px;
    overflow: hidden;
}
.status-line i {
    display: block;
    height: 100%;
    border-radius: 4px;
}
.status-line small,
.status-line strong {
    text-align: right;
}
.chart {
    padding-top: 23px;
}
.plot {
    position: relative;
    display: flex;
    align-items: stretch;
    gap: 1.2%;
    height: 112px;
    border-bottom: 1px solid var(--line);
    background: repeating-linear-gradient(
        to bottom,
        var(--line) 0px,
        var(--line) 1px,
        transparent 1px,
        transparent 25%
    );
}
.plot button {
    flex: 1;
    min-width: 0;
    position: relative;
    background: transparent;
    border: 0;
    cursor: crosshair;
}
.plot button:hover {
    background: var(--el-fill-color-light);
}
.plot button:before,
.plot button:after {
    content: '';
    position: absolute;
    bottom: 0;
    left: 8%;
    width: 84%;
    height: var(--bar);
    background: var(--accent);
    border-radius: 3px 3px 0 0;
}
.plot button:after {
    height: var(--errors);
    background: #dc4b51;
}
.plot button span {
    position: absolute;
    left: 50%;
    transform: translateX(-50%);
    top: -19px;
    font-size: 12px;
    color: var(--muted);
}
.axis {
    display: flex;
    justify-content: space-between;
    margin-top: 8px;
    font-size: 12px;
    color: var(--muted);
}
@media (max-width: 720px) {
    .shortcuts {
        grid-template-columns: 1fr 1fr;
    }
    .plot button span {
        display: none;
    }
}
</style>
