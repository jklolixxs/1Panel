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
        <el-form-item label="配置目录或单个文件" required>
            <el-radio-group v-model="binding.host" @change="translate">
                <el-radio :value="false">容器内路径</el-radio>
                <el-radio :value="true">宿主机路径</el-radio>
            </el-radio-group>
            <el-input
                v-model.trim="binding.path"
                class="xray-mono"
                clearable
                :placeholder="binding.host ? '/opt/proxy/xray' : '/etc/xray 或 /etc/xray/config.json'"
            />
            <div class="hint">输入绝对路径或选择下方目录。检查时会列出目录下的 JSON 和 JSONC 文件。</div>
        </el-form-item>
        <div v-for="dir in selected?.directories" :key="dir.destination" class="dir-choice">
            <div>
                <strong class="wrap">
                    <code>{{ dir.source }}</code>
                    →
                    <code>{{ dir.destination }}</code>
                </strong>
                <div class="hint">
                    {{ dir.individual ? '逐个挂载' : '启动参数指定' }} · {{ dir.count }} 个文件参与检测
                </div>
            </div>
            <el-button type="primary" link @click="selectDirectory(dir)">检查整个目录</el-button>
        </div>
        <details v-if="selected?.mounts.length" :open="!selected.directories?.length" class="mounts">
            <summary>查看挂载明细（{{ selected.mounts.length }}）</summary>
            <el-table :data="selected.mounts" size="small">
                <el-table-column label="宿主机路径" min-width="165">
                    <template #default="{ row }">
                        <code class="wrap">{{ row.source }}</code>
                    </template>
                </el-table-column>
                <el-table-column label="容器内路径" min-width="140">
                    <template #default="{ row }">
                        <code class="wrap">{{ row.destination }}</code>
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
        </details>
        <div v-if="result" class="binding-preview">
            <el-alert
                :closable="false"
                type="success"
                show-icon
                :title="'已识别 ' + result.files.length + ' 个配置文件'"
            />
            <div v-if="!result.grouped" class="hint wrap">
                <code>{{ result.hostPath }}</code>
                →
                <code>{{ result.path }}</code>
            </div>
            <div v-if="page.active && page.binding.id !== result.id" class="hint">
                仅在原容器已移除、挂载路径和联动入站未变时，可保留现有联动。重新关联后请核对本机 443。
            </div>
            <div v-if="result.directBind" class="hint">这是单文件挂载。保存后需重启容器以重新挂载文件。</div>
            <FileList :workspace="result" preview />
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
import FileList from './file-list.vue';
import { preferredPath, translatedPath, containingDirectory } from './directory';
import { post, confirm, stateName, type Binding, type Page, type Workspace, type ConfigDirectory } from './api';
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
    binding.path = preferredPath(selected.value);
}
function useMount(row: { source: string; destination: string }) {
    const p =
        selected.value?.paths.find(
            (v) => v === row.destination || (v.startsWith(row.destination + '/') && !/\.jsonc?$/.test(v)),
        ) || row.destination;
    binding.path = binding.host ? row.source + p.slice(row.destination.length) : p;
}
function selectDirectory(dir: ConfigDirectory) {
    binding.path = binding.host ? dir.source : dir.destination;
    inspect();
}
if (!selected.value) {
    binding.id = candidates.value.length === 1 ? candidates.value[0].id : '';
    choose();
} else if (props.page.workspace?.single && !props.page.active) {
    const dir = containingDirectory(selected.value, binding.path);
    if (dir) binding.path = dir;
}
function translate() {
    binding.path = translatedPath(selected.value, binding.path, binding.host);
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
    margin: 14px 0 18px;
}
summary {
    cursor: pointer;
    color: var(--el-color-primary);
    font-size: 13px;
    margin-bottom: 10px;
}
.dir-choice {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    flex-wrap: wrap;
    padding: 12px 14px;
    background: var(--el-fill-color-light);
    border-radius: 4px;
    margin-bottom: 10px;
}
.binding-preview {
    margin-bottom: 18px;
}
</style>
