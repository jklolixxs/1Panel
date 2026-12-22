<template>
    <el-form label-position="top" class="bind-form" :disabled="busy" @submit.prevent="inspect">
        <el-form-item label="Xray 容器" required>
            <el-select v-model="binding.id" filterable placeholder="选择本机 Docker 容器" @change="choose">
                <el-option
                    v-for="c of candidates"
                    :key="c.id"
                    :value="c.id"
                    :label="c.name + ' · ' + c.image + ' · ' + stateName(c.state)"
                />
            </el-select>
            <div v-if="!candidates.length" class="hint">
                未检测到 Xray 容器。请检查 Docker、镜像名称和启动命令后刷新。
            </div>
            <div v-else-if="!binding.id" class="hint">检测到多个 Xray 容器，请选择要管理的服务端。</div>
        </el-form-item>
        <el-form-item label="配置文件或目录" required>
            <el-radio-group v-model="binding.host" @change="translate">
                <el-radio :value="false">容器内路径</el-radio>
                <el-radio :value="true">宿主机路径</el-radio>
            </el-radio-group>
            <el-input
                v-model.trim="binding.path"
                clearable
                :placeholder="binding.host ? '/opt/proxy/xray' : '/etc/xray 或 /etc/xray/config.json'"
            />
            <div class="hint">可手动输入绝对路径，或选择下方的挂载。目录会列出其中的 JSON 和 JSONC 文件。</div>
        </el-form-item>
        <el-table v-if="selected?.mounts.length" :data="selected.mounts" class="mounts" size="small">
            <el-table-column label="宿主机路径" min-width="165">
                <template #default="{ row }">
                    <span class="wrap">{{ row.source }}</span>
                </template>
            </el-table-column>
            <el-table-column label="容器内路径" min-width="140">
                <template #default="{ row }">
                    <span class="wrap">{{ row.destination }}</span>
                </template>
            </el-table-column>
            <el-table-column label="权限" width="60">
                <template #default="{ row }">{{ row.rw ? '读写' : '只读' }}</template>
            </el-table-column>
            <el-table-column width="58" fixed="right">
                <template #default="{ row }">
                    <el-button link type="primary" @click="useMount(row)">选择</el-button>
                </template>
            </el-table-column>
        </el-table>
        <div v-if="result" class="binding-preview">
            <el-alert
                :closable="false"
                type="success"
                show-icon
                :title="'已识别 ' + result.files.length + ' 个配置文件'"
            />
            <div class="hint wrap">{{ result.hostPath }} → {{ result.path }}</div>
            <div v-if="page.active && page.binding.id !== result.id" class="hint">
                仅在原容器已移除、挂载路径和联动入站未变时，可保留现有联动。重新关联后请核对本机 443。
            </div>
            <div v-if="result.directBind" class="hint">这是单文件挂载。保存后需重启容器以重新挂载文件。</div>
            <div class="hint wrap">{{ result.files.map((f) => f.name).join('、') }}</div>
        </div>
        <div class="buttons">
            <el-button
                :type="result ? 'default' : 'primary'"
                native-type="submit"
                :loading="busy"
                :disabled="!binding.id || !binding.path"
            >
                检查路径
            </el-button>
            <el-button type="primary" v-if="result" @click="save">确认关联</el-button>
            <el-button v-if="page.workspace" @click="$emit('cancel')">取消</el-button>
            <el-button v-if="page.binding.id && !page.active" type="danger" link @click="unbind">
                解除容器关联
            </el-button>
        </div>
        <p class="hint">关联只记录容器和路径，不写入配置，也不会重启容器。</p>
    </el-form>
</template>
<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue';
import { MsgSuccess } from '@/utils/message';
import { post, confirm, stateName, type Binding, type Page, type Workspace } from './api';
const props = defineProps<{ page: Page }>();
const emit = defineEmits<{ cancel: []; done: [] }>();
const candidates = computed(() => props.page.containers.filter((c) => c.kind === 'xray'));
const binding = reactive<Binding>({ ...props.page.binding });
const selected = computed(() => candidates.value.find((c) => c.id === binding.id));
const result = ref<Workspace>();
const busy = ref(false);
watch(
    binding,
    () => {
        result.value = undefined;
    },
    { flush: 'sync' },
);
function choose() {
    binding.host = false;
    binding.path = selected.value?.paths[0] || selected.value?.mounts[0]?.destination || '';
}
function useMount(row: { source: string; destination: string }) {
    const p =
        selected.value?.paths.find((value) => value === row.destination || value.startsWith(row.destination + '/')) ||
        row.destination;
    binding.path = binding.host ? row.source + p.slice(row.destination.length) : p;
}
if (!selected.value) {
    binding.id = candidates.value.length === 1 ? candidates.value[0].id : '';
    choose();
}
function translate() {
    const from = binding.host ? 'destination' : 'source',
        to = binding.host ? 'source' : 'destination';
    const m = selected.value?.mounts
        .filter((it) => binding.path === it[from] || binding.path.startsWith(it[from] + '/'))
        .sort((a, b) => b[from].length - a[from].length)[0];
    binding.path = m ? m[to] + binding.path.slice(m[from].length) : '';
}
async function inspect() {
    if (busy.value || !binding.id || !binding.path) return;
    busy.value = true;
    result.value = undefined;
    try {
        result.value = await post<Workspace>('inspect', { binding });
    } finally {
        busy.value = false;
    }
}
async function save() {
    if (!result.value || busy.value) return;
    busy.value = true;
    try {
        await post('bind', { binding, revision: result.value.token, snapshot: props.page.active?.revision });
        MsgSuccess('已关联 Xray 容器');
        emit('done');
    } finally {
        busy.value = false;
    }
}
async function unbind() {
    if (
        busy.value ||
        !(await confirm('解除容器关联', '仅清除面板记录的容器和路径。配置文件、备份和容器均保留。', '确认解除关联'))
    )
        return;
    busy.value = true;
    try {
        await post('unbind', { binding: props.page.binding });
        MsgSuccess('已解除容器关联');
        emit('done');
    } finally {
        busy.value = false;
    }
}
</script>
<style scoped>
.bind-form {
    max-width: 760px;
}
.mounts {
    margin-bottom: 18px;
}
.binding-preview {
    margin-bottom: 18px;
}
</style>
