<template>
    <div class="gateway">
        <el-alert v-if="page.recovery" type="error" title="上次变更中断，已暂停新的写入" :closable="false" show-icon>
            <el-button type="danger" link @click="recover" :loading="busy">核对并恢复最近已提交的版本</el-button>
        </el-alert>
        <div v-if="active" class="buttons active">
            <el-tag :type="page.linkWarning ? 'warning' : 'success'">
                {{
                    active.prepared ? '回落已准备' : active.handoff ? '交接中' : page.linkWarning ? '待核对' : '已应用'
                }}
            </el-tag>
            <strong>TCP {{ active.mapping.frontPort }} → OpenResty {{ active.mapping.webPort }}</strong>
            <span class="hint">
                {{ previous.length }} 个域名{{ active.applied ? ' · ' + time(active.applied) : '' }}
            </span>
            <el-button
                v-if="!active.prepared && !active.handoff && active.hosts?.length"
                type="primary"
                link
                :disabled="busy"
                @click="verify"
            >
                核对本机 443
            </el-button>
            <el-button type="danger" link :disabled="busy || page.recovery" @click="remove">
                {{ active.prepared ? '取消准备' : active.handoff ? '确认原站已恢复并清理' : '解除整组联动' }}
            </el-button>
        </div>
        <template v-if="page.active?.verified">
            <p class="hint">上次本机入口检查 {{ time(page.active.verified) }} · 未核对公网 DNS 和外部可达性</p>
            <div class="buttons active">
                <el-tag
                    v-for="item in page.active.checks"
                    :key="item.domain"
                    :type="item.error ? 'warning' : 'success'"
                >
                    {{ item.domain }} · {{ item.error || 'HTTP ' + item.status }}
                </el-tag>
            </div>
        </template>
        <el-alert v-if="page.linkWarning" type="warning" :closable="false" :title="page.linkWarning" show-icon />
        <el-alert
            v-if="active?.vision"
            type="info"
            :closable="false"
            title="已读取旧版联动。请核对入口、来源和节点，确认应用前将保留原配置。"
        />
        <div class="wizard-steps">
            <el-steps :active="step" finish-status="finish" align-center aria-label="OpenResty 联动步骤">
                <el-step
                    v-for="(title, index) in stepTitles"
                    :key="title"
                    :title="title"
                    :aria-current="index === step ? 'step' : undefined"
                />
            </el-steps>
            <p class="compact-step" aria-live="polite">
                第 {{ step + 1 }}/{{ stepTitles.length }} 步 · {{ stepTitles[step] }}
            </p>
        </div>
        <section v-show="step === 0" class="wizard-panel" aria-label="入口与容器">
            <div class="heading-row">
                <h3>REALITY 入口</h3>
                <el-button v-if="!entries.length" type="primary" link @click="$emit('generate')">
                    去生成 REALITY
                </el-button>
            </div>
            <p v-if="!page.workspace" class="hint">
                可以先查看网站。预览和启用联动前，请
                <el-button type="primary" link @click="$emit('files')">关联 Xray 容器</el-button>
                。
            </p>
            <el-form label-position="top" :disabled="busy" @submit.prevent>
                <div class="pair">
                    <el-form-item label="Xray 入站 · TCP 443">
                        <el-select v-model="entryKey" placeholder="选择已配置的 REALITY 入口" filterable>
                            <el-option
                                v-for="n in entries"
                                :key="refKey(n)"
                                :value="refKey(n)"
                                :label="n.file === '@draft' ? '草稿 · ' + n.tag : n.file + ' · ' + n.tag"
                            />
                        </el-select>
                        <span v-if="entry" class="hint wrap">
                            {{ entry.names?.join('、') }} →
                            <code>127.0.0.1:{{ entry.webPort }}</code>
                        </span>
                        <span v-else-if="page.workspace" class="hint">
                            需配置对外监听 TCP 443 的 REALITY，回落到本机高端口。
                        </span>
                    </el-form-item>
                    <el-form-item label="OpenResty 容器">
                        <el-select v-model="webID" placeholder="选择使用 host 网络的容器" @change="selectWeb">
                            <el-option
                                v-for="c in web"
                                :key="c.id"
                                :value="c.id"
                                :label="c.name + ' · ' + c.network + ' · ' + stateName(c.state)"
                                :disabled="!usable(c)"
                            />
                        </el-select>
                        <span v-if="!web.length" class="hint">未检测到本机 OpenResty，网站清单仍可查看。</span>
                        <el-button v-else-if="webID" link type="primary" @click="advanced = !advanced">
                            {{ advanced ? '收起配置目录' : '查看配置目录' }}
                        </el-button>
                    </el-form-item>
                </div>
                <el-form-item v-show="advanced" label="容器内 conf.d 路径">
                    <el-input
                        v-model.trim="confDir"
                        class="xray-mono"
                        placeholder="/usr/local/openresty/nginx/conf/conf.d"
                    />
                    <div class="buttons">
                        <el-button
                            v-for="m in mounts"
                            :key="m.destination"
                            link
                            type="primary"
                            @click="confDir = m.destination"
                        >
                            <code>{{ m.destination }}</code>
                        </el-button>
                    </div>
                </el-form-item>
            </el-form>
        </section>
        <section v-show="step === 1" class="wizard-panel" aria-label="站点与域名映射">
            <div class="heading-row">
                <h3>
                    网站
                    <span class="hint">共 {{ rows.length }} 个 · {{ aliases.length }} 个域名</span>
                </h3>
                <div class="buttons">
                    <router-link to="/websites">管理网站</router-link>
                    <router-link to="/websites/ssl">管理证书</router-link>
                    <el-button :loading="refreshing" link type="primary" @click="refresh">刷新列表</el-button>
                </div>
            </div>
            <el-alert
                v-if="inventoryError"
                type="warning"
                show-icon
                :closable="false"
                title="网站清单读取失败，保留上次结果并暂停应用。请检查 Agent 并刷新。"
            />
            <div class="buttons filters">
                <el-input v-model="search" clearable placeholder="搜索网站或域名" aria-label="搜索网站或域名" />
                <el-select v-model="filter" aria-label="联动状态">
                    <el-option
                        v-for="label in ['全部状态', '可联动', '已联动', '部分联动', '待处理', '已停止']"
                        :key="label"
                        :label="label"
                        :value="label"
                    />
                </el-select>
                <el-button :disabled="!available.length" @click="available.forEach((a) => toggle(a, true))">
                    选中可用域名
                </el-button>
                <el-button :disabled="!chosen.length" @click="chosen = []">清空选择</el-button>
                <span v-if="lastUpdate" class="hint">更新于 {{ time(lastUpdate) }}</span>
            </div>
            <el-table :data="visibleRows" row-key="id" empty-text="没有匹配的网站，可在网站板块添加站点">
                <el-table-column type="expand" width="42">
                    <template #default="{ row }">
                        <div v-for="a in row.aliases" :key="a.domain" class="buttons alias">
                            <el-checkbox
                                :model-value="!!selected(a)"
                                :disabled="!!a.reason && !selected(a)"
                                @change="toggle(a, !!$event)"
                            >
                                {{ a.domain }}
                            </el-checkbox>
                            <span class="hint">{{ a.ports.join(' / ') }}</span>
                            <span v-if="a.reason" class="warn">{{ a.reason }}</span>
                            <span v-else class="hint">
                                {{ a.certs[0].id === row.certID ? '网站绑定证书' : '推荐证书（覆盖域名且有效期最长）' }}
                                {{ a.certs[0].domain }} · 到期 {{ date(a.certs[0].until) }}
                            </span>
                        </div>
                        <p v-if="!row.aliases.length" class="hint alias">没有独立域名绑定</p>
                    </template>
                </el-table-column>
                <el-table-column label="网站 / 域名" min-width="215">
                    <template #default="{ row }">
                        <div class="site-name">
                            <el-checkbox
                                :model-value="allSelected(row)"
                                :indeterminate="someSelected(row) && !allSelected(row)"
                                :disabled="!row.aliases.some((a) => !a.reason) && !someSelected(row)"
                                @change="toggleSite(row, !!$event)"
                            >
                                {{ row.primaryDomain }}
                            </el-checkbox>
                            <el-tag v-if="changed.has(row.id)" size="small" type="warning">有变化</el-tag>
                            <el-tag v-if="row.aliases.length > 1" size="small" type="info">
                                {{ row.aliases.length }} 个域名
                            </el-tag>
                        </div>
                    </template>
                </el-table-column>
                <el-table-column label="类型" min-width="102">
                    <template #default="{ row }">{{ siteTypes[row.type] || row.type }}</template>
                </el-table-column>
                <el-table-column label="网站状态" min-width="110">
                    <template #default="{ row }">
                        {{ row.status === 'Running' ? row.protocol + ' · 运行中' : '已停止' }}
                    </template>
                </el-table-column>
                <el-table-column label="证书覆盖" min-width="98">
                    <template #default="{ row }">
                        {{ row.aliases.filter((a) => a.certs.length).length }} / {{ row.aliases.length }}
                    </template>
                </el-table-column>
                <el-table-column label="联动状态" min-width="160">
                    <template #default="{ row }">
                        <el-tag
                            :type="status(row) === '已联动' ? 'success' : status(row) === '待处理' ? 'warning' : 'info'"
                        >
                            {{ status(row) }}
                        </el-tag>
                        <div v-if="reason(row)" class="hint">{{ reason(row) }}</div>
                    </template>
                </el-table-column>
            </el-table>
            <div class="heading-row">
                <h3>
                    已选域名
                    <span class="hint">{{ chosen.length }} 个</span>
                </h3>
                <el-button link type="primary" @click="addBuiltin">添加内置页</el-button>
            </div>
            <p class="hint" v-if="!chosen.length">
                勾选网站或展开单选域名。可选节点留空时，只提供网站与 REALITY 服务。
            </p>
            <p class="hint" v-if="presetWeb">可在匹配域名的「Web 后端」中选择新节点 {{ presetWeb.tag }}。</p>
            <div v-for="(b, i) in chosen" :key="i" class="mapping">
                <div class="buttons">
                    <strong class="wrap">{{ b.websiteID ? b.domain : '内置页面' }}</strong>
                    <span v-if="entry?.names?.includes(b.domain)" class="hint">REALITY 服务名</span>
                    <el-button type="danger" link @click="chosen.splice(i, 1)">移除</el-button>
                </div>
                <el-form label-position="top" :disabled="busy" class="mapping-form">
                    <el-form-item v-if="b.websiteID" label="网站来源">
                        <el-select v-model="b.siteID" placeholder="选择来源端口">
                            <el-option v-for="s in aliasOf(b)?.options" :key="s.id" :value="s.id" :label="s.label" />
                        </el-select>
                    </el-form-item>
                    <el-form-item v-else label="域名">
                        <el-input v-model.trim="b.domain" placeholder="site.example.com" @change="matchBuiltin(b)" />
                    </el-form-item>
                    <el-form-item label="业务证书">
                        <el-select v-model="b.certID" filterable placeholder="选择证书">
                            <el-option
                                v-for="c in certs(b)"
                                :key="c.id"
                                :value="c.id"
                                :label="c.domain + ' · ' + date(c.until) + ' · #' + c.id"
                            />
                        </el-select>
                    </el-form-item>
                    <el-form-item label="Web 后端（可选）">
                        <el-select
                            multiple
                            filterable
                            clearable
                            :model-value="b.routes.map(refKey)"
                            placeholder="仅网站"
                            @update:model-value="setRoutes(b, $event)"
                        >
                            <el-option
                                v-for="n in candidates(b)"
                                :key="refKey(n)"
                                :label="(n.tag || n.file) + ' · ' + networkLabel(n.network) + ' ' + n.path"
                                :value="refKey(n)"
                            />
                        </el-select>
                    </el-form-item>
                </el-form>
                <div class="warn" v-if="issue(b)">{{ issue(b) }}</div>
            </div>
        </section>
        <section v-show="step === 2" class="wizard-panel" aria-label="预览与本机回落准备">
            <div class="heading-row"><h3>预览与本机回落</h3></div>
            <el-alert
                v-if="affected.length"
                :closable="false"
                type="warning"
                show-icon
                :title="'以下站点仍配置了 443。' + affected.join('、')"
            />
            <div class="buttons preview-tools">
                <el-button type="primary" :loading="busy" :disabled="!!blocked" @click="preview">预览联动</el-button>
                <el-button v-if="result?.preview.canPrepare" :disabled="!!blocked" :loading="busy" @click="prepare">
                    准备并验证本机回落
                </el-button>
                <span class="hint wrap">{{ blocked || '预览配置与受影响站点。' }}</span>
            </div>
            <template v-if="result">
                <strong>
                    TCP 443 → OpenResty {{ result.preview.mapping.webPort }} ·
                    {{ result.preview.hosts?.length || 0 }} 个域名
                </strong>
                <p v-for="v in result.preview.hosts" :key="v.domain" class="wrap hint">
                    {{ v.domain }} → {{ v.origin ? (v.https ? 'HTTPS ' : 'HTTP ') + v.origin : '内置页面' }} · 证书到期
                    {{ date(v.until) }}
                    <span v-for="r in v.routes" :key="refKey(r)">
                        ·
                        <code>{{ r.path }}</code>
                        → {{ r.tag || r.file }}（{{ r.port }}）
                    </span>
                </p>
                <el-alert
                    v-if="removed.length"
                    type="warning"
                    show-icon
                    :title="'将解除以下域名的联动。' + removed.join('、')"
                    :closable="false"
                />
                <el-alert
                    v-if="result.preview.affected?.length"
                    type="warning"
                    show-icon
                    :closable="false"
                    :title="'需要交接的 443 域名。' + result.preview.affected.join('、')"
                />
                <el-alert
                    v-if="unselected.length"
                    type="error"
                    show-icon
                    :closable="false"
                    :title="'未勾选且仍然使用 443。' + unselected.join('、')"
                />
                <el-alert
                    v-for="w in result.preview.warnings"
                    :key="w"
                    :title="w"
                    type="warning"
                    :closable="false"
                    show-icon
                />
                <el-alert
                    v-if="result.preview.conflict"
                    :title="result.preview.conflict"
                    type="error"
                    show-icon
                    :closable="false"
                />
                <p class="hint wrap">
                    <code>{{ result.preview.hostDir }}/1panel-xray-link.conf</code>
                    · 专用证书副本会随续签更新。
                </p>
                <pre tabindex="0">{{ result.preview.config }}</pre>
            </template>
        </section>
        <section v-show="step === 3" class="wizard-panel" aria-label="443 交接与应用">
            <div class="heading-row"><h3>443 交接、应用与核对</h3></div>
            <ol class="handoff-guide">
                <li>核对受影响站点并释放原站对 TCP 443 的监听，保留已验证的本机回落端口。</li>
                <li v-if="entry?.file === '@draft' || active?.prepared">
                    在配置生成页保存同一份入口草稿，并在检测状态确认 Xray 已加载并监听 TCP
                    443。回到第一步选择已加载的入站。
                </li>
                <li>获取最新预览，确认应用并重载 OpenResty。</li>
                <li>核对本机 443 的逐域名响应。</li>
            </ol>
            <el-alert v-if="handoffBlock" :title="handoffBlock" type="warning" :closable="false" show-icon>
                <el-button
                    v-if="handoffBlock.includes('443') || unselected.length"
                    type="primary"
                    link
                    :disabled="busy"
                    @click="step = 1"
                >
                    返回第 2 步处理
                </el-button>
            </el-alert>
            <p v-if="!result" class="hint">请从上一步取得最新预览。</p>
            <p v-if="page.active?.verified" class="hint">上次检查 {{ time(page.active.verified) }}</p>
            <p v-for="item in page.active?.checks || []" :key="item.domain" class="hint wrap">
                {{ item.domain }} / {{ item.error || 'HTTP ' + item.status }}
            </p>
        </section>
        <div class="footer">
            <el-button :disabled="step === 0 || busy" @click="step--">上一步</el-button>
            <el-button v-if="step < 3" :type="step < 2 ? 'primary' : 'default'" :disabled="busy" @click="step++">
                下一步
            </el-button>
            <el-button
                v-else
                type="primary"
                :loading="busy"
                :disabled="!result || !!handoffBlock || !!blocked || entry?.file === '@draft'"
                @click="apply"
            >
                确认应用并重载
            </el-button>
        </div>
    </div>
</template>
<script setup lang="ts">
import { computed, ref, watch, onBeforeUnmount } from 'vue';
import { MsgSuccess } from '@/utils/message';
import {
    confirm,
    post,
    stateName,
    time,
    networkLabel,
    type Page,
    type Draft,
    type Preview,
    type Removal,
    type HostBinding,
    type Inventory,
    type Container,
    type Inbound,
    type Link,
    type NodeRef,
} from './api';
import { activeDomains, refKey, groupSites, matches, siteKey, siteTypes, type Alias, type SiteRow } from './sites';

const props = defineProps<{ page: Page; preset?: NodeRef; draft?: Draft; visible: boolean }>();
const emit = defineEmits<{ reload: []; files: []; generate: [] }>();
const stepTitles = ['入口与容器', '站点与域名', '预览与回落', '443 交接与应用'];
const active = computed(() => props.page.active);
const busy = ref(false),
    refreshing = ref(false),
    advanced = ref(false);
const result = ref<Preview>();
const inventory = ref<Inventory>(props.page.inventory);
const changed = ref(new Set<number>());
const inventoryError = ref(props.page.inventoryError);
const lastUpdate = ref(inventoryError.value ? 0 : Date.now());
const search = ref(''),
    filter = ref('全部状态');
const previous = computed(() => activeDomains(active.value, inventory.value));
const unselected = computed(() =>
    (result.value?.preview.affected || []).filter((domain) => !chosen.value.some((item) => item.domain === domain)),
);
const handoffBlock = computed(
    () =>
        result.value?.preview.conflict ||
        (unselected.value.length ? '未勾选且仍然使用 443。' + unselected.value.join('、') : ''),
);
const nodes = computed(() => props.page.report?.nodes || []);
const entries = computed(() => {
    const found = nodes.value.filter((n) => n.role === 'entry');
    if (props.draft)
        found.unshift({
            file: '@draft',
            tag: props.draft.tag,
            webPort: props.draft.webPort,
            names: [props.draft.domain.toLowerCase()],
        } as Inbound);
    return found;
});
const backends = computed(() => nodes.value.filter((n) => n.role === 'web'));
const isPreset = (n: NodeRef) => props.preset && refKey(n) === refKey(props.preset);
const presetWeb = computed(() => backends.value.find(isPreset));
const step = ref(presetWeb.value ? 1 : active.value?.prepared || active.value?.handoff ? 3 : 0);
const preferred =
    entries.value.find((n) => n.file === '@draft' || isPreset(n)) ||
    entries.value.find((n) =>
        active.value?.vision
            ? n.file === active.value.vision
            : active.value?.entry && refKey(n) === refKey(active.value.entry),
    ) ||
    (entries.value.length === 1 ? entries.value[0] : undefined);
const entryKey = ref(preferred ? refKey(preferred) : '');
const entry = computed(() => entries.value.find((n) => refKey(n) === entryKey.value));
watch(entries, (available) => {
    if (!available.some((n) => refKey(n) === entryKey.value)) {
        const saved = available.find(isPreset);
        const replacement = saved || (available.length === 1 ? available[0] : undefined);
        entryKey.value = replacement ? refKey(replacement) : '';
    }
});
const web = computed(() => props.page.containers.filter((c) => c.kind === 'openresty'));
const usable = (c: Container) => c.state === 'running' && c.network === 'host';
const running = web.value.filter(usable);
const webID = ref(running.find((c) => c.id === active.value?.webID)?.id || (running.length === 1 ? running[0].id : ''));
const confDir = ref(active.value?.confDir || '');
const mounts = computed(
    () => web.value.find((c) => c.id === webID.value)?.mounts.filter((m) => m.destination.endsWith('/conf.d')) || [],
);
function selectWeb() {
    confDir.value = mounts.value[0]?.destination || '/usr/local/openresty/nginx/conf/conf.d';
    advanced.value = !mounts.value.length;
}
if (!confDir.value) selectWeb();
const rows = computed(() => groupSites(inventory.value));
const aliases = computed(() => rows.value.flatMap((r) => r.aliases));
const affected = computed(() => aliases.value.filter((a) => a.affected && a.reason !== '已停止').map((a) => a.domain));
const chosen = ref<HostBinding[]>(
    previous.value.map((b) => ({
        ...b,
        routes: b.routes.map((r) => {
            const matched = backends.value.filter((n) => n.file === r.file && (!r.tag || r.tag === n.tag));
            const node = matched.length === 1 ? matched[0] : undefined;
            return node ? { file: node.file, tag: node.tag } : r;
        }),
    })),
);
function presetRoutes(domain: string) {
    const node = presetWeb.value;
    return node && (!node.host || node.host === domain) ? [{ file: node.file, tag: node.tag }] : [];
}
for (const binding of chosen.value) {
    const additions = presetRoutes(binding.domain).filter(
        (route) => !binding.routes.some((r) => refKey(r) === refKey(route)),
    );
    binding.routes.push(...additions);
}
const selected = (a: Alias) => chosen.value.find((b) => siteKey(b) === siteKey(a));
const aliasOf = (b: HostBinding) => aliases.value.find((a) => siteKey(a) === siteKey(b));
const allSelected = (r: SiteRow) =>
    r.aliases.some((a) => !a.reason || selected(a)) && r.aliases.every((a) => a.reason || selected(a));
const someSelected = (r: SiteRow) => r.aliases.some(selected);
const date = (stamp: number) => new Date(stamp).toLocaleDateString('zh-CN');
function status(r: SiteRow) {
    if (r.status !== 'Running') return '已停止';
    if (!web.value.some(usable)) return '待处理';
    const count = r.aliases.filter((a) => previous.value.some((b) => siteKey(b) === siteKey(a))).length;
    if (count) return count === r.aliases.length ? '已联动' : '部分联动';
    return r.aliases.some((a) => !a.reason) ? '可联动' : '待处理';
}
function reason(r: SiteRow) {
    if (!r.aliases.length) return '无独立域名绑定';
    if (!web.value.some(usable)) return '需运行 host 网络的 OpenResty';
    return [...new Set(r.aliases.map((a) => a.reason).filter((v) => v && v !== '已停止'))].join('、');
}
const visibleRows = computed(() =>
    rows.value.filter(
        (r) =>
            (filter.value === '全部状态' || filter.value === status(r)) &&
            [r.primaryDomain, ...r.aliases.map((a) => a.domain)].some((d) =>
                d.toLowerCase().includes(search.value.trim().toLowerCase()),
            ),
    ),
);
const available = computed(() => visibleRows.value.flatMap((r) => r.aliases).filter((a) => !a.reason && !selected(a)));
function toggle(a: Alias, on: boolean) {
    if (!on) {
        chosen.value = chosen.value.filter((b) => siteKey(b) !== siteKey(a));
        return;
    }
    if (a.reason || selected(a)) return;
    chosen.value.push({
        domain: a.domain,
        websiteID: a.websiteID,
        certID: a.certs[0].id,
        siteID: a.options[0].id,
        routes: presetRoutes(a.domain),
    });
}
function toggleSite(r: SiteRow, on: boolean) {
    r.aliases.forEach((a) => toggle(a, on));
}
function certs(b: HostBinding) {
    return b.websiteID
        ? aliasOf(b)?.certs || []
        : (inventory.value.certificates || []).filter((c) => matches(c, b.domain));
}
function matchBuiltin(b: HostBinding) {
    b.domain = b.domain.toLowerCase();
    b.certID = certs(b)[0]?.id || 0;
    if (!b.routes.length) b.routes = presetRoutes(b.domain);
}
function addBuiltin() {
    const b: HostBinding = {
        domain: entry.value?.names?.find((n) => !chosen.value.some((v) => v.domain === n)) || '',
        certID: 0,
        websiteID: 0,
        siteID: 0,
        routes: [],
    };
    matchBuiltin(b);
    chosen.value.push(b);
}
const candidates = (b: HostBinding) => backends.value.filter((n) => !n.host || n.host === b.domain);
function setRoutes(b: HostBinding, keys: string[]) {
    b.routes = candidates(b)
        .filter((n) => keys.includes(refKey(n)))
        .map((n) => ({ file: n.file, tag: n.tag }));
}
function issue(b: HostBinding) {
    if (!b.domain) return '请填写域名';
    if (chosen.value.filter((a) => a.domain === b.domain).length > 1) return '域名已重复选择';
    if (b.websiteID) {
        const a = aliasOf(b);
        if (!a) return '原域名绑定已移除，请核对后移除此项';
        if (a.reason) return a.reason;
        if (!a.options.some((s) => s.id === b.siteID)) return '来源已变化，请重新选择';
    }
    if (!certs(b).some((c) => c.id === b.certID)) return '请选择覆盖该域名的有效证书';
    if (b.routes.some((ref) => !candidates(b).some((n) => refKey(n) === refKey(ref)))) return '后端已变化，请重新选择';
    return '';
}
const blocked = computed(() => {
    if (props.page.recovery) return '请先恢复上次中断的联动';
    if (!props.page.workspace) return '请先关联 Xray 容器';
    if (inventoryError.value) return '请先刷新网站清单';
    if (!entry.value) return '请先选择 REALITY 入口';
    if (!web.value.some((c) => c.id === webID.value && usable(c)) || !confDir.value)
        return '请选择 OpenResty 和配置目录';
    if (!chosen.value.length) return '至少选择一个网站域名或内置页面';
    if (chosen.value.some(issue)) return '请处理已选域名中的提示';
    if (!chosen.value.some((b) => entry.value.names?.includes(b.domain)))
        return '至少一个域名需匹配入口服务名 ' + (entry.value.names?.join('、') || '');
    return '';
});
const removed = computed(() =>
    previous.value.filter((b) => !chosen.value.some((v) => siteKey(v) === siteKey(b))).map((b) => b.domain),
);
function acceptInventory(current: Inventory) {
    const before = new Map(rows.value.map((row) => [row.id, JSON.stringify(row)]));
    for (const row of groupSites(current)) {
        if (before.get(row.id) !== JSON.stringify(row)) changed.value.add(row.id);
    }
    inventory.value = current;
    inventoryError.value = false;
    lastUpdate.value = Date.now();
}
watch(
    () => [props.page.inventory, props.page.inventoryError],
    () => {
        if (props.page.inventoryError) inventoryError.value = true;
        else acceptInventory(props.page.inventory);
    },
);
async function refresh() {
    if (refreshing.value || busy.value) return;
    refreshing.value = true;
    try {
        const current = await post<Inventory>('inventory', {});
        acceptInventory(current);
    } catch {
        inventoryError.value = true;
    } finally {
        refreshing.value = false;
    }
}
let timer: ReturnType<typeof setInterval>;
const onFocus = () => {
    if (props.visible && !document.hidden) refresh();
};
watch(
    () => props.visible,
    (visible) => {
        clearInterval(timer);
        if (visible) {
            onFocus();
            timer = setInterval(onFocus, 60000);
        }
    },
    { immediate: true },
);
document.addEventListener('visibilitychange', onFocus);
onBeforeUnmount(() => {
    clearInterval(timer);
    document.removeEventListener('visibilitychange', onFocus);
});
let pending: Link;
const inputStamp = computed(() =>
    JSON.stringify([
        props.page.workspace?.token,
        active.value?.revision,
        entry.value,
        webID.value,
        confDir.value,
        chosen.value,
        entry.value?.file === '@draft' ? props.draft?.content : '',
    ]),
);
watch(
    inputStamp,
    () => {
        result.value = undefined;
    },
    { flush: 'sync' },
);
async function preview() {
    if (blocked.value || busy.value || !entry.value || !props.page.workspace) return;
    busy.value = true;
    const snapshot = inputStamp.value;
    const { file, tag } = entry.value;
    pending = {
        token: props.page.workspace.token,
        entry: { file, tag },
        webID: webID.value,
        confDir: confDir.value,
        domains: JSON.parse(JSON.stringify(chosen.value)),
    };
    try {
        const next = await post<Preview>('preview', {
            link: pending,
            draft: file === '@draft' ? props.draft?.content || '' : '',
        });
        if (snapshot === inputStamp.value) result.value = next;
    } finally {
        busy.value = false;
    }
}
async function prepare() {
    if (busy.value || !result.value?.preview.canPrepare || !props.draft || blocked.value) return;
    const current = result.value;
    const draft = props.draft;
    if (
        !(await confirm(
            '准备本机回落',
            '将写入专用网站配置和证书副本，重载 OpenResty 并逐域名检查回环高端口。不会修改网站监听或保存 Xray 草稿。',
            '确认准备',
        ))
    )
        return;
    if (busy.value || result.value !== current || props.draft !== draft || blocked.value) return;
    busy.value = true;
    try {
        await post('prepare', { link: pending, draft: draft.content, revision: current.confirmation });
        MsgSuccess('本机回落检查通过。请安排 443 交接后保存同一份入口草稿。');
        result.value = undefined;
        step.value = 3;
        emit('reload');
    } finally {
        busy.value = false;
    }
}
async function verify() {
    if (!active.value || busy.value) return;
    busy.value = true;
    try {
        await post('verify', { revision: active.value.revision });
        emit('reload');
    } finally {
        busy.value = false;
    }
}
async function apply() {
    if (!result.value || busy.value || handoffBlock.value || blocked.value || entry.value?.file === '@draft') return;
    busy.value = true;
    try {
        await post('apply', { link: pending, revision: result.value.confirmation });
        MsgSuccess('已应用，OpenResty 回落证书检查通过。请核对 Xray 监听状态。');
        result.value = undefined;
        emit('reload');
    } finally {
        busy.value = false;
    }
}
async function recover() {
    if (
        busy.value ||
        !(await confirm('恢复联动', '将按最后提交的关联记录核对文件并重载 OpenResty。不会覆盖外部修改。', '确认恢复'))
    )
        return;
    busy.value = true;
    try {
        await post('recover', {});
        emit('reload');
    } finally {
        busy.value = false;
    }
}
async function remove() {
    if (!active.value || busy.value) return;
    busy.value = true;
    try {
        const review = await post<Removal>('reviewRemoval', {});
        const details = review.lines.join('；');
        const action = review.release ? '交还 443 预留' : '清理联动配置';
        if (review.conflict) {
            await confirm('暂时无法解除', review.conflict + ' ' + details, '知道了');
            return;
        }
        const warning = review.release
            ? '确认后允许网站使用 TCP 443，并保留本机回落。请恢复原站监听、核对证书和访问结果，再返回此处清理。'
            : '请核对原网站入口或替代方案已生效。清理会移除专用回落配置和证书副本，重载 OpenResty，保留原网站、证书库和节点文件。';
        if (!(await confirm(action, details + '。' + warning, review.release ? '确认交还' : '已核对，确认清理')))
            return;
        await post(review.release ? 'handoff' : 'remove', { revision: review.confirmation });
        MsgSuccess(review.release ? '已交还 443 预留，回落已保留' : '已解除联动');
        emit('reload');
    } finally {
        busy.value = false;
    }
}
</script>
<style scoped>
.gateway {
    max-width: 1440px;
    padding-top: 8px;
}
.wizard-steps {
    padding: 16px 0;
    border-bottom: 1px solid var(--el-border-color);
    margin-bottom: 16px;
}
.wizard-panel {
    min-width: 0;
}
.compact-step {
    display: none;
}
.site-name {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    column-gap: 8px;
}
.site-name .el-checkbox {
    margin-right: 0;
}
.handoff-guide {
    padding-inline-start: 22px;
    line-height: 1.7;
}
.preview-tools {
    margin: 14px 0;
}
.heading-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    flex-wrap: wrap;
    margin: 10px 0 16px;
}
.gateway h3 {
    margin: 0;
}
.filters,
.active {
    margin: 0 0 16px;
}
.filters .el-input {
    width: 210px;
}
.filters .el-select {
    width: 138px;
}
.alias {
    padding: 4px 42px;
}
.warn {
    color: var(--el-color-danger);
    font-size: 13px;
}
.mapping {
    border-top: 1px solid var(--el-border-color-lighter);
    padding: 14px 0;
}
.mapping-form {
    display: grid;
    grid-template-columns: minmax(120px, 1fr) minmax(200px, 1.4fr) minmax(210px, 1.6fr);
    gap: 12px;
    margin-top: 12px;
}
.mapping-form .el-form-item {
    margin-bottom: 4px;
    min-width: 0;
}
.footer {
    display: flex;
    flex-wrap: nowrap;
    gap: 10px;
    margin: 14px 0 24px;
}
.footer .el-button + .el-button {
    margin-left: 0;
}
a {
    font-size: 14px;
    color: var(--el-color-primary);
}
pre {
    font-size: 13px;
    line-height: 1.6;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    padding: 14px;
    background: var(--el-fill-color-lighter);
}
@media (max-width: 980px) {
    .mapping-form {
        grid-template-columns: 1fr;
        gap: 6px;
    }
    .alias {
        padding: 4px 14px;
    }
}
@media (width < 768px) {
    .wizard-steps :deep(.el-step__title) {
        display: none;
    }
    .compact-step {
        display: block;
        margin: 10px 0 0;
        text-align: center;
        font-weight: 600;
    }
}
</style>
