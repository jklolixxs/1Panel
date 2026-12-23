<template>
    <section class="client-export">
        <h3>客户端导出</h3>
        <p v-if="!profile" class="hint">此协议的客户端需单独配置，请参照生成的服务端参数。</p>
        <template v-else>
            <div class="export-fields">
                <el-form-item label="公网服务器地址" required>
                    <el-input
                        v-model.trim="address"
                        class="xray-mono"
                        placeholder="待补全，如 proxy.example.com"
                        aria-label="公网服务器地址"
                    />
                </el-form-item>
                <el-form-item label="公网端口">
                    <el-input-number
                        v-model="port"
                        :min="1"
                        :max="65535"
                        controls-position="right"
                        aria-label="公网端口"
                    />
                </el-form-item>
            </div>
            <el-select v-if="profile.clients.length > 1" v-model="client" aria-label="导出客户端">
                <el-option
                    v-for="(item, i) in profile.clients"
                    :key="i"
                    :value="i"
                    :label="item.email || item.name || '客户端 ' + (i + 1)"
                />
            </el-select>
            <p v-if="!output" class="hint">
                {{
                    address
                        ? '请填写有效的主机名或 IP 地址及端口。'
                        : '填写客户端实际访问的服务器地址，TLS 服务名仍使用入站配置。'
                }}
            </p>
            <template v-else>
                <div class="buttons export-actions">
                    <el-button v-if="output.link" @click="$emit('copy', output.link)">复制分享链接</el-button>
                    <el-button v-if="output.link" @click="showQR = !showQR">
                        {{ showQR ? '隐藏二维码' : '显示二维码' }}
                    </el-button>
                    <el-button @click="$emit('copy', output.snippet)">复制客户端配置</el-button>
                    <el-button link type="primary" @click="showSnippet = !showSnippet">
                        {{ showSnippet ? '隐藏片段' : '查看片段' }}
                    </el-button>
                </div>
                <p v-if="!output.link" class="hint">当前传输组合提供 {{ output.format }} 客户端配置片段。</p>
                <canvas
                    v-show="showQR && !qrError"
                    ref="canvas"
                    class="qr"
                    role="img"
                    aria-label="客户端分享链接二维码"
                />
                <p v-if="showQR && qrError" class="hint">链接过长，无法编码为二维码。可复制链接或客户端配置。</p>
                <template v-if="showSnippet">
                    <p class="hint">{{ output.format }} 客户端配置</p>
                    <pre tabindex="0">{{ output.snippet }}</pre>
                </template>
            </template>
        </template>
    </section>
</template>

<script setup lang="ts">
import { computed, ref, watch, watchEffect } from 'vue';
import { clientExport, exportProfile } from './client-export';
import qrcodegen from './qrcodegen';
import type { Generated } from './api';

const props = defineProps<{ generated: Generated }>();
defineEmits<{ copy: [value: string] }>();
const profile = computed(() => exportProfile(props.generated));
const address = ref('');
const defaultPort = computed(() => profile.value?.inbound.port || profile.value?.inbound.listen_port || 443);
const port = ref<number | undefined>(defaultPort.value);
const client = ref(0);
const showQR = ref(false);
const showSnippet = ref(false);
const qrError = ref(false);
const canvas = ref<HTMLCanvasElement>();
watch(defaultPort, (next, previous) => {
    if (port.value === previous) port.value = next;
});
watch(profile, () => {
    if (client.value >= (profile.value?.clients.length ?? 0)) client.value = 0;
});
const output = computed(() => clientExport(props.generated, address.value, port.value ?? 0, client.value));
watchEffect(
    () => {
        if (!canvas.value || !showQR.value || !output.value?.link) return;
        const ctx = canvas.value.getContext('2d');
        qrError.value = false;
        try {
            const qr = qrcodegen.QrCode.encodeText(output.value.link, qrcodegen.QrCode.Ecc.MEDIUM);
            const border = 4;
            const scale = Math.max(3, Math.floor(256 / (qr.size + 2 * border)));
            const size = (qr.size + 2 * border) * scale;
            if (!ctx) throw new Error('Canvas unavailable');
            canvas.value.width = canvas.value.height = size;
            ctx.fillStyle = '#fff';
            ctx.fillRect(0, 0, size, size);
            ctx.fillStyle = '#000';
            for (let y = 0; y < qr.size; y++) {
                for (let x = 0; x < qr.size; x++) {
                    if (qr.getModule(x, y)) ctx.fillRect((x + border) * scale, (y + border) * scale, scale, scale);
                }
            }
        } catch {
            qrError.value = true;
        }
    },
    { flush: 'post' },
);
</script>

<style scoped>
.client-export {
    border-top: 1px solid var(--el-border-color);
    margin-top: 16px;
    padding-top: 14px;
}
.client-export h3 {
    margin: 0 0 14px;
    font-size: 15px;
}
.export-fields {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 10px;
}
.export-fields :deep(.el-form-item) {
    margin-bottom: 8px;
}
.export-actions {
    margin: 10px 0;
}
.qr {
    max-width: 100%;
    width: 216px;
    height: auto;
    image-rendering: pixelated;
    display: block;
}
pre {
    max-height: 240px;
    overflow: auto;
    padding: 10px;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    background: var(--el-fill-color-light);
}
@media (max-width: 420px) {
    .export-fields {
        grid-template-columns: minmax(0, 1fr);
        gap: 4px;
    }
}
</style>
