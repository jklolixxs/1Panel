<template>
    <div class="generator">
        <el-form label-position="top" :disabled="busy" @submit.prevent="generate">
            <el-form-item label="生成内容">
                <el-radio-group v-model="form.fragment">
                    <el-radio-button :value="true">入站分片</el-radio-button>
                    <el-radio-button :value="false">完整配置</el-radio-button>
                </el-radio-group>
                <p class="hint">
                    {{
                        form.fragment
                            ? '仅包含 REALITY / Vision 和 XHTTP，沿用其他文件中的出站与路由。'
                            : '包含两个入站、日志和直连出站，适合独立使用。'
                    }}
                </p>
            </el-form-item>
            <el-form-item label="业务域名" required>
                <el-input v-model.trim="form.domain" placeholder="site.example.com" />
            </el-form-item>
            <div class="pair">
                <el-form-item label="REALITY 入口">
                    <el-input-number v-model="form.frontPort" :min="443" :max="65535" controls-position="right" />
                </el-form-item>
                <el-form-item label="监听范围">
                    <el-select v-model="form.public">
                        <el-option label="仅本机" :value="false" />
                        <el-option label="全部 IPv4 接口" :value="true" />
                    </el-select>
                </el-form-item>
                <el-form-item label="OpenResty 回环端口">
                    <el-input-number v-model="form.webPort" :min="1024" :max="65535" controls-position="right" />
                </el-form-item>
                <el-form-item label="XHTTP 回环端口">
                    <el-input-number v-model="form.xhttpPort" :min="1024" :max="65535" controls-position="right" />
                </el-form-item>
            </div>
            <el-form-item label="XHTTP 路径">
                <el-input v-model.trim="form.path" placeholder="留空自动生成随机路径" />
            </el-form-item>
            <el-form-item label="客户端名称" required>
                <div class="clients">
                    <div class="buttons" v-for="(_, i) in form.clients" :key="i">
                        <el-input v-model.trim="form.clients[i]" maxlength="48" placeholder="例如 laptop" />
                        <el-button v-if="form.clients.length > 1" link type="danger" @click="form.clients.splice(i, 1)">
                            移除
                        </el-button>
                    </div>
                    <el-button
                        type="primary"
                        link
                        :disabled="form.clients.length >= 100"
                        @click="form.clients.push('')"
                    >
                        添加客户端
                    </el-button>
                </div>
            </el-form-item>
            <el-button
                type="primary"
                :loading="busy"
                native-type="submit"
                :disabled="!form.domain || form.clients.some((c) => !c)"
            >
                生成并预览
            </el-button>
        </el-form>
        <div class="output">
            <template v-if="result">
                <div class="buttons">
                    <strong>{{ form.fragment ? '入站分片' : '完整配置' }}</strong>
                    <el-button link type="primary" @click="download(result.content, filename || 'config.json')">
                        下载服务端 JSON
                    </el-button>
                    <el-button link @click="showSecrets = !showSecrets">
                        {{ showSecrets ? '隐藏凭据' : '显示凭据' }}
                    </el-button>
                    <el-button link @click="result = undefined">清除预览</el-button>
                </div>
                <p class="hint wrap">
                    REALITY 公钥
                    <code>{{ result.publicKey }}</code>
                </p>
                <div class="buttons export">
                    <el-select v-model="client" aria-label="选择客户端" placeholder="选择客户端">
                        <el-option v-for="(c, i) in result.clients" :key="c.name" :label="c.name" :value="i" />
                    </el-select>
                    <el-button type="primary" link @click="exportClient('vision')">下载 Vision</el-button>
                    <el-button type="primary" link @click="exportClient('xhttp')">下载 XHTTP</el-button>
                </div>
                <p class="hint">
                    每个客户端文件只含一个用户，使用本机 SOCKS 端口 10808。两份配置请分别使用。{{
                        form.public ? '' : '当前仅连接本机入口。'
                    }}
                </p>
                <p v-if="!showSecrets" class="hint">预览已隐藏私钥和客户端凭据，下载和另存的文件包含完整内容。</p>
                <CodemirrorPro
                    :key="String(showSecrets)"
                    :model-value="preview"
                    mode="json"
                    :readonly="true"
                    :height="390"
                    :min-height="240"
                    :line-wrapping="true"
                />
                <div v-if="workspace && !workspace.single" class="target">
                    <p class="hint wrap">
                        另存到 {{ workspace.hostPath }}。新增分片会在下次启动时参与加载，请避免与现有入站重复。
                    </p>
                    <div class="buttons">
                        <el-input v-model.trim="filename" :disabled="busy" placeholder="新文件名" />
                        <el-button
                            type="primary"
                            :disabled="!filename || stale || duplicate"
                            :loading="busy"
                            @click="save"
                        >
                            另存为新文件
                        </el-button>
                    </div>
                    <p v-if="stale" class="hint">关联已变更，请重新生成。</p>
                    <p v-else-if="duplicate" class="hint">
                        已存在同名文件。请更换文件名，或在「配置文件」中编辑原文件。
                    </p>
                </div>
                <p v-else class="hint">可下载文件。关联配置目录后可另存到服务器。</p>
            </template>
            <template v-else>
                <strong>生成后的请求流向</strong>
                <div class="flow">
                    <div>
                        <span>REALITY / Vision</span>
                        <code>{{ form.public ? '0.0.0.0' : '127.0.0.1' }}:{{ form.frontPort }}</code>
                    </div>
                    <div>
                        <span>OpenResty · PROXY v1</span>
                        <code>127.0.0.1:{{ form.webPort }}</code>
                    </div>
                    <div>
                        <span>XHTTP</span>
                        <code>127.0.0.1:{{ form.xhttpPort }}</code>
                    </div>
                </div>
                <p class="hint">
                    普通 HTTPS 请求由 OpenResty 交给网站，指定路径转发至 XHTTP。Vision 请求由 Xray 直接处理。
                </p>
                <p class="hint">每次生成都会创建新的密钥和客户端 UUID。预览不会改动服务器文件。</p>
            </template>
            <el-alert
                v-if="plain"
                title="HTTP 下生成的私钥会以明文传输，请仅在可信网络中操作。"
                :closable="false"
                show-icon
                type="warning"
            />
        </div>
    </div>
</template>
<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue';
import CodemirrorPro from '@/components/codemirror-pro/index.vue';
import { MsgSuccess } from '@/utils/message';
import { post, confirm, download, type Workspace, type Generated } from './api';
const props = defineProps<{ workspace?: Workspace }>();
const emit = defineEmits<{ saved: [name: string, token: string] }>();
const plain = location.protocol === 'http:';
const form = reactive({
    fragment: true,
    domain: '',
    frontPort: 443,
    public: false,
    webPort: 34443,
    xhttpPort: 34081,
    path: '',
    clients: ['client-1'],
});
const result = ref<Generated>();
const client = ref(0);
const showSecrets = ref(false);
const preview = computed(() => {
    if (!result.value) return '';
    if (showSecrets.value) return result.value.content;
    return JSON.stringify(
        JSON.parse(result.value.content),
        (key, value) => {
            if (key === 'shortIds') return ['••••••'];
            return ['id', 'privateKey', 'path'].includes(key) ? '••••••' : value;
        },
        2,
    );
});
function exportClient(kind: 'vision' | 'xhttp') {
    const c = result.value?.clients[client.value];
    if (c) download(c[kind], c.name + '-' + kind + '.json');
}
const busy = ref(false);
const filename = ref('10_inbounds.json');
const token = ref('');
const stale = computed(() => token.value !== props.workspace?.token);
const duplicate = computed(() => props.workspace?.files.some((f) => f.name === filename.value));
watch(form, () => {
    result.value = undefined;
});
async function generate() {
    if (busy.value) return;
    if (result.value && !(await confirm('重新生成', '当前预览中的密钥和客户端 UUID 会被替换。', '重新生成'))) return;
    busy.value = true;
    try {
        token.value = props.workspace?.token || '';
        client.value = 0;
        showSecrets.value = false;
        result.value = await post<Generated>('generate', { generate: form });
        filename.value = form.fragment ? '10_inbounds.json' : 'config.json';
    } finally {
        busy.value = false;
    }
}
async function save() {
    if (!result.value || busy.value || stale.value || duplicate.value) return;
    if (
        !(await confirm(
            '另存为新文件',
            '将创建 ' + filename.value + '。请确认端口、入站标签和客户端与已加载的配置不冲突。',
            '确认创建',
        ))
    )
        return;
    busy.value = true;
    try {
        await post('save', {
            edit: { token: token.value, revision: '', content: result.value.content, name: filename.value },
        });
        MsgSuccess('已创建文件，容器未重启');
        emit('saved', filename.value, token.value);
    } finally {
        busy.value = false;
    }
}
</script>
<style scoped>
.generator {
    display: grid;
    grid-template-columns: minmax(340px, 420px) minmax(0, 1fr);
    gap: 36px;
    padding-top: 8px;
}
.el-input-number,
.clients {
    width: 100%;
}
.clients .buttons {
    margin-bottom: 8px;
}
.buttons .el-input {
    flex: 1;
    min-width: 128px;
}
.export .el-select {
    max-width: 200px;
}
.output {
    padding: 8px 0 16px 28px;
    border-inline-start: 1px solid var(--el-border-color-light);
    min-width: 0;
}
.flow {
    border-inline-start: 2px solid var(--el-color-primary-light-5);
    margin: 22px 0 24px 5px;
}
.flow div {
    display: flex;
    gap: 10px;
    align-items: center;
    flex-wrap: wrap;
    position: relative;
    padding: 8px 0 8px 18px;
}
.flow div::before {
    content: '';
    width: 8px;
    height: 8px;
    background: var(--el-color-primary);
    border: 2px solid var(--el-bg-color);
    border-radius: 50%;
    position: absolute;
    left: -7px;
}
.flow code {
    margin-left: auto;
    color: var(--el-text-color-regular);
}
.output p {
    max-width: 60em;
}
.el-form-item .hint {
    margin: 6px 0 0;
}
@media (max-width: 960px) {
    .generator {
        grid-template-columns: minmax(0, 1fr);
        gap: 18px;
    }
    .output {
        padding: 10px 0;
        border: 0;
    }
}
</style>
