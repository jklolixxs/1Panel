<template>
    <div>
        <template v-if="page.active">
            <div class="buttons current">
                <el-tag :type="page.linkWarning ? 'warning' : 'success'">
                    {{ page.linkWarning ? '待核对' : '已应用' }}
                </el-tag>
                <strong>{{ page.active.domain }}</strong>
                <span class="hint">
                    回环端口 {{ page.active.mapping.webPort }} · 上游 HTTP/{{ page.active.upstream }} · 证书到期
                    {{ time(page.active.until) }}
                </span>
                <el-button type="danger" link :disabled="busy" @click="remove">解除联动</el-button>
            </div>
            <p class="hint wrap">{{ page.active.hostDir }}/1panel-xray-link.conf</p>
            <el-alert v-if="page.linkWarning" :title="page.linkWarning" :closable="false" type="warning" show-icon />
            <el-alert
                v-if="page.active.token !== page.workspace?.token"
                :closable="false"
                title="当前选择与已应用的 Xray 来源不同。请重新预览并确认后再切换。"
                type="warning"
            />
        </template>
        <el-empty v-if="!page.workspace" description="请先关联 Xray 容器和配置路径">
            <el-button type="primary" @click="$emit('files')">关联容器</el-button>
        </el-empty>
        <template v-else>
            <p class="hint">选择两个入站所在的文件，也可以选同一份完整配置。只读取所选文件，不会修改或重启 Xray。</p>
            <el-form label-position="top" :disabled="busy" @submit.prevent="preview" class="gateway">
                <div class="pair">
                    <el-form-item v-for="entry in inputs" :key="entry.key" :label="entry.label" required>
                        <el-select v-model="link[entry.key]" filterable placeholder="选择配置文件">
                            <el-option v-for="f in files" :key="f" :value="f" :label="f" />
                        </el-select>
                    </el-form-item>
                    <el-form-item label="OpenResty 容器" required>
                        <el-select
                            v-model="link.webID"
                            filterable
                            placeholder="选择使用 host 网络的容器"
                            @change="selectWeb"
                        >
                            <el-option
                                v-for="c in web"
                                :key="c.id"
                                :value="c.id"
                                :label="c.name + ' · ' + c.network + ' · ' + stateName(c.state)"
                                :disabled="c.network !== 'host' || c.state !== 'running'"
                            />
                        </el-select>
                    </el-form-item>
                    <el-form-item label="容器内的 conf.d 目录" required>
                        <el-input v-model.trim="link.confDir" placeholder="/www/conf.d" />
                        <div class="hint wrap" v-for="mount in relatedMounts" :key="mount.destination">
                            {{ mount.source }} → {{ mount.destination }}
                        </div>
                    </el-form-item>
                    <el-form-item label="业务域名">
                        <el-input v-model.trim="link.domain" placeholder="默认从 XHTTP 或 REALITY 自动读取" />
                    </el-form-item>
                    <el-form-item label="网站来源">
                        <el-select v-model="link.siteID" filterable>
                            <el-option label="内置页面" :value="0" />
                            <el-option
                                v-for="site in page.inventory.sites"
                                :key="site.id"
                                :value="site.id"
                                :label="site.domain + ' · HTTP ' + site.port"
                            />
                        </el-select>
                    </el-form-item>
                    <el-form-item label="1Panel 业务证书" required>
                        <el-select v-model="link.certID" filterable placeholder="选择覆盖业务域名的证书">
                            <el-option
                                v-for="c in page.inventory.certificates"
                                :key="c.id"
                                :value="c.id"
                                :label="c.domain + ' · ' + new Date(c.until).toLocaleDateString()"
                                :disabled="c.until < Date.now()"
                            />
                        </el-select>
                        <div class="hint">
                            证书续期后需重新应用。
                            <router-link to="/websites/ssl">管理证书</router-link>
                        </div>
                    </el-form-item>
                </div>
                <el-alert
                    v-if="!web.length"
                    type="warning"
                    title="未发现 OpenResty 容器。请确认它已安装并使用 host 网络。"
                    show-icon
                    :closable="false"
                />
                <p class="hint">两个容器需使用 host 网络，OpenResty 需加载所选目录。业务入口由 Xray 持有。</p>
                <el-button type="primary" native-type="submit" :disabled="!canPreview" :loading="busy">
                    预览联动
                </el-button>
            </el-form>
        </template>
        <el-drawer
            v-model="show"
            title="预览 OpenResty 联动"
            size="min(820px,100%)"
            :close-on-click-modal="false"
            destroy-on-close
            @closed="result = undefined"
        >
            <template v-if="result">
                <strong>{{ result.preview.domain }}</strong>
                <p class="hint">
                    REALITY {{ result.preview.mapping.frontPort }} → OpenResty {{ result.preview.mapping.webPort }} →
                    XHTTP {{ result.preview.mapping.xhttpPort }} 或
                    {{ result.preview.origin ? '网站 HTTP ' + result.preview.origin : '内置页面' }}
                </p>
                <p class="hint">
                    OpenResty {{ result.preview.webVersion }} · XHTTP 上游使用 HTTP/{{ result.preview.upstream }}
                    <span v-if="result.preview.upstream === '1.1'">，请使用 packet-up 或兼容的 auto 模式。</span>
                </p>
                <p class="wrap hint">
                    写入 {{ result.preview.hostDir }}/1panel-xray-link.conf 和该站点的证书副本，校验后重载
                    OpenResty。失败时恢复原配置。
                </p>
                <el-alert
                    v-if="result.preview.conflict"
                    :title="result.preview.conflict"
                    type="warning"
                    :closable="false"
                    show-icon
                />
                <CodemirrorPro
                    :model-value="result.preview.config"
                    mode="nginx"
                    :readonly="true"
                    :height-diff="340"
                    :min-height="240"
                    :line-wrapping="true"
                />
            </template>
            <template #footer>
                <el-button :disabled="busy" @click="show = false">取消</el-button>
                <el-button
                    type="primary"
                    :loading="busy"
                    :disabled="!result || !!result.preview.conflict"
                    @click="apply"
                >
                    确认应用并重载
                </el-button>
            </template>
        </el-drawer>
    </div>
</template>
<script setup lang="ts">
import { computed, reactive, ref } from 'vue';
import CodemirrorPro from '@/components/codemirror-pro/index.vue';
import { MsgSuccess } from '@/utils/message';
import { post, confirm, stateName, time, type Page, type Link, type Preview } from './api';
const props = defineProps<{ page: Page; preset?: string }>();
const emit = defineEmits<{ reload: []; files: [] }>();
const inputs = [
    { key: 'vision', label: 'REALITY / Vision 配置' },
    { key: 'xhttp', label: 'XHTTP 配置' },
] as const;
const files = computed(() => props.page.workspace?.files.map((f) => f.name) || []);
const web = computed(() => props.page.containers.filter((c) => c.kind === 'openresty'));
const runningWeb = web.value.filter((c) => c.network === 'host' && c.state === 'running');
const active = props.page.active;
const preset = files.value.find((f) => f === props.preset);
const preferred = (s: string, prev?: string) =>
    preset ||
    files.value.find((f) => f === prev) ||
    files.value.find((f) => f === s) ||
    (files.value.length === 1 ? files.value[0] : '');
const link = reactive<Link>({
    token: props.page.workspace?.token || '',
    vision: preferred('03_VLESS_Reality_Vision.json', active?.vision),
    xhttp: preferred('04_VLESS_XHTTP.json', active?.xhttp),
    webID: runningWeb.find((c) => c.id === active?.webID)?.id || (runningWeb.length === 1 ? runningWeb[0].id : ''),
    confDir: active?.confDir || '',
    domain: preset ? '' : active?.domain || '',
    siteID: preset ? 0 : active?.siteID || 0,
    certID: preset ? undefined : active?.certID,
});
const selected = computed(() => web.value.find((c) => c.id === link.webID));
const relatedMounts = computed(() =>
    selected.value?.mounts.filter(
        ({ destination }) => destination.endsWith('/conf.d') || link.confDir.startsWith(destination + '/'),
    ),
);
const show = ref(false),
    busy = ref(false);
const result = ref<Preview>();
const canPreview = computed(() => !!link.vision && !!link.xhttp && !!link.webID && !!link.confDir && !!link.certID);
function selectWeb() {
    const mounts = selected.value?.mounts || [];
    link.confDir =
        mounts.find((m) => m.destination === '/usr/local/openresty/nginx/conf/conf.d')?.destination ||
        mounts.find((m) => m.destination.endsWith('/conf.d'))?.destination ||
        (mounts.some((m) => m.destination === '/www') ? '/www/conf.d' : '/etc/nginx/conf.d');
}
if (!link.confDir) selectWeb();
async function preview() {
    if (!canPreview.value || busy.value) return;
    busy.value = true;
    try {
        result.value = await post<Preview>('preview', { link });
        show.value = true;
    } finally {
        busy.value = false;
    }
}
async function apply() {
    if (!result.value || busy.value) return;
    busy.value = true;
    try {
        await post('apply', { link, revision: result.value.confirmation });
        MsgSuccess('已加载联动配置，OpenResty 回环证书和 HTTP/2 检查通过');
        show.value = false;
        emit('reload');
    } finally {
        busy.value = false;
    }
}
async function remove() {
    if (
        !active ||
        busy.value ||
        !(await confirm(
            '解除 OpenResty 联动',
            '删除本模块创建的专用配置和证书副本并重载 OpenResty。依赖该回环入口的业务将中断，Xray 配置保留。',
            '确认解除',
        ))
    )
        return;
    busy.value = true;
    try {
        await post('remove', { revision: active.revision });
        MsgSuccess('已解除 OpenResty 联动');
        emit('reload');
    } finally {
        busy.value = false;
    }
}
</script>
<style scoped>
.gateway {
    max-width: 890px;
    padding-top: 8px;
}
.current {
    margin-top: 10px;
}
a {
    color: var(--el-color-primary);
}
.el-form-item .hint {
    margin-top: 4px;
    line-height: 1.5;
}
</style>
