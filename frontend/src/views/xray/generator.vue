<template>
    <div class="generator">
        <el-form label-position="top" :disabled="busy" @submit.prevent="generate">
            <div class="pair">
                <el-form-item label="节点协议">
                    <el-select v-model="form.protocol" filterable @change="changeProtocol">
                        <el-option-group v-for="group in groups" :key="group.label" :label="group.label">
                            <el-option
                                v-for="item in group.items"
                                :key="item.id"
                                :value="item.id"
                                :label="item.label"
                            />
                        </el-option-group>
                    </el-select>
                </el-form-item>
                <el-form-item label="入站标签" required>
                    <el-input v-model.trim="form.tag" maxlength="64" placeholder="例如 VLESS_LAN" />
                </el-form-item>
            </div>
            <div v-if="isVless" class="buttons presets">
                <span class="hint">常用配置</span>
                <el-button v-for="p in presets" :key="p.id" link type="primary" @click="preset(p.id)">
                    {{ p.label }}
                </el-button>
            </div>
            <div v-if="form.protocol !== 'tun'" class="pair">
                <el-form-item v-if="form.protocol !== 'amneziawg'" label="监听地址">
                    <el-select v-model="form.listen" filterable allow-create default-first-option>
                        <el-option label="127.0.0.1（本机）" value="127.0.0.1" />
                        <el-option label="0.0.0.0（全部 IPv4）" value="0.0.0.0" />
                        <el-option label="::（IPv6 通配）" value="::" />
                        <el-option label="::1（IPv6 本机）" value="::1" />
                    </el-select>
                </el-form-item>
                <el-form-item label="监听端口" required>
                    <el-input-number v-model="form.port" :min="1" :max="65535" controls-position="right" />
                </el-form-item>
            </div>
            <div class="pair" v-if="protocol.networks.length > 1">
                <el-form-item label="传输方式">
                    <el-select v-model="form.network" @change="changeNetwork">
                        <el-option
                            v-for="opt in protocol.networks"
                            :key="opt.network"
                            :label="networkLabel(opt.network)"
                            :value="opt.network"
                        />
                    </el-select>
                </el-form-item>
                <el-form-item label="安全方式">
                    <el-select v-model="form.security" @change="changeSecurity">
                        <el-option
                            v-for="key in transport.security"
                            :label="key === 'none' ? '无' : key.toUpperCase()"
                            :value="key"
                            :key="key"
                        />
                    </el-select>
                </el-form-item>
            </div>
            <div v-if="isVless" class="buttons options">
                <el-checkbox v-model="form.encryption" :disabled="form.network === 'xdrive'" @change="syncFlow">
                    VLESS Encryption
                </el-checkbox>
                <el-checkbox v-if="visionAllowed" v-model="form.vision">Vision</el-checkbox>
            </div>
            <el-form-item v-if="form.network === 'xdrive'" label="XDRIVE 本地共享目录" required>
                <el-input v-model.trim="form.folder" placeholder="容器内已挂载的共享目录" />
            </el-form-item>
            <el-form-item
                v-if="usesDomain"
                :label="form.security === 'reality' ? 'REALITY 服务名（SNI）' : '域名'"
                :required="domainRequired"
            >
                <el-input
                    v-model.trim="form.domain"
                    :placeholder="domainRequired ? 'site.example.com' : '留空不限制域名'"
                />
            </el-form-item>
            <div v-if="form.security === 'reality' || form.protocol === 'tunnel'" class="pair">
                <el-form-item :label="form.security === 'reality' ? '回落地址' : '目标地址'" required>
                    <el-input v-model.trim="form.target" />
                </el-form-item>
                <el-form-item :label="form.security === 'reality' ? '回落端口' : '目标端口'" required>
                    <el-input-number v-model="form.targetPort" :min="1" :max="65535" controls-position="right" />
                </el-form-item>
                <el-form-item v-if="form.security === 'reality'" label="PROXY 协议">
                    <el-radio-group v-model="form.xver">
                        <el-radio :value="0">关闭</el-radio>
                        <el-radio :value="1">v1</el-radio>
                        <el-radio :value="2">v2</el-radio>
                    </el-radio-group>
                </el-form-item>
            </div>
            <template v-if="form.security === 'tls'">
                <el-form-item label="证书路径" required>
                    <el-input v-model.trim="form.certificate" placeholder="服务容器内的完整证书路径" />
                </el-form-item>
                <el-form-item label="私钥路径" required>
                    <el-input v-model.trim="form.key" placeholder="服务容器内的私钥路径" />
                </el-form-item>
            </template>
            <div v-if="hasPath" class="pair">
                <el-form-item :label="form.network === 'grpc' ? 'gRPC 服务名' : '请求路径'">
                    <el-input v-model.trim="form.path" :placeholder="pathHint" />
                </el-form-item>
                <el-form-item v-if="form.network === 'xhttp'" label="XHTTP 模式">
                    <el-select v-model="form.mode">
                        <el-option v-for="val in page.defaults.xhttpModes" :value="val" :key="val" :label="val" />
                    </el-select>
                </el-form-item>
            </div>
            <el-form-item v-if="form.protocol === 'shadowsocks'" label="加密方法">
                <el-select v-model="form.method">
                    <el-option v-for="name in page.defaults.methods" :key="name" :value="name" :label="name" />
                </el-select>
            </el-form-item>
            <el-form-item v-if="['shadowsocks', 'tunnel'].includes(form.protocol)" label="监听协议">
                <el-radio-group v-model="form.allowedNetwork">
                    <el-radio value="tcp">TCP</el-radio>
                    <el-radio
                        value="udp"
                        :disabled="
                            form.protocol === 'shadowsocks' && (form.network !== 'raw' || form.security !== 'none')
                        "
                    >
                        UDP
                    </el-radio>
                    <el-radio value="tcp,udp" :disabled="form.security === 'reality'">TCP + UDP</el-radio>
                </el-radio-group>
            </el-form-item>
            <el-form-item v-if="form.protocol === 'mixed'">
                <el-checkbox v-model="form.udp">同时启用 UDP</el-checkbox>
            </el-form-item>
            <div v-if="peers || ['tun', 'masque'].includes(form.protocol)" class="pair">
                <el-form-item label="接口地址 / 前缀" required>
                    <el-input v-model.trim="form.address" placeholder="10.14.0.1/24" />
                </el-form-item>
                <el-form-item label="MTU">
                    <el-input-number
                        v-model="form.mtu"
                        :min="1280"
                        :max="form.protocol === 'amneziawg' ? 1500 : 65535"
                        controls-position="right"
                    />
                </el-form-item>
                <el-form-item v-if="form.protocol === 'tun'" label="接口名称" required>
                    <el-input v-model.trim="form.device" maxlength="15" />
                </el-form-item>
            </div>
            <el-form-item v-if="usesClients" :label="peers ? '对端' : '客户端'" required>
                <div class="client-list">
                    <div v-for="(c, i) in form.clients" :key="i" class="client">
                        <el-input
                            v-model.trim="c.name"
                            :aria-label="'客户端名称 ' + (i + 1)"
                            placeholder="名称"
                            maxlength="48"
                        />
                        <el-input
                            v-if="form.protocol !== 'mtproto'"
                            v-model="c.value"
                            :aria-label="secretLabel + ' ' + (i + 1)"
                            :placeholder="secretLabel"
                            :type="peers ? 'text' : 'password'"
                            :show-password="!peers"
                            autocomplete="new-password"
                        />
                        <el-input v-if="peers" v-model.trim="c.address" placeholder="对端 IP" />
                        <el-button v-if="form.clients.length > 1" type="danger" link @click="form.clients.splice(i, 1)">
                            移除
                        </el-button>
                    </div>
                    <el-button
                        type="primary"
                        link
                        :disabled="form.clients.length >= 100 || singleUser"
                        @click="addClient"
                    >
                        添加{{ peers ? '对端' : '客户端' }}
                    </el-button>
                </div>
            </el-form-item>
            <el-alert v-if="notice" type="warning" :closable="false" :title="notice" />
            <el-button type="primary" native-type="submit" :loading="busy" :disabled="!ready">
                {{ result ? '重新生成' : '生成并预览' }}
            </el-button>
        </el-form>
        <section class="output">
            <div class="file-head">
                <strong>{{ protocol.target === 'Xray' ? '单入站文件' : protocol.target + ' 服务端文件' }}</strong>
                <el-button v-if="result" link type="primary" @click="showSecrets = !showSecrets">
                    {{ showSecrets ? '隐藏凭据' : '显示凭据' }}
                </el-button>
            </div>
            <el-input
                v-model.trim="filename"
                aria-label="文件名"
                :placeholder="defaultName"
                maxlength="180"
                :disabled="busy"
            />
            <template v-if="result">
                <p class="hint">
                    {{
                        showSecrets
                            ? '已显示实际凭据，请勿分享预览。'
                            : '预览已隐藏凭据。下载和保存使用同一份完整文件。'
                    }}
                </p>
                <pre class="preview" tabindex="0">{{ showSecrets ? result.content : masked }}</pre>
                <p v-if="result.publicKey" class="hint wrap">
                    服务端公钥
                    <code>{{ result.publicKey }}</code>
                </p>
                <p v-if="result.encryption && showSecrets" class="hint wrap">
                    配对 encryption
                    <code>{{ result.encryption }}</code>
                </p>
                <div class="buttons">
                    <el-button type="primary" :disabled="!validName" @click="download(result.content, outputName)">
                        下载文件
                    </el-button>
                    <el-button v-if="canSave" :loading="busy" :disabled="!validName || !!saveBlock" @click="save">
                        {{ workspace?.grouped ? '保存到宿主机目录' : '另存到配置目录' }}
                    </el-button>
                    <el-button v-if="canDraft" link type="primary" @click="inspectDraft">预检联动</el-button>
                    <el-button link @click="clear">清除预览</el-button>
                </div>
                <p v-if="!validName" class="hint">请输入文件名，扩展名为 .{{ protocol.ext }}。</p>
                <p class="hint wrap" v-if="result.target === 'Xray'">
                    {{
                        saveBlock ||
                        (canSave
                            ? '保存到 ' +
                              workspace?.hostPath +
                              '。' +
                              (workspace?.grouped ? directoryHint(workspace) : '容器不会自动重启。')
                            : '关联使用 -confdir 启动的 Docker 容器后可另存到配置目录。')
                    }}
                </p>
            </template>
            <template v-else>
                <dl>
                    <dt>节点</dt>
                    <dd>{{ protocol.label }} {{ networkLabel(form.network) }}</dd>
                    <dt>{{ form.protocol === 'tun' ? '接口' : '监听' }}</dt>
                    <dd>
                        {{
                            form.protocol === 'tun'
                                ? form.device
                                : form.protocol === 'amneziawg'
                                  ? 'UDP ' + form.port
                                  : endpoint(form.listen, form.port)
                        }}
                    </dd>
                    <template v-if="form.security === 'reality'">
                        <dt>回落</dt>
                        <dd>{{ endpoint(form.target, form.targetPort) }}</dd>
                    </template>
                    <template v-if="usesClients">
                        <dt>{{ peers ? '对端' : '客户端' }}</dt>
                        <dd>{{ form.clients.length }}</dd>
                    </template>
                </dl>
                <p class="hint" v-if="protocol.target === 'Xray'">
                    文件只包含一个入站。已有的日志、出站、DNS 和路由文件保持不变。
                </p>
                <p class="hint" v-if="form.security === 'reality'">
                    联动 OpenResty 时请选择对外监听的 RAW 入口，使用 TCP 443，回落到 127.0.0.1 的高端口。
                </p>
                <p class="hint" v-if="isWeb">
                    作为网站后端时，请使用本机回环地址、独立路径和明文传输，TLS 由 OpenResty 处理。
                </p>
                <p class="hint">
                    预览不会写入服务器。{{ peers ? '请使用每个对端自己的公钥。' : '留空的凭据将在生成时创建。' }}
                </p>
            </template>
            <el-alert v-if="plain" type="warning" :closable="false" title="面板当前使用 HTTP，请仅在可信网络中操作。" />
        </section>
    </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue';
import { MsgSuccess } from '@/utils/message';
import { post, confirm, download, networkLabel, endpoint, type Page, type Generated, type Draft } from './api';
import { directoryHint } from './directory';
const props = defineProps<{ page: Page }>();
const emit = defineEmits<{ saved: [name: string, token: string]; draft: [value: Draft]; clearDraft: [] }>();
const plain = location.protocol === 'http:';
const workspace = computed(() => props.page.workspace);
const busy = ref(false),
    showSecrets = ref(false);
const result = ref<Generated>();
const filename = ref('');
const token = ref('');
const groups = computed(() => [
    { label: 'Xray 入站', items: props.page.protocols.filter((p) => p.target === 'Xray' && !local.includes(p.id)) },
    { label: '本机与隧道', items: props.page.protocols.filter((p) => local.includes(p.id)) },
    { label: '独立服务 · 仅下载', items: props.page.protocols.filter((p) => p.target !== 'Xray') },
]);
const local = ['http', 'mixed', 'tunnel', 'tun'];
const presets = [
    { id: 'reality', label: 'REALITY Vision' },
    { id: 'xhttp', label: 'XHTTP' },
    { id: 'encryption', label: 'Encryption' },
    { id: 'lan', label: 'LAN' },
];
function defaults() {
    return {
        protocol: 'vless',
        tag: 'VLESS_Reality_Vision',
        network: 'raw',
        security: 'reality',
        vision: true,
        encryption: false,
        listen: '0.0.0.0',
        port: 443,
        domain: '',
        target: '127.0.0.1',
        targetPort: 34443,
        xver: 1,
        path: '',
        mode: props.page.defaults.xhttpMode,
        certificate: '',
        key: '',
        method: props.page.defaults.ssMethod,
        allowedNetwork: '',
        udp: false,
        address: '10.14.0.1/24',
        mtu: 1380,
        device: 'xray0',
        folder: '',
        clients: [{ name: 'client1', value: '', address: '' }],
    };
}
const form = reactive(defaults());
const protocol = computed(() => props.page.protocols.find((p) => p.id === form.protocol)!);
const transport = computed(
    () => protocol.value.networks.find((n) => n.network === form.network) || protocol.value.networks[0],
);
const isVless = computed(() => form.protocol === 'vless');
const isWeb = computed(() => ['xhttp', 'ws', 'grpc', 'httpupgrade'].includes(form.network));
const peers = computed(() => ['wireguard', 'amneziawg'].includes(form.protocol));
const usesClients = computed(() => !['tun', 'tunnel'].includes(form.protocol));
const hasPath = computed(() => isWeb.value || form.protocol === 'masque');
const pathHint = computed(() =>
    form.network === 'grpc' ? '例如 gateway' : form.protocol === 'masque' ? '留空使用默认路径' : '留空随机生成',
);
const domainRequired = computed(() => form.security === 'reality' || form.protocol === 'mtproto');
const usesDomain = computed(
    () =>
        domainRequired.value ||
        (form.security === 'tls' && form.protocol !== 'tuic') ||
        (hasPath.value && form.network !== 'grpc'),
);
const singleUser = computed(
    () =>
        form.protocol === 'mtproto' ||
        (form.protocol === 'shadowsocks' && form.method === '2022-blake3-chacha20-poly1305'),
);
const visionAllowed = computed(
    () => form.network !== 'xdrive' && (form.encryption || (form.network === 'raw' && form.security !== 'none')),
);
const secretLabel = computed(() =>
    peers.value
        ? '对端公钥（必填）'
        : ['vless', 'vmess', 'tuic'].includes(form.protocol)
          ? 'UUID，留空生成'
          : form.protocol === 'shadowsocks' && form.method.startsWith('2022')
            ? 'Base64 密钥，留空生成'
            : '密码，留空生成',
);
const notice = computed(() => {
    if (form.protocol === 'mtproto') return 'mtg 使用一个服务端密钥，自动生成，仅供下载。';
    if (protocol.value.target !== 'Xray')
        return '依赖 ' + protocol.value.target + '，仅提供单节点文件下载，不能保存到 Xray 目录。';
    if (form.protocol === 'tun') return '容器需配置 TUN 设备及对应权限。请确认当前内核支持此入站。';
    if (singleUser.value && form.clients.length > 1) return '此方法仅支持单用户，请移除多余客户端或改用 AES。';
    if (form.encryption) return '独立 VLESS Encryption 仅作离线配置管理，不执行内核测试或连接探测。';
    return '';
});
const ready = computed(
    () =>
        form.tag &&
        (!domainRequired.value || form.domain) &&
        (form.security !== 'tls' || (form.certificate && form.key)) &&
        (form.network !== 'grpc' || form.path) &&
        (!usesClients.value || form.clients.every((c) => c.name && (!peers.value || (c.value && c.address)))) &&
        (!singleUser.value || form.clients.length === 1),
);
const defaultName = computed(() => {
    const used =
        workspace.value?.files.map((f) => Number(f.name.match(/^(\d+)[_-]/)?.[1] || 0)).filter((n) => n < 1000000) ||
        [];
    return (
        String(Math.max(0, ...used) + 1).padStart(2, '0') +
        '_' +
        (result.value?.filename || form.tag + '.' + protocol.value.ext)
    );
});
const outputName = computed(() => filename.value || defaultName.value);
const validName = computed(
    () =>
        /^[\p{L}\p{N}_-][\p{L}\p{N}_. -]{0,180}\.(json|toml|conf)$/u.test(outputName.value) &&
        outputName.value.endsWith('.' + protocol.value.ext),
);
const canSave = computed(
    () =>
        result.value?.target === 'Xray' &&
        workspace.value &&
        !workspace.value.single &&
        (props.page.report?.directory || workspace.value.grouped),
);
const canDraft = computed(
    () =>
        workspace.value &&
        form.port === 443 &&
        form.security === 'reality' &&
        form.network === 'raw' &&
        !form.encryption &&
        !['127.0.0.1', '::1'].includes(form.listen) &&
        form.target === '127.0.0.1',
);
const saveBlock = computed(() => {
    if (!canSave.value) return '';
    if (workspace.value?.token !== token.value) return '关联已变更，请核对目标并重新生成。';
    if (workspace.value?.files.some((f) => f.name === outputName.value)) return '文件已存在，请更换文件名。';
    if (props.page.report?.nodes.some((n) => n.tag === form.tag)) return '已有同名入站标签，请更改。';
    if (!form.encryption && props.page.containers.find((c) => c.id === tokenContainer.value)?.state !== 'running')
        return '启动容器后可进行单文件校验和保存。';
    return '';
});
const tokenContainer = computed(() => workspace.value?.id);
const masked = computed(() => {
    if (!result.value) return '';
    if (protocol.value.ext !== 'json') {
        return result.value.content.replace(/^(PrivateKey|secret) = .*$/gm, '$1 = ••••••');
    }
    return JSON.stringify(
        JSON.parse(result.value.content),
        (k, v) =>
            ['id', 'uuid', 'password', 'pass', 'privateKey', 'secretKey', 'auth', 'shortIds', 'decryption'].includes(
                k,
            ) && v !== 'none'
                ? '••••••'
                : v,
        2,
    );
});
function clear() {
    result.value = undefined;
    showSecrets.value = false;
    emit('clearDraft');
}
watch(form, clear, { deep: true, flush: 'sync' });
function addClient() {
    let i = 1;
    while (form.clients.some((c) => c.name === 'client' + i)) i++;
    form.clients.push({ name: 'client' + i, value: '', address: '' });
}
function changeProtocol() {
    filename.value = '';
    const p = protocol.value;
    const n = p.networks[0];
    Object.assign(form, defaults(), {
        protocol: p.id,
        mtu: p.id === 'tun' ? props.page.defaults.tunMTU : 1380,
        allowedNetwork:
            p.id === 'tunnel'
                ? props.page.defaults.tunnelNetwork
                : p.id === 'shadowsocks'
                  ? props.page.defaults.ssNetwork
                  : '',
        tag: p.id.toUpperCase(),
        network: n.network,
        security: n.security[0],
        listen: '127.0.0.1',
        port: 23456,
        vision: false,
    });
    if (p.id === 'vless') preset('reality');
}
function preset(id: string) {
    const domain = form.domain;
    Object.assign(form, defaults(), { domain });
    filename.value = '';
    if (id === 'reality') return;
    Object.assign(form, {
        tag: 'VLESS_' + (id === 'encryption' ? 'Encryption' : id.toUpperCase()),
        network: id === 'xhttp' ? 'xhttp' : 'raw',
        encryption: id === 'encryption',
        vision: false,
        security: 'none',
        listen: '127.0.0.1',
        port: id === 'xhttp' ? 34081 : id === 'encryption' ? 13131 : 23456,
    });
    if (id !== 'xhttp') form.domain = '';
}
function syncFlow() {
    if (!visionAllowed.value) form.vision = false;
}
function changeSecurity() {
    if (
        form.protocol === 'shadowsocks' &&
        (form.security === 'reality' ||
            (form.allowedNetwork === 'udp' && (form.network !== 'raw' || form.security !== 'none')))
    )
        form.allowedNetwork = 'tcp';
    if (form.security !== 'tls') {
        form.certificate = '';
        form.key = '';
    }
    if (!usesDomain.value) form.domain = '';
    syncFlow();
}
function changeNetwork() {
    form.path = '';
    if (!transport.value.security.includes(form.security)) form.security = transport.value.security[0];
    if (form.network === 'xdrive') form.encryption = true;
    if (form.network !== 'xhttp') form.mode = props.page.defaults.xhttpMode;
    if (form.network !== 'xdrive') form.folder = '';
    if (form.network === 'grpc') form.path = 'gateway';
    changeSecurity();
}
async function generate() {
    if (!ready.value || busy.value) return;
    if (result.value && !(await confirm('重新生成', '将替换当前预览中自动生成的凭据。', '重新生成'))) return;
    busy.value = true;
    try {
        const generate = {
            ...form,
            domain: usesDomain.value ? form.domain : '',
            clients: usesClients.value ? form.clients : [],
        };
        token.value = workspace.value?.token || '';
        result.value = await post<Generated>('generate', { generate });
        showSecrets.value = false;
        emit('clearDraft');
    } finally {
        busy.value = false;
    }
}
function inspectDraft() {
    if (result.value)
        emit('draft', { content: result.value.content, tag: form.tag, domain: form.domain, webPort: form.targetPort });
}
async function save() {
    if (!result.value || !canSave.value || saveBlock.value || !validName.value || busy.value) return;
    const name = outputName.value;
    if (
        !(await confirm(
            '新增节点文件',
            '将新增 ' +
                name +
                '。已有文件不会覆盖。' +
                (workspace.value?.grouped ? directoryHint(workspace.value) : '容器不会自动重启。'),
            '保存文件',
        ))
    )
        return;
    busy.value = true;
    try {
        await post('saveFragment', { edit: { token: token.value, name, content: result.value.content } });
        filename.value = name;
        MsgSuccess('已保存节点文件');
        emit('saved', name, token.value);
    } finally {
        busy.value = false;
    }
}
</script>
<style scoped>
.generator {
    display: grid;
    grid-template-columns: minmax(340px, 1fr) minmax(330px, 1fr);
    gap: 32px;
    padding: 12px 0;
    max-width: 1320px;
}
.output {
    min-width: 0;
    background: var(--el-fill-color-lighter);
    padding: 18px;
    border-radius: 6px;
    align-self: start;
}
.file-head,
.client {
    display: flex;
    align-items: center;
    gap: 10px;
}
.file-head {
    justify-content: space-between;
    min-height: 32px;
    margin-bottom: 12px;
}
.client-list,
.el-input-number {
    width: 100%;
}
.client {
    margin-bottom: 8px;
}
.client .el-input:first-child {
    flex: 0 1 36%;
}
.presets {
    margin: -6px 0 20px;
}
.options {
    margin: -8px 0 12px;
}
dl {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: 14px 20px;
    font-size: 14px;
    padding: 10px 0;
}
dt {
    color: var(--el-text-color-secondary);
}
dd {
    margin: 0;
    overflow-wrap: anywhere;
}
.preview {
    color: var(--el-text-color-primary);
    background: var(--el-bg-color);
    font-size: 13px;
    line-height: 1.55;
    max-height: 460px;
    overflow: auto;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    padding: 14px;
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 4px;
}
@media (max-width: 990px) {
    .generator {
        grid-template-columns: minmax(0, 1fr);
        gap: 20px;
    }
}
@media (max-width: 560px) {
    .client {
        flex-wrap: wrap;
    }
    .client .el-input:first-child {
        flex: 1 1 100%;
    }
    .output {
        padding: 12px;
    }
}
</style>
