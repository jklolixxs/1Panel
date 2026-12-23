<template>
    <div class="xray" v-loading="loading">
        <LayoutContent title="Xray">
            <template #leftToolBar>
                <div class="buttons">
                    <strong class="heading">Xray</strong>
                    <template v-if="current">
                        <el-tag :type="current.state === 'running' ? 'success' : 'info'">
                            {{ stateName(current.state) }}
                        </el-tag>
                        <span class="wrap">{{ current.name }}</span>
                        <span class="muted wrap">{{ current.image }}</span>
                    </template>
                    <el-tag v-else type="info">未关联</el-tag>
                </div>
            </template>
            <template #rightToolBar>
                <div class="buttons">
                    <el-button v-if="page?.workspace" @click="change">
                        {{ binding ? '返回状态' : '更换关联' }}
                    </el-button>
                    <el-button v-if="current && page?.workspace && !binding" :loading="restarting" @click="restart">
                        重启容器
                    </el-button>
                    <el-button :icon="Refresh" circle aria-label="刷新状态" title="刷新状态" @click="reload()" />
                </div>
            </template>
            <template #main>
                <el-alert
                    v-if="error || page?.warning"
                    :title="error || page?.warning"
                    :closable="false"
                    type="warning"
                    show-icon
                />
                <el-tabs v-model="tab">
                    <el-tab-pane label="检测状态" name="files">
                        <template v-if="page">
                            <template v-if="binding || !workspace">
                                <h3>关联已有 Docker 容器</h3>
                                <p class="hint">
                                    使用你自己部署的 Xray。面板不会安装或升级内核。未关联也可以
                                    <el-button type="primary" link @click="tab = 'generate'">生成并下载配置</el-button>
                                    。
                                </p>
                                <Bind :key="version" :page="page" @cancel="binding = false" @done="bound" />
                            </template>
                            <template v-else>
                                <Status
                                    :page="page"
                                    :current="current"
                                    :recent="created?.name"
                                    :sync-error="syncError"
                                    @directory="change"
                                    @refresh="reload()"
                                    :checking="checking"
                                    :can-check="canCheck"
                                    :verified-file="verifiedFile"
                                    @create="create"
                                    @check="checkFile"
                                    @restore="open($event, true)"
                                    @link-node="linkNode"
                                    @generate="tab = 'generate'"
                                    @gateway="tab = 'web'"
                                    @edit="open"
                                >
                                    <div class="buttons suggestion" v-if="created && created.token === workspace.token">
                                        <span class="hint wrap">
                                            已创建 {{ created.name }}，{{
                                                workspace.grouped
                                                    ? '已保存到宿主机，尚未加入容器配置。'
                                                    : '容器尚未重启。'
                                            }}
                                        </span>
                                        <el-button type="primary" link v-if="createdCanLink" @click="linkGenerated">
                                            用此文件联动 OpenResty
                                        </el-button>
                                        <el-button link @click="created = undefined">关闭</el-button>
                                    </div>
                                </Status>
                            </template>
                        </template>
                    </el-tab-pane>
                    <el-tab-pane label="配置生成" name="generate" lazy>
                        <Generator
                            v-if="page"
                            :page="page"
                            @saved="generated"
                            @draft="previewDraft"
                            @clear-draft="draft = undefined"
                        />
                    </el-tab-pane>
                    <el-tab-pane label="OpenResty 联动" name="web" lazy>
                        <Gateway
                            v-if="page"
                            :key="[workspace?.token, selectionVersion].join('/')"
                            :page="page"
                            :preset="gatewayNode"
                            :draft="draft"
                            :visible="tab === 'web'"
                            @generate="tab = 'generate'"
                            @reload="reload"
                            @files="tab = 'files'"
                        />
                    </el-tab-pane>
                </el-tabs>
            </template>
        </LayoutContent>
        <el-drawer
            v-model="editing"
            class="xray-editor"
            :title="edit.revision ? '编辑配置' : '新建配置'"
            size="min(900px, 100%)"
            destroy-on-close
            :close-on-click-modal="false"
            :before-close="close"
            @closed="reset"
        >
            <el-input
                v-if="!edit.revision"
                v-model.trim="edit.name"
                placeholder="文件名，例如 10_inbounds.json"
                class="filename"
            />
            <p v-else class="wrap">{{ edit.name }}</p>
            <p class="hint">支持 JSON 和 JSONC，可保留 //、# 和块注释。保存前检查语法并备份原文件，单文件上限 2 MB。</p>
            <el-alert
                v-if="plain"
                type="warning"
                show-icon
                :closable="false"
                title="当前面板使用 HTTP。配置可能包含密钥，请仅在可信网络中操作。"
            />
            <CodemirrorPro
                v-if="editing"
                v-model="edit.content"
                mode="javascript"
                :height-diff="284"
                :min-height="240"
                :line-wrapping="true"
            />
            <template #footer>
                <div class="buttons end">
                    <el-button :disabled="saving" @click="close(() => (editing = false))">取消</el-button>
                    <el-button @click="download(edit.content, edit.name || 'config.json')">下载</el-button>
                    <el-button type="primary" :loading="saving" :disabled="!edit.name || !dirty" @click="save">
                        保存文件
                    </el-button>
                </div>
            </template>
        </el-drawer>
    </div>
</template>
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, onActivated, onDeactivated, reactive, ref, watch } from 'vue';
import { changedFiles } from './directory';
import { onBeforeRouteLeave } from 'vue-router';
import { Refresh } from '@element-plus/icons-vue';
import Status from './status.vue';
import CodemirrorPro from '@/components/codemirror-pro/index.vue';
import { MsgSuccess } from '@/utils/message';
import {
    confirm,
    download,
    overview,
    listFiles,
    post,
    stateName,
    type Draft,
    type Page,
    type ConfigFile,
    type Document,
    type NodeRef,
} from './api';
import Bind from './bind.vue';
import Generator from './generator.vue';
import Gateway from './gateway.vue';

const tab = ref('files');
const checking = ref('');
const checked = ref<Record<string, string>>({});
const checkedKey = (file: ConfigFile) =>
    [workspace.value?.token, page.value?.report?.revision, file.modified].join('/');
const verifiedFile = (file: ConfigFile) => checked.value[file.name] === checkedKey(file);
const draft = ref<Draft>();
const offlineFiles = computed(() => {
    const seen = new Set<string>(),
        skipped = new Set<string>();
    for (const n of page.value?.report?.nodes || []) {
        if (n.offline || seen.has(n.file)) skipped.add(n.file);
        seen.add(n.file);
    }
    return skipped;
});
const canCheck = (name: string) =>
    current.value?.state === 'running' &&
    !offlineFiles.value.has(name) &&
    !!workspace.value?.files.some((file) => file.name === name && !file.pending);
const createdCanLink = computed(() => page.value?.report?.nodes.some((n) => n.file === created.value?.name && n.role));
function previewDraft(value: Draft) {
    draft.value = value;
    gatewayNode.value = undefined;
    selectionVersion.value++;
    tab.value = 'web';
}
async function checkFile(name: string) {
    if (!workspace.value || checking.value || !canCheck(name)) return;
    const token = workspace.value.token;
    const inspected = workspace.value.files.find((item) => item.name === name)!;
    const key = checkedKey(inspected);
    checking.value = name;
    try {
        await post('check', { edit: { token, name } });
        const file = workspace.value?.files.find((item) => item.name === name);
        if (file && checkedKey(file) === key) checked.value[name] = key;
        MsgSuccess(name + ' 已通过容器内核单文件校验');
    } finally {
        checking.value = '';
    }
}

const page = ref<Page>();
const version = ref(0);
const selectionVersion = ref(0);
const created = ref<{ token: string; name: string }>();
const gatewayNode = ref<NodeRef>();
const error = ref('');
const loading = ref(false),
    binding = ref(false),
    restarting = ref(false),
    editing = ref(false),
    saving = ref(false);
const workspace = computed(() => page.value?.workspace);
const current = computed(() => page.value?.containers.find((c) => c.id === page.value.binding.id));
const plain = location.protocol === 'http:';
const edit = reactive({ name: '', revision: '', content: '', token: '' });
const original = ref('');
const dirty = computed(() => editing.value && original.value !== edit.content);
const reset = () => {
    Object.assign(edit, { name: '', content: '', revision: '', token: '' });
    original.value = '';
};
const syncError = ref(false);
let timer: ReturnType<typeof setInterval> | undefined;
let syncing = false;
let refreshId = 0;
const canSync = () =>
    timer !== undefined &&
    !document.hidden &&
    tab.value === 'files' &&
    !loading.value &&
    !binding.value &&
    !editing.value &&
    !saving.value &&
    !restarting.value &&
    !checking.value &&
    workspace.value &&
    !workspace.value.single;
async function syncFiles() {
    if (syncing || !canSync()) return;
    const snapshot = workspace.value;
    const id = refreshId;
    const valid = () => id === refreshId && canSync() && snapshot === workspace.value;
    syncing = true;
    try {
        const fresh = (await listFiles()).data;
        if (!valid() || !snapshot) return;
        if (changedFiles(snapshot, fresh)) {
            const next = (await overview(true)).data;
            if (!valid()) return;
            if (next.inventoryError && page.value?.inventory) next.inventory = page.value.inventory;
            page.value = next;
            if (
                created.value &&
                (next.workspace?.token !== created.value.token ||
                    !next.workspace.files.some((f) => f.name === created.value?.name))
            )
                created.value = undefined;
            error.value = '';
        }
        syncError.value = false;
    } catch {
        if (valid()) syncError.value = true;
    } finally {
        syncing = false;
    }
}
function startSync() {
    if (timer !== undefined) return;
    timer = setInterval(syncFiles, 10000);
    document.addEventListener('visibilitychange', syncFiles);
    window.addEventListener('focus', syncFiles);
    syncFiles();
}
function stopSync() {
    if (timer !== undefined) clearInterval(timer);
    timer = undefined;
    refreshId++;
    document.removeEventListener('visibilitychange', syncFiles);
    window.removeEventListener('focus', syncFiles);
}
watch([tab, editing, binding], () => {
    if (!loading.value) syncFiles();
});
onActivated(startSync);
onDeactivated(stopSync);
async function reload() {
    refreshId++;
    loading.value = true;
    created.value = undefined;
    try {
        const fresh = (await overview()).data;
        if (fresh.inventoryError && page.value?.inventory) fresh.inventory = page.value.inventory;
        page.value = fresh;
        syncError.value = false;
        error.value = '';
        version.value++;
    } catch {
        error.value = '无法加载 Xray 信息，请核对管理员权限和当前节点。';
        if (page.value) page.value.inventoryError = true;
    } finally {
        loading.value = false;
    }
}
function change() {
    tab.value = 'files';
    binding.value = !binding.value;
}
async function bound() {
    binding.value = false;
    await reload();
}
async function generated(name: string, token: string) {
    draft.value = undefined;
    tab.value = 'files';
    await bound();
    if (workspace.value?.token === token && workspace.value.files.some((f) => f.name === name)) {
        created.value = { name, token };
    }
}
function linkGenerated() {
    if (!created.value || created.value.token !== workspace.value?.token) return;
    const node = page.value?.report?.nodes.find((n) => n.file === created.value?.name && n.role);
    if (node) linkNode(node);
    created.value = undefined;
}
function linkNode({ file, tag }: NodeRef) {
    draft.value = undefined;
    gatewayNode.value = { file, tag };
    selectionVersion.value++;
    tab.value = 'web';
}
async function restart() {
    if (!current.value || !workspace.value || restarting.value) return;
    const revision = workspace.value.token;
    const snapshot = page.value?.report?.revision;
    if (
        !(await confirm(
            '重启 Xray 容器',
            '将重启 ' +
                current.value.name +
                ' 并加载启动命令所指定的全部配置。现有连接会中断，请先确认各文件的端口和入站标签没有冲突。' +
                (page.value?.newEntry
                    ? '若容器未保持运行，将撤回未被修改的新增入口 ' + page.value.newEntry + ' 并保留备份。'
                    : '') +
                (page.value?.active?.hosts?.length ? '重启后还会核对已联动的网站入口。' : ''),
            '确认重启',
        ))
    )
        return;
    restarting.value = true;
    try {
        await post('restart', { revision, snapshot });
        MsgSuccess('容器已重启，当前状态为运行中');
    } finally {
        restarting.value = false;
        await reload();
    }
}
async function open(file: ConfigFile | string, restore = false) {
    if (!workspace.value || loading.value) return;
    const token = workspace.value.token;
    const name = typeof file === 'string' ? file : file.name;
    if (
        restore &&
        !(await confirm(
            '恢复上一版',
            '将用最近的备份替换 ' + name + '，并把当前文件保留为新的备份。容器不会重启。',
            '确认恢复',
        ))
    )
        return;
    loading.value = true;
    try {
        const doc = await post<Document>('read', { edit: { name, token } });
        if (restore) {
            await post('restore', { edit: { name, token, revision: doc.revision } });
            MsgSuccess('已恢复文件，容器未重启');
            await reload();
            return;
        }
        Object.assign(edit, { name, token, ...doc });
        original.value = doc.content;
        editing.value = true;
    } finally {
        loading.value = false;
    }
}
function create() {
    if (!workspace.value || workspace.value.single || workspace.value.grouped) return;
    reset();
    edit.content = '{\n  \n}\n';
    edit.token = workspace.value.token;
    editing.value = true;
}
async function save() {
    if (
        saving.value ||
        !dirty.value ||
        !(await confirm(
            '保存配置文件',
            '仅写入 ' +
                edit.name +
                '。' +
                (edit.revision ? '原文件会保留一份备份。' : '不会覆盖同名文件。') +
                '容器不会自动重启。',
            '确认保存',
        ))
    )
        return;
    saving.value = true;
    try {
        await post('save', { edit });
        MsgSuccess('配置文件已保存，容器未重启');
        editing.value = false;
        if (!edit.revision) await generated(edit.name, edit.token);
        else await reload();
    } finally {
        saving.value = false;
    }
}
const mayLeave = async () =>
    !saving.value && (!dirty.value || (await confirm('放弃修改', '当前编辑的内容尚未保存。', '放弃修改')));
async function close(done: () => void) {
    if (await mayLeave()) done();
}
function protect(e: BeforeUnloadEvent) {
    if (dirty.value) {
        e.preventDefault();
        e.returnValue = true;
    }
}
onBeforeRouteLeave(mayLeave);
onMounted(() => {
    window.addEventListener('beforeunload', protect);
    reload();
    startSync();
});
onBeforeUnmount(() => {
    stopSync();
    window.removeEventListener('beforeunload', protect);
});
</script>
<style scoped>
.heading {
    font-size: 16px;
    line-height: 1.25;
    border-inline-start: 4px solid var(--el-color-primary);
    padding-inline-start: 10px;
    margin-inline-end: 4px;
}
.xray :deep(.hint),
.muted {
    color: var(--el-text-color-regular);
    font-size: 13px;
    line-height: 1.65;
}
.xray :deep(.wrap),
code {
    overflow-wrap: anywhere;
    white-space: normal;
}
.xray :deep(.buttons) {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    align-items: center;
}
.xray :deep(.buttons .el-button) {
    margin: 0;
}
.end {
    justify-content: flex-end;
}
.xray :deep(.el-alert) {
    margin: 10px 0 16px;
}
.xray :deep(h3) {
    font-size: 15px;
    font-weight: 600;
}
.suggestion {
    padding: 8px 12px;
    margin-bottom: 12px;
    background: var(--el-color-primary-light-9);
    border-radius: 4px;
}
.xray :deep(.pair) {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    column-gap: 16px;
}
.xray :deep(.el-tabs__item) {
    font-size: 14px;
}
.xray :deep(.el-tabs__content) {
    overflow: visible;
}
@media (max-width: 650px) {
    .xray :deep(.pair) {
        grid-template-columns: 1fr;
    }
    .xray :deep(.el-tabs__item) {
        padding: 0 9px;
        font-size: 13px;
    }
    .xray :deep(.el-tabs__item:nth-child(2)) {
        padding-left: 0;
    }
}
</style>
<style src="./theme.css"></style>
