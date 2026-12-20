<template>
    <div v-loading="changing">
        <div v-if="!value.enabled" class="op-empty">
            <h3>本机尚未启用增强服务</h3>
            <p>在服务器终端执行以下命令。首次启动只提供本机管理接口，未配置的网站和节点不会接收流量。</p>
            <pre>sudo 1pctl personal enable</pre>
            <el-button type="primary" @click="emit('update')">重新检查</el-button>
        </div>
        <template v-else-if="value.data">
            <template v-if="section === 'nodes' || section === 'sync'">
                <div v-if="section === 'nodes'" class="op-row">
                    <div>
                        <h3>本机节点</h3>
                        <p>{{ value.data.listen || '未启用节点监听' }} · 证书到期 {{ time(value.data.expires) }}</p>
                    </div>
                    <span class="op-actions">
                        <el-tag :type="online === peers.length ? 'success' : 'warning'">
                            在线 {{ online }} / {{ peers.length }}
                        </el-tag>
                        <el-button :icon="CopyDocument" @click="copy(value.data.fingerprint)">复制本机指纹</el-button>
                    </span>
                </div>
                <div v-else class="tinted">
                    <h3>本机已发布 {{ value.data.exports }} 个静态资源</h3>
                    <p>只允许配置中授权的节点读取。拉取文件保存在独立目录，不会改动网站根目录。</p>
                </div>
                <section v-if="peers.length" class="op-block">
                    <div class="op-row">
                        <h3>已配对节点</h3>
                        <div class="op-actions">
                            <el-select v-model="group" aria-label="按分组筛选">
                                <el-option label="全部分组" value="" />
                                <el-option v-for="g in groups" :key="g" :label="g" :value="g" />
                            </el-select>
                        </div>
                    </div>
                    <el-table :data="visible" row-key="name" empty-text="没有匹配的节点">
                        <el-table-column label="节点" min-width="155">
                            <template #default="{ row }">
                                <strong>{{ row.name }}</strong>
                                · {{ row.group || '未分组' }}
                                <p>{{ row.address }}</p>
                            </template>
                        </el-table-column>
                        <el-table-column label="状态" min-width="125">
                            <template #default="{ row }">
                                <el-tag :type="row.health ? 'success' : 'warning'">
                                    {{ row.health ? '在线' : '无法连接' }}
                                </el-tag>
                                <p v-if="row.health">{{ uptime(row.health.uptime) }}</p>
                            </template>
                        </el-table-column>
                        <template v-if="section === 'nodes'">
                            <el-table-column label="1 分钟负载" min-width="108">
                                <template #default="{ row }">{{ row.health?.load?.toFixed(2) ?? '—' }}</template>
                            </el-table-column>
                            <el-table-column label="内存使用率" min-width="110">
                                <template #default="{ row }">
                                    {{ row.health?.memory ? pct((row.health.used / row.health.memory) * 100) : '—' }}
                                </template>
                            </el-table-column>
                            <el-table-column label="磁盘可用" min-width="112">
                                <template #default="{ row }">{{ row.health ? bytes(row.health.free) : '—' }}</template>
                            </el-table-column>
                            <el-table-column label="可用后端" min-width="96">
                                <template #default="{ row }">
                                    {{ row.health ? row.health.ready + ' / ' + row.health.total : '—' }}
                                </template>
                            </el-table-column>
                            <el-table-column label="节点身份" min-width="105">
                                <template #default="{ row }">
                                    <el-button type="primary" link @click="copy(row.fingerprint)">复制指纹</el-button>
                                </template>
                            </el-table-column>
                        </template>
                        <template v-else>
                            <el-table-column label="读取本机" min-width="112">
                                <template #default="{ row }">{{ row.share ? '允许' : '未授权' }}</template>
                            </el-table-column>
                            <el-table-column label="同步到本机" min-width="206">
                                <template #default="{ row }">
                                    <el-button
                                        type="primary"
                                        link
                                        :disabled="!row.health"
                                        @click="preview(row.name, false)"
                                    >
                                        预览差异
                                    </el-button>
                                    <el-button type="primary" link @click="preview(row.name, true)">预览回退</el-button>
                                </template>
                            </el-table-column>
                        </template>
                    </el-table>
                    <p v-if="online !== peers.length">
                        节点不可用时，请核对对端监听地址、双向配对的证书和系统时间。本机回退不依赖对端在线。
                    </p>
                </section>
                <section v-if="section === 'sync' && plan" class="op-block">
                    <div class="op-row">
                        <h3>{{ source }} · {{ reverting ? '回退到上一版' : '同步到本机' }}</h3>
                        <el-button type="primary" :disabled="!plan.changes.length" @click="pull">
                            {{ reverting ? '应用回退' : '应用同步' }}
                        </el-button>
                    </div>
                    <p>
                        {{ plan.count }} 个文件，合计 {{ bytes(plan.size) }}。本次有 {{ plan.changes.length }} 项差异。
                    </p>
                    <p class="mono">{{ plan.path }}</p>
                    <el-table :data="plan.changes" max-height="420" empty-text="两个版本内容一致">
                        <el-table-column prop="name" label="文件" min-width="200" />
                        <el-table-column label="变化">
                            <template #default="{ row }">{{ kinds[row.action] }}</template>
                        </el-table-column>
                        <el-table-column label="大小">
                            <template #default="{ row }">{{ bytes(row.size) }}</template>
                        </el-table-column>
                    </el-table>
                </section>
                <div class="op-block" v-if="!peers.length">
                    <h3>尚未配对节点</h3>
                    <p>两端分别通过可信终端交换公有证书，私钥始终留在本机。</p>
                </div>
                <el-collapse class="op-block" v-model="instructions">
                    <el-collapse-item name="setup" title="配对与发布步骤">
                        <p>
                            两台服务器分别运行
                            <code>sudo 1pctl personal id</code>
                            ，核对输出的 SHA-256 指纹。编辑各自的
                            <code>/etc/1panel/personal.json</code>
                            。填写本机专用网络 IP、对端地址和对端 certificate 字段，保留已有的 gateways。
                        </p>
                        <pre>{{ peerExample }}</pre>
                        <p>
                            保存后运行
                            <code>sudo 1pctl personal reload</code>
                            。将节点端口限制为已配对地址。将 share 设为 true 才会允许该节点读取本机已发布的资源。
                        </p>
                        <p>
                            在源节点将允许分发的静态文件放入
                            <code>/var/lib/1panel-export</code>
                            ，运行
                            <code>sudo 1pctl personal publish</code>
                            。使用
                            <code>sudo 1pctl personal unpublish</code>
                            撤回发布。每份快照最多 256 个文件、8 MiB，单个文件最多 2 MiB。
                        </p>
                    </el-collapse-item>
                </el-collapse>
            </template>
            <template v-else>
                <div v-if="!gateway" class="op-empty">
                    <h3>暂未配置本机代理</h3>
                    <p>只有转发至本机代理的 HTTP 请求才会经过防护和健康分流。已有 OpenResty 站点不受影响。</p>
                </div>
                <template v-if="gateway">
                    <div class="op-row">
                        <div class="op-actions">
                            <el-select v-model="domain" aria-label="选择站点">
                                <el-option v-for="g in gateways" :key="g.domain" :label="g.domain" :value="g.domain" />
                            </el-select>
                            <code>127.0.0.1:{{ gateway.port }}</code>
                        </div>
                        <el-tag
                            v-if="section === 'waf'"
                            :type="
                                gateway.mode === 'block' ? 'success' : gateway.mode === 'observe' ? 'primary' : 'info'
                            "
                        >
                            {{ modes[gateway.mode] }}
                        </el-tag>
                        <el-tag v-else :type="available >= 2 ? 'success' : 'warning'">
                            {{ available }} / {{ gateway.nodes.length }} 个后端可用
                        </el-tag>
                    </div>
                    <div class="op-metrics">
                        <div class="op-metric">
                            <span>收到请求</span>
                            <strong>{{ num(gateway.requests) }}</strong>
                            <small>本次服务启动后</small>
                        </div>
                        <template v-if="section === 'waf'">
                            <div class="op-metric">
                                <span>规则命中</span>
                                <strong>{{ num(gateway.hits) }}</strong>
                                <small>同一请求可能命中多条规则</small>
                            </div>
                            <div class="op-metric">
                                <span>未转发请求</span>
                                <strong>{{ num(gateway.rejected) }}</strong>
                                <small>包含规则拦截和请求限制</small>
                            </div>
                        </template>
                        <template v-else>
                            <div class="op-metric">
                                <span>可用后端</span>
                                <strong>{{ available }}</strong>
                                <small>健康路径 {{ gateway.health }}</small>
                            </div>
                            <div class="op-metric">
                                <span>转发失败</span>
                                <strong>{{ num(gateway.failures) }}</strong>
                                <small>不会自动重放失败的请求</small>
                            </div>
                        </template>
                    </div>
                    <template v-if="section === 'waf'">
                        <div class="op-block tinted">
                            <div class="op-row">
                                <h3>防护模式</h3>
                                <div class="op-actions">
                                    <el-select v-model="mode" aria-label="选择防护模式">
                                        <el-option
                                            v-for="(title, key) in modes"
                                            :key="key"
                                            :label="title"
                                            :value="key"
                                        />
                                    </el-select>
                                    <el-button type="primary" :disabled="mode === gateway.mode" @click="changeMode">
                                        应用模式
                                    </el-button>
                                </div>
                            </div>
                            <p>
                                观察模式记录命中，拦截模式会拒绝不符合规则的请求。请先检查正常业务流量，遇到误拦可切回观察模式。代理请求体上限为
                                8 MiB。
                            </p>
                        </div>
                        <div class="op-block">
                            <div class="op-row">
                                <h3>最近命中</h3>
                                <small>保留最近 30 条，不记录请求正文和凭据。</small>
                            </div>
                            <el-table :data="gateway.events" empty-text="本次运行尚无命中记录">
                                <el-table-column label="时间" min-width="170">
                                    <template #default="{ row }">{{ time(row.time) }}</template>
                                </el-table-column>
                                <el-table-column label="规则编号" min-width="110" prop="rule" />
                                <el-table-column label="当时模式" min-width="120">
                                    <template #default="{ row }">{{ modeName(row.mode) }}</template>
                                </el-table-column>
                            </el-table>
                        </div>
                    </template>
                    <template v-else>
                        <section class="op-block">
                            <div class="op-row">
                                <h3>后端实例</h3>
                                <small>上次检查 {{ time(gateway.checked) }}</small>
                            </div>
                            <el-table :data="gateway.nodes" row-key="port">
                                <el-table-column label="地址" min-width="164">
                                    <template #default="{ row }">127.0.0.1:{{ row.port }}</template>
                                </el-table-column>
                                <el-table-column label="状态" min-width="100">
                                    <template #default="{ row }">
                                        <el-tag :type="row.drained ? 'info' : row.healthy ? 'success' : 'danger'">
                                            {{ row.drained ? '维护中' : row.healthy ? '健康' : '不可用' }}
                                        </el-tag>
                                    </template>
                                </el-table-column>
                                <el-table-column label="响应" min-width="90">
                                    <template #default="{ row }">{{ row.status || '无响应' }}</template>
                                </el-table-column>
                                <el-table-column label="延迟" min-width="90">
                                    <template #default="{ row }">{{ row.latency }} ms</template>
                                </el-table-column>
                                <el-table-column label="转发次数" prop="requests" min-width="98" />
                                <el-table-column label="操作" min-width="114">
                                    <template #default="{ row }">
                                        <el-button
                                            type="primary"
                                            link
                                            @click="toggle(row)"
                                            :disabled="!row.drained && row.healthy && available <= 1"
                                        >
                                            {{ row.drained ? '恢复接流' : '进入维护' }}
                                        </el-button>
                                    </template>
                                </el-table-column>
                            </el-table>
                            <p class="op-block">
                                仅向健康且不在维护中的实例分发新请求。所有实例不可用时返回 503。此功能适用于本机无状态
                                HTTP 应用，无法覆盖整台服务器宕机或数据库故障。
                            </p>
                        </section>
                    </template>
                </template>
                <el-collapse class="op-block" v-model="instructions">
                    <el-collapse-item name="setup" title="接入本地 HTTP 应用">
                        <p>
                            在服务器编辑
                            <code>/etc/1panel/personal.json</code>
                            ，保留已有的 listen 与 peers。以下示例将 18080 设为本机代理入口，18081 和 18082 为两个 HTTP
                            实例。
                        </p>
                        <pre>{{ gatewayExample }}</pre>
                        <p>
                            运行
                            <code>sudo 1pctl personal reload</code>
                            。健康路径须返回 2xx。先测试站点，再将指定域名的 OpenResty 反向代理目标设为
                            <code>http://127.0.0.1:18080</code>
                            并保留原始 Host。HTTPS 仍由站点终止。
                        </p>
                        <p>
                            不要将面板、Xray、节点管理端口或代理入口自身用作业务后端。若要撤销接入，先将站点切回原目标，再移除本机代理。
                        </p>
                    </el-collapse-item>
                </el-collapse>
            </template>
        </template>
    </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { ElMessageBox } from 'element-plus';
import { CopyDocument } from '@element-plus/icons-vue';
import { MsgSuccess, MsgError } from '@/utils/message';
import {
    num,
    time,
    bytes,
    uptime,
    pct,
    syncResources,
    changeService,
    type Services,
    type Peer,
    type Section,
    type SyncPlan,
    type Mode,
    type Backend,
    type Change,
} from './api';
const props = defineProps<{ value: Services; peers: Peer[]; section: Section }>();
const emit = defineEmits(['update']);
const online = computed(() => props.peers.filter((p) => p.health).length);
const group = ref('');
const groups = computed(() => Array.from(new Set(props.peers.map((p) => p.group || '未分组'))));
const visible = computed(() => props.peers.filter((p) => !group.value || (p.group || '未分组') === group.value));
const source = ref('');
const reverting = ref(false);
const plan = ref<SyncPlan>();
const changing = ref(false);
const domain = ref('');
const mode = ref<Mode>('observe');
const gateways = computed(() => props.value.data?.gateways || []);
const gateway = computed(() => gateways.value.find((g) => g.domain === domain.value) || gateways.value[0]);
const available = computed(() => gateway.value?.nodes.filter((n) => !n.drained && n.healthy).length || 0);
const modes: Record<Mode, string> = { observe: '仅观察', block: '拦截', off: '关闭规则检查' };
const modeName = (key: Mode) => modes[key];
const kinds: Record<string, string> = { add: '新增', replace: '替换', remove: '移除' };
const instructions = ref<string[]>([]);
watch(
    [() => props.section, () => props.value],
    () => {
        domain.value = gateway.value?.domain || '';
        mode.value = gateway.value?.mode || 'observe';
        plan.value = undefined;
        if (
            (!gateways.value.length && ['waf', 'availability'].includes(props.section)) ||
            (!props.peers.length && ['nodes', 'sync'].includes(props.section))
        )
            instructions.value = ['setup'];
    },
    { immediate: true },
);
watch(gateway, () => {
    mode.value = gateway.value?.mode || 'observe';
});
const gatewayExample = JSON.stringify(
    { gateways: [{ domain: 'app.example.com', port: 18080, backends: [18081, 18082], health: '/health' }] },
    null,
    2,
);
const peerExample = JSON.stringify(
    {
        listen: '10.0.0.1:19443',
        peers: [
            { name: 'node-b', group: '自用', address: '10.0.0.2:19443', certificate: '填写对端公有证书', share: false },
        ],
    },
    null,
    2,
);
async function copy(text: string) {
    try {
        await navigator.clipboard.writeText(text);
        MsgSuccess('指纹已复制');
    } catch {
        MsgError('浏览器不允许复制，请在终端运行 1pctl personal id');
    }
}
const confirm = (msg: string, title: string) =>
    ElMessageBox.confirm(msg, title, { type: 'warning', confirmButtonText: '确认' + title, cancelButtonText: '取消' })
        .then(() => true)
        .catch(() => false);
async function apply(req: Change) {
    changing.value = true;
    try {
        await changeService(req);
        MsgSuccess('已更新后端服务');
        emit('update');
    } finally {
        changing.value = false;
    }
}
async function changeMode() {
    const v = gateway.value;
    const next = mode.value;
    if (
        !v ||
        !(await confirm(v.domain + ' 将切换至「' + modes[next] + '」。修改只影响已经接入本机代理的流量。', '切换模式'))
    )
        return;
    await apply({ op: 'policy', name: v.domain, mode: next, revision: v.revision });
}
async function toggle(n: Backend) {
    const v = gateway.value;
    const title = n.drained ? '恢复接流' : '进入维护';
    if (
        !v ||
        !(await confirm(
            v.domain +
                ' · 端口 ' +
                n.port +
                (n.drained ? ' 将在健康检查通过后重新接收请求。' : ' 将停止接收新请求，已建立的请求继续处理。'),
            title,
        ))
    )
        return;
    await apply({ op: n.drained ? 'resume' : 'drain', name: v.domain, port: n.port, revision: v.revision });
}
async function preview(name: string, undo: boolean) {
    plan.value = undefined;
    changing.value = true;
    try {
        plan.value = (await syncResources({ op: undo ? 'preview-revert' : 'preview', name })).data;
        source.value = name;
        reverting.value = undo;
    } finally {
        changing.value = false;
    }
}
async function pull() {
    const draft = plan.value;
    const title = reverting.value ? '回退' : '同步';
    if (
        !draft ||
        !(await confirm(
            '将切换本机的 ' +
                source.value +
                ' 资源快照。共 ' +
                draft.changes.length +
                ' 项变化，原快照会保留为上一版。',
            title,
        ))
    )
        return;
    changing.value = true;
    try {
        await syncResources({ op: reverting.value ? 'revert' : 'pull', name: source.value, revision: draft.revision });
        MsgSuccess('本机快照已更新');
        emit('update');
    } finally {
        plan.value = undefined;
        changing.value = false;
    }
}
</script>
