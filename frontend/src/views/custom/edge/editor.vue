<template>
    <el-drawer
        v-model="open"
        size="min(620px, 100%)"
        :title="active ? '编辑联动配置' : '创建联动配置'"
        :close-on-click-modal="false"
        destroy-on-close
        @closed="reset"
    >
        <el-form label-position="top" @submit.prevent :disabled="busy">
            <div class="pair">
                <el-form-item label="业务域名" required>
                    <el-input
                        v-model.trim="form.domain"
                        placeholder="site.example.com"
                        @change="form.originSite = ''"
                    />
                </el-form-item>
                <el-form-item label="网站来源">
                    <el-select v-model="form.originSite">
                        <el-option label="内置页面" value="" />
                        <el-option
                            v-for="site in sites"
                            :key="site.id"
                            :value="site.id"
                            :label="site.domain + ' · HTTP ' + site.port"
                        />
                    </el-select>
                </el-form-item>
            </div>
            <el-form-item label="业务证书" required>
                <el-select v-model="form.certId" placeholder="选择覆盖该域名的证书" filterable>
                    <el-option
                        v-for="cert in inventory?.certificates"
                        :key="cert.id"
                        :value="cert.id"
                        :label="cert.name + ' · ' + new Date(cert.until).toLocaleDateString()"
                        :disabled="cert.until < Date.now()"
                    />
                </el-select>
                <div class="hint">
                    使用面板证书库中的当前版本。续期后重新保存配置即可换证。
                    <router-link to="/websites/ssl">管理证书</router-link>
                </div>
            </el-form-item>
            <el-form-item label="入口范围">
                <el-radio-group v-model="form.bind">
                    <el-radio-button value="local">仅本机</el-radio-button>
                    <el-radio-button value="public">全部 IPv4 接口</el-radio-button>
                </el-radio-group>
                <div class="hint" v-if="form.bind === 'public'">
                    启动时需输入业务域名确认。请单独核对防火墙和安全组。
                </div>
            </el-form-item>
            <div class="ports">
                <el-form-item v-for="item in ports" :key="item.key" :label="item.label" required>
                    <el-input-number
                        v-model="form[item.key]"
                        :min="item.key === 'frontPort' ? 443 : 1024"
                        :max="65535"
                        controls-position="right"
                    />
                </el-form-item>
            </div>
            <div class="hint">入口可选 443 或 1024 以上的空闲端口。两个回环端口仅供内部使用。</div>
            <el-divider />
            <div class="row">
                <strong>REALITY 与 XHTTP</strong>
                <el-button type="primary" link @click="generate">{{ active ? '生成新凭据' : '生成凭据' }}</el-button>
            </div>
            <p class="hint">
                {{ active ? '留空沿用已保存的值。替换后需更新对应客户端。' : '请保存生成的凭据。提交后不再显示原值。' }}
            </p>
            <el-form-item v-for="item in secrets" :key="item.key" :label="item.label" :required="!active">
                <el-input
                    v-model.trim="form[item.key]"
                    autocomplete="off"
                    :placeholder="active ? '沿用原值' : '填写或点击生成凭据'"
                    show-password
                >
                    <template #append>
                        <el-button
                            :icon="CopyDocument"
                            :disabled="!form[item.key]"
                            aria-label="复制新值"
                            @click="copy(form[item.key])"
                        />
                    </template>
                </el-input>
            </el-form-item>
            <el-collapse>
                <el-collapse-item title="密钥和运行日志">
                    <el-form-item label="REALITY 私钥">
                        <el-input
                            v-model.trim="form.privateKey"
                            show-password
                            autocomplete="off"
                            placeholder="新建时自动生成，编辑时留空沿用"
                        />
                    </el-form-item>
                    <el-form-item label="XHTTP 解密参数">
                        <el-input
                            v-model.trim="form.decryption"
                            show-password
                            autocomplete="off"
                            placeholder="默认 none，编辑时留空沿用"
                        />
                    </el-form-item>
                    <el-form-item label="日志级别">
                        <el-radio-group v-model="form.loglevel">
                            <el-radio value="warning">警告和错误</el-radio>
                            <el-radio value="error">仅错误</el-radio>
                        </el-radio-group>
                    </el-form-item>
                </el-collapse-item>
            </el-collapse>
        </el-form>
        <template #footer>
            <el-button @click="open = false" :disabled="busy">取消</el-button>
            <el-button type="primary" :loading="busy" :disabled="!canSave" @click="submit">校验配置</el-button>
        </template>
    </el-drawer>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { CopyDocument } from '@element-plus/icons-vue';
import { MsgSuccess, MsgError } from '@/utils/message';
import { initial, type Page, type Profile, type Snapshot } from './api';

const props = defineProps<{ inventory?: Page['inventory']; active?: Snapshot; busy: boolean }>();
const emit = defineEmits<{ submit: [profile: Profile] }>();
const open = defineModel<boolean>({ required: true });
const form = ref(initial());
const reset = () => {
    form.value = initial(props.active);
};
watch(open, reset);
const ports = [
    { key: 'frontPort', label: '入口 TCP' },
    { key: 'webPort', label: '网站回环' },
    { key: 'xhttpPort', label: 'XHTTP 回环' },
] as const;
const secrets = [
    { key: 'visionId', label: 'Vision UUID' },
    { key: 'xhttpId', label: 'XHTTP UUID' },
    { key: 'shortId', label: 'Short ID' },
    { key: 'path', label: 'XHTTP 路径' },
] as const;
const sites = computed(() =>
    props.inventory?.websites.filter((s) => s.domain.toLowerCase() === form.value.domain.toLowerCase()),
);
const canSave = computed(
    () =>
        !!form.value.domain && !!form.value.certId && (!!props.active || secrets.every(({ key }) => !!form.value[key])),
);
function generate() {
    form.value.visionId = crypto.randomUUID();
    form.value.xhttpId = crypto.randomUUID();
    form.value.shortId = crypto.randomUUID().replaceAll('-', '').slice(0, 16);
    form.value.path = '/' + crypto.randomUUID().replaceAll('-', '');
}
async function copy(value: string) {
    try {
        await navigator.clipboard.writeText(value);
        MsgSuccess('已复制');
    } catch {
        MsgError('请选中内容手动复制');
    }
}
function submit() {
    emit('submit', { ...form.value, domain: form.value.domain.toLowerCase() });
}
</script>
<style scoped>
.pair,
.ports,
.row {
    display: grid;
    gap: 0 14px;
    grid-template-columns: repeat(2, minmax(0, 1fr));
}
.ports {
    grid-template-columns: repeat(3, minmax(0, 1fr));
}
.ports :deep(.el-input-number) {
    width: 100%;
}
.row {
    display: flex;
    align-items: center;
    justify-content: space-between;
}
.hint {
    width: 100%;
    color: var(--el-text-color-secondary);
    font-size: 13px;
    line-height: 1.6;
    margin: 6px 0 12px;
}
.hint a {
    color: var(--el-color-primary);
}
@media (max-width: 520px) {
    .pair,
    .ports {
        grid-template-columns: 1fr;
    }
}
</style>
