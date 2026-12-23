<template>
    <div class="mode-switch">
        <el-segmented v-model="mode" :options="modes" :disabled="busy" aria-label="配置生成模式" @change="changeMode" />
    </div>
    <div class="generator">
        <el-form label-position="top" :disabled="busy" @submit.prevent="generate()">
            <div class="pair">
                <el-form-item label="节点协议">
                    <el-select :model-value="form.protocol" filterable @change="changeProtocol">
                        <el-option v-for="item in protocols" :key="item.id" :value="item.id" :label="item.label" />
                    </el-select>
                </el-form-item>
                <el-form-item label="入站标签" required>
                    <el-input v-model.trim="form.tag" maxlength="64" placeholder="例如 VLESS_LAN" />
                </el-form-item>
            </div>
            <div v-if="form.encryption" class="credentials">
                <el-form-item label="VLESS decryption">
                    <el-input
                        v-model.trim="form.decryption"
                        type="password"
                        show-password
                        autocomplete="new-password"
                        @input="form.clientEncryption = ''"
                    >
                        <template #append>
                            <el-button :loading="busyKey === 'vless-encryption'" @click="fillKeys('vless-encryption')">
                                生成密钥对
                            </el-button>
                        </template>
                    </el-input>
                </el-form-item>
                <el-form-item label="VLESS encryption">
                    <el-input v-model.trim="form.clientEncryption" placeholder="留空从 decryption 推导" />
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
                    <el-select v-model="form.listen" class="xray-mono" filterable allow-create default-first-option>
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
                <el-checkbox v-model="form.encryption" :disabled="form.network === 'xdrive'" @change="changeEncryption">
                    VLESS Encryption
                </el-checkbox>
                <el-checkbox v-if="visionAllowed" v-model="form.vision">Vision</el-checkbox>
            </div>
            <el-form-item v-if="form.network === 'xdrive'" label="XDRIVE 本地共享目录" required>
                <el-input v-model.trim="form.folder" class="xray-mono" placeholder="容器内已挂载的共享目录" />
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
                    <el-input v-model.trim="form.target" class="xray-mono" />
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
                    <el-input
                        v-model.trim="form.certificate"
                        class="xray-mono"
                        placeholder="服务容器内的完整证书路径"
                    />
                </el-form-item>
                <el-form-item label="私钥路径" required>
                    <el-input v-model.trim="form.key" class="xray-mono" placeholder="服务容器内的私钥路径" />
                </el-form-item>
            </template>
            <div v-if="form.security === 'reality' || peers" class="credentials">
                <el-form-item :label="form.security === 'reality' ? 'REALITY 私钥' : '服务端私钥'">
                    <el-input
                        v-model.trim="form.privateKey"
                        type="password"
                        show-password
                        autocomplete="new-password"
                        @input="form.publicKey = ''"
                    >
                        <template #append>
                            <el-button :disabled="!!busyKey" @click="fillKeys(privateKind)">生成密钥对</el-button>
                        </template>
                    </el-input>
                </el-form-item>
                <el-form-item label="服务端公钥">
                    <el-input
                        :model-value="form.publicKey"
                        class="xray-mono"
                        readonly
                        placeholder="生成密钥对或更新预览后显示"
                    />
                </el-form-item>
                <el-form-item v-if="form.security === 'reality'" label="Short ID">
                    <el-input v-model.trim="form.shortId" maxlength="16" placeholder="2–16 位偶数长度十六进制">
                        <template #append>
                            <el-button @click="form.shortId = randomHex(8)">生成 Short ID</el-button>
                        </template>
                    </el-input>
                </el-form-item>
            </div>
            <div v-if="hasPath" class="pair">
                <el-form-item :label="form.network === 'grpc' ? 'gRPC 服务名' : '请求路径'">
                    <el-input v-model.trim="form.path" class="xray-mono" :placeholder="pathHint">
                        <template v-if="randomPath" #append>
                            <el-button @click="form.path = '/' + randomHex(12)">生成路径</el-button>
                        </template>
                    </el-input>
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
            <el-form-item v-if="modernMultiSS || form.protocol === 'mtproto'" label="服务端密钥">
                <el-input v-model.trim="form.serviceSecret" type="password" show-password autocomplete="new-password">
                    <template #append><el-button @click="fillServiceSecret">生成</el-button></template>
                </el-input>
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
                    <el-input v-model.trim="form.address" class="xray-mono" placeholder="10.14.0.1/24" />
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
                        >
                            <template v-if="!peers" #append>
                                <el-button @click="fillClient(i)">{{ uuidClient ? '生成 UUID' : '生成' }}</el-button>
                            </template>
                        </el-input>
                        <el-input v-if="peers" v-model.trim="c.address" class="xray-mono" placeholder="对端 IP" />
                        <el-input
                            v-if="form.protocol === 'tuic'"
                            v-model="c.password"
                            type="password"
                            show-password
                            placeholder="密码"
                            :aria-label="'TUIC 密码 ' + (i + 1)"
                        >
                            <template #append>
                                <el-button @click="c.password = randomPassword()">生成密码</el-button>
                            </template>
                        </el-input>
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
            <el-alert v-if="notice" type="warning" :closable="false" :title="notice" show-icon />
            <el-button
                type="primary"
                native-type="submit"
                :loading="busy"
                :disabled="!ready || !!busyKey || (!!result && !stale)"
            >
                {{ result ? '更新预览' : '生成并预览' }}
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
                <el-alert v-if="stale" type="warning" :closable="false" title="配置已修改，点击更新预览" show-icon />
                <p class="hint">
                    {{
                        showSecrets
                            ? '已显示实际凭据，请勿分享预览。'
                            : '预览已隐藏凭据。下载和保存使用同一份完整文件。'
                    }}
                </p>
                <pre class="preview" tabindex="0">{{ showSecrets ? result.content : masked }}</pre>
                <div v-for="item in copyFields" :key="item.label" class="copy-field">
                    <span class="wrap">
                        {{ item.label }}
                        <code>{{ showSecrets || !item.secret ? item.value : '••••••' }}</code>
                    </span>
                    <el-button type="primary" link :disabled="stale || busy" @click="copy(item.value)">复制</el-button>
                </div>
                <div class="buttons">
                    <el-button
                        type="primary"
                        :disabled="!validName || stale || busy"
                        @click="download(result.content, outputName)"
                    >
                        下载文件
                    </el-button>
                    <el-button :disabled="stale || busy" @click="copy(result.content)">复制完整配置</el-button>
                    <el-button
                        v-if="canSave"
                        :loading="busy"
                        :disabled="!validName || !!saveBlock || stale"
                        @click="save"
                    >
                        {{ workspace?.grouped ? '保存到宿主机目录' : '另存到配置目录' }}
                    </el-button>
                    <el-button v-if="canDraft" link type="primary" :disabled="stale || busy" @click="inspectDraft">
                        预检联动
                    </el-button>
                    <el-button link :disabled="busy" @click="clearPreview">清除预览</el-button>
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
                <ClientExport v-show="!stale" :generated="result" @copy="copy" />
            </template>
            <template v-else>
                <dl>
                    <dt>节点</dt>
                    <dd>{{ protocol.label }} {{ networkLabel(form.network) }}</dd>
                    <dt>{{ form.protocol === 'tun' ? '接口' : '监听' }}</dt>
                    <dd class="xray-mono">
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
                        <dd>
                            <code>{{ endpoint(form.target, form.targetPort) }}</code>
                        </dd>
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
            <el-alert
                v-if="plain"
                type="warning"
                :closable="false"
                title="面板当前使用 HTTP，请仅在可信网络中操作。"
                show-icon
            />
        </section>
    </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref } from 'vue';
import { MsgError, MsgSuccess } from '@/utils/message';
import {
    post,
    confirm,
    download,
    networkLabel,
    endpoint,
    keygen,
    type KeyKind,
    type Page,
    type Generated,
    type Draft,
} from './api';
import { directoryHint } from './directory';
import { copyText, randomBase64, randomHex, randomPassword, randomUUID, ssKeySize } from './credentials';
import { maskGenerated, pruneSecurityCredentials, useGeneratorPreview } from './generator-state';
import ClientExport from './client-export.vue';
const props = defineProps<{ page: Page }>();
const emit = defineEmits<{ saved: [name: string, token: string]; draft: [value: Draft]; clearDraft: [] }>();
const plain = location.protocol === 'http:';
const workspace = computed(() => props.page.workspace);
const busy = ref(false);
const busyKey = ref<KeyKind>();
const filename = ref('');
const token = ref('');
const mode = ref('xray');
const modes = [
    { label: 'Xray 入站', value: 'xray' },
    { label: '独立服务（仅下载）', value: 'external' },
];
const protocols = computed(() => props.page.protocols.filter((p) => (p.target === 'Xray') === (mode.value === 'xray')));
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
        privateKey: '',
        publicKey: '',
        shortId: '',
        decryption: '',
        clientEncryption: '',
        serviceSecret: '',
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
        clients: [{ name: 'client1', value: '', address: '', password: '' }],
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
const privateKind = computed(() =>
    form.security === 'reality' ? 'x25519' : form.protocol === 'wireguard' ? 'wireguard' : 'amneziawg',
);
const usesClients = computed(() => !['tun', 'tunnel'].includes(form.protocol));
const hasPath = computed(() => isWeb.value || form.protocol === 'masque');
const randomPath = computed(() => ['xhttp', 'ws', 'httpupgrade'].includes(form.network));
const uuidClient = computed(() => ['vless', 'vmess', 'tuic'].includes(form.protocol));
const modernSS = computed(() => form.protocol === 'shadowsocks' && form.method.startsWith('2022-'));
const modernMultiSS = computed(() => modernSS.value && form.clients.length > 1);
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
    if (form.protocol === 'mtproto') return 'mtg 使用一个服务端密钥，留空自动生成。';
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
const signature = computed(() => JSON.stringify(payload()));
const previewInput = computed(() => JSON.stringify([workspace.value?.token || '', signature.value]));
const { result, stale, showSecrets, clearPreview, acceptPreview } = useGeneratorPreview(
    () => previewInput.value,
    () => emit('clearDraft'),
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
    if (workspace.value?.token !== token.value) return '关联已变更，请核对目标并更新预览。';
    if (workspace.value?.files.some((f) => f.name === outputName.value)) return '文件已存在，请更换文件名。';
    if (props.page.report?.nodes.some((n) => n.tag === form.tag)) return '已有同名入站标签，请更改。';
    if (!form.encryption && props.page.containers.find((c) => c.id === tokenContainer.value)?.state !== 'running')
        return '启动容器后可进行单文件校验和保存。';
    return '';
});
const tokenContainer = computed(() => workspace.value?.id);
async function copy(value: string) {
    if (stale.value) return;
    try {
        await copyText(value);
        MsgSuccess('已复制');
    } catch {
        MsgError('无法访问剪贴板');
    }
}
const copyFields = computed(() => {
    const g = result.value;
    return [
        { label: '服务端公钥', value: g?.publicKey, secret: false },
        { label: 'Short ID', value: g?.shortId, secret: true },
        { label: '配对 encryption', value: g?.encryption, secret: true },
    ].filter((field): field is { label: string; value: string; secret: boolean } => !!field.value);
});
const masked = computed(() => (result.value ? maskGenerated(result.value) : ''));
function payload() {
    const { publicKey, clientEncryption, ...request } = form;
    return {
        ...request,
        encryption: form.encryption ? clientEncryption || true : false,
        privateKey: form.security === 'reality' || peers.value ? form.privateKey : undefined,
        shortId: form.security === 'reality' ? form.shortId : undefined,
        decryption: form.encryption ? form.decryption : undefined,
        serviceSecret: form.protocol === 'mtproto' || modernMultiSS.value ? form.serviceSecret : undefined,
        domain: usesDomain.value ? form.domain : '',
        clients: usesClients.value ? request.clients : [],
    };
}
function fillClient(i: number) {
    form.clients[i].value = uuidClient.value
        ? randomUUID()
        : modernSS.value
          ? randomBase64(ssKeySize(form.method))
          : randomPassword();
}
function fillServiceSecret() {
    form.serviceSecret = form.protocol === 'mtproto' ? randomHex(16) : randomBase64(ssKeySize(form.method));
}
async function fillKeys(kind: KeyKind) {
    if (busyKey.value) return;
    busyKey.value = kind;
    const context = () =>
        kind === 'vless-encryption'
            ? form.encryption
                ? form.protocol
                : ''
            : form.security === 'reality' || peers.value
              ? privateKind.value
              : '';
    const requestedFor = context();
    const previous = kind === 'vless-encryption' ? form.decryption : form.privateKey;
    try {
        const keys = await keygen(kind);
        if (requestedFor !== context()) return;
        if (kind === 'vless-encryption' && form.decryption === previous) {
            form.decryption = keys.decryption || '';
            form.clientEncryption = keys.encryption || '';
        } else if (kind !== 'vless-encryption' && form.privateKey === previous) {
            form.privateKey = keys.privateKey || '';
            form.publicKey = keys.publicKey || '';
        }
    } finally {
        busyKey.value = undefined;
    }
}
function addClient() {
    let i = 1;
    while (form.clients.some((c) => c.name === 'client' + i)) i++;
    form.clients.push({ name: 'client' + i, value: '', address: '', password: '' });
}
function changeMode() {
    if (protocols.value[0]) changeProtocol(protocols.value[0].id);
}
function changeProtocol(next: string) {
    const previous = form.protocol;
    if (next === previous) return;
    clearPreview();
    filename.value = '';
    form.protocol = next;
    const p = protocol.value;
    const n = p.networks.find((option) => option.network === form.network) || p.networks[0];
    const security = n.security.includes(form.security) ? form.security : n.security[0];
    const previousForm = { ...form };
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
        security,
        listen: '127.0.0.1',
        port: 23456,
        vision: false,
    });
    if (p.id === 'vless' && !previousForm.network) {
        Object.assign(form, {
            security: 'reality',
            tag: 'VLESS_Reality_Vision',
            listen: '0.0.0.0',
            port: 443,
            vision: true,
        });
    }
    if (form.network === 'xdrive') form.encryption = true;
    if (form.network === previousForm.network) form.path = previousForm.path;
    if (form.network === 'grpc' && !form.path) form.path = 'gateway';
    const clientKind = (id: string) =>
        ['vless', 'vmess', 'tuic'].includes(id)
            ? 'uuid'
            : ['wireguard', 'amneziawg'].includes(id)
              ? 'peer'
              : ['mtproto', 'tun', 'tunnel', 'shadowsocks'].includes(id)
                ? id
                : 'password';
    if (clientKind(previous) === clientKind(next)) {
        form.clients = previousForm.clients.map((client) => ({ ...client, password: '' }));
    }
    if (
        (form.security === 'reality' && previousForm.security === 'reality') ||
        (peers.value && clientKind(previous) === 'peer')
    ) {
        const { privateKey, publicKey, shortId } = previousForm;
        Object.assign(form, { privateKey, publicKey, shortId });
    }
    if (form.security === 'tls' && previousForm.security === 'tls') {
        const { certificate, key } = previousForm;
        Object.assign(form, { certificate, key });
    }
    if (usesDomain.value) form.domain = previousForm.domain;
    changeSecurity();
}
function preset(id: string) {
    const { clients, domain, privateKey, publicKey, shortId, decryption, clientEncryption } = form;
    Object.assign(form, defaults(), { clients, domain, privateKey, publicKey, shortId, decryption, clientEncryption });
    filename.value = '';
    if (id !== 'reality') {
        Object.assign(form, {
            tag: 'VLESS_' + (id === 'encryption' ? 'Encryption' : id.toUpperCase()),
            network: id === 'xhttp' ? 'xhttp' : 'raw',
            encryption: id === 'encryption',
            vision: false,
            security: 'none',
            listen: '127.0.0.1',
            port: id === 'xhttp' ? 34081 : id === 'encryption' ? 13131 : 23456,
        });
    }
    changeSecurity();
}
function syncFlow() {
    if (!visionAllowed.value) form.vision = false;
}
function changeEncryption() {
    pruneSecurityCredentials(form);
    syncFlow();
}
function changeSecurity() {
    pruneSecurityCredentials(form);
    if (
        form.protocol === 'shadowsocks' &&
        (form.security === 'reality' ||
            (form.allowedNetwork === 'udp' && (form.network !== 'raw' || form.security !== 'none')))
    )
        form.allowedNetwork = 'tcp';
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
    if (!ready.value || busy.value || busyKey.value) return;
    busy.value = true;
    try {
        for (const [i, client] of form.clients.entries()) {
            if (usesClients.value && !peers.value && form.protocol !== 'mtproto' && !client.value) fillClient(i);
            if (form.protocol === 'tuic' && !client.password) client.password = randomPassword();
        }
        if (randomPath.value && !form.path) form.path = '/' + randomHex(12);
        if (form.security === 'reality' && !form.shortId) form.shortId = randomHex(8);
        if ((form.protocol === 'mtproto' || modernMultiSS.value) && !form.serviceSecret) fillServiceSecret();
        if ((form.security === 'reality' || peers.value) && !form.privateKey) await fillKeys(privateKind.value);
        if (form.encryption && !form.decryption) await fillKeys('vless-encryption');
        const expected = previewInput.value;
        const target = workspace.value?.token || '';
        const generated = await post<Generated>('generate', { generate: JSON.parse(signature.value) });
        if (!acceptPreview(generated, expected)) return;
        token.value = target;
        form.publicKey = generated.publicKey || '';
    } finally {
        busy.value = false;
    }
}
function inspectDraft() {
    if (result.value && !stale.value && !busy.value)
        emit('draft', { content: result.value.content, tag: form.tag, domain: form.domain, webPort: form.targetPort });
}
async function save() {
    if (!result.value || stale.value || !canSave.value || saveBlock.value || !validName.value || busy.value) return;
    const name = outputName.value;
    const snapshot = result.value;
    const boundToken = token.value;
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
    if (
        result.value !== snapshot ||
        stale.value ||
        saveBlock.value ||
        busy.value ||
        boundToken !== token.value ||
        name !== outputName.value
    )
        return;
    busy.value = true;
    try {
        await post('saveFragment', { edit: { token: boundToken, name, content: snapshot.content } });
        filename.value = name;
        MsgSuccess('已保存节点文件');
        emit('saved', name, boundToken);
    } finally {
        busy.value = false;
    }
}
</script>
<style scoped>
.mode-switch {
    margin: 12px 0 6px;
}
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
    position: sticky;
    top: 12px;
}
.credentials {
    padding: 10px 12px 0;
    margin: 0 0 16px;
    border: 1px solid var(--el-border-color);
    border-radius: var(--el-border-radius-base);
}
.copy-field {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    margin: 8px 0;
    font-size: 13px;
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
    flex-wrap: wrap;
}
.client .el-input:not(:first-child) {
    flex: 1 1 170px;
    min-width: 0;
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
    max-height: 235px;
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
    .output {
        position: static;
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
