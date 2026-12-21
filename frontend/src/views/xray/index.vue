<template>
    <div class="xray" v-loading="loading">
        <LayoutContent title="Xray">
            <template #leftToolBar>
                <strong class="heading">Xray</strong>
                <template v-if="current">
                    <el-tag :type="current.state === 'running' ? 'success' : 'info'">
                        {{ stateName(current.state) }}
                    </el-tag>
                    <span class="wrap">{{ current.name }}</span>
                    <span class="muted wrap">{{ current.image }}</span>
                </template>
                <el-tag v-else type="info">未关联</el-tag>
            </template>
            <template #rightToolBar>
                <el-button v-if="page?.workspace" @click="change">{{ binding ? '返回配置' : '更换关联' }}</el-button>
                <el-button v-if="current && page?.workspace && !binding" :loading="restarting" @click="restart">
                    重启容器
                </el-button>
                <el-button :icon="Refresh" circle aria-label="刷新状态" title="刷新状态" @click="reload" />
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
                    <el-tab-pane label="配置文件" name="files">
                        <template v-if="page">
                            <template v-if="binding || !workspace">
                                <h3>关联已有 Docker 容器</h3>
                                <Bind :key="version" :page="page" @cancel="binding = false" @done="bound" />
                            </template>
                            <template v-else>
                                <div class="path-strip">
                                    <div>
                                        <span class="muted">宿主机</span>
                                        <code>{{ workspace.hostPath }}</code>
                                    </div>
                                    <el-icon aria-hidden="true"><Right /></el-icon>
                                    <div>
                                        <span class="muted">容器内</span>
                                        <code>{{ workspace.path }}</code>
                                        <el-tag size="small" type="info">
                                            {{ workspace.readOnly ? '只读挂载' : '读写挂载' }}
                                        </el-tag>
                                    </div>
                                </div>
                                <div class="buttons toolbar">
                                    <el-button v-if="!workspace.single" type="primary" @click="create">
                                        新建配置
                                    </el-button>
                                    <el-button
                                        :type="workspace.single ? 'primary' : 'default'"
                                        @click="tab = 'generate'"
                                    >
                                        生成配置
                                    </el-button>
                                    <span class="hint">直接编辑宿主机文件。保存后请单独确认重启。</span>
                                </div>
                                <div class="buttons suggestion" v-if="created && created.token === workspace.token">
                                    <span class="hint wrap">已创建 {{ created.name }}，容器尚未重启。</span>
                                    <el-button type="primary" link @click="linkGenerated">
                                        用此文件联动 OpenResty
                                    </el-button>
                                    <el-button link @click="created = undefined">关闭</el-button>
                                </div>
                                <el-table
                                    :data="workspace.files"
                                    empty-text="未找到配置文件，可新建文件或更换路径"
                                    row-key="name"
                                >
                                    <el-table-column label="文件名" min-width="232">
                                        <template #default="{ row }">
                                            <el-button type="primary" link class="file-name" @click="open(row)">
                                                {{ row.name }}
                                            </el-button>
                                        </template>
                                    </el-table-column>
                                    <el-table-column label="大小" min-width="94">
                                        <template #default="{ row }">
                                            {{
                                                row.size < 1024 ? row.size + ' B' : (row.size / 1024).toFixed(1) + ' KB'
                                            }}
                                        </template>
                                    </el-table-column>
                                    <el-table-column label="最后修改" min-width="176">
                                        <template #default="{ row }">{{ time(row.modified) }}</template>
                                    </el-table-column>
                                    <el-table-column label="备份" width="96">
                                        <template #default="{ row }">{{ row.backup ? '可恢复' : '—' }}</template>
                                    </el-table-column>
                                    <el-table-column label="操作" fixed="right" width="140">
                                        <template #default="{ row }">
                                            <el-button type="primary" link @click="open(row)">编辑</el-button>
                                            <el-button type="primary" v-if="row.backup" link @click="open(row, true)">
                                                恢复上一版
                                            </el-button>
                                        </template>
                                    </el-table-column>
                                </el-table>
                                <p v-if="workspace.directBind" class="hint">
                                    单文件挂载在容器重启后重新加载。若仍为旧版本，请通过原 Compose 项目重新创建容器。
                                </p>
                            </template>
                        </template>
                    </el-tab-pane>
                    <el-tab-pane label="配置生成" name="generate" lazy>
                        <Generator :workspace="workspace" @saved="generated" />
                    </el-tab-pane>
                    <el-tab-pane label="OpenResty 联动" name="web" lazy>
                        <Gateway
                            v-if="page"
                            :key="version"
                            :page="page"
                            :preset="gatewayFile"
                            @reload="reload"
                            @files="tab = 'files'"
                        />
                    </el-tab-pane>
                </el-tabs>
            </template>
        </LayoutContent>
        <el-drawer
            v-model="editing"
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
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue';
import { onBeforeRouteLeave } from 'vue-router';
import { Refresh, Right } from '@element-plus/icons-vue';
import CodemirrorPro from '@/components/codemirror-pro/index.vue';
import { MsgSuccess } from '@/utils/message';
import { confirm, download, overview, post, stateName, time, type Page, type ConfigFile, type Document } from './api';
import Bind from './bind.vue';
import Generator from './generator.vue';
import Gateway from './gateway.vue';

const tab = ref('files');
const page = ref<Page>();
const version = ref(0);
const created = ref<{ token: string; name: string }>();
const gatewayFile = ref('');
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
async function reload() {
    loading.value = true;
    gatewayFile.value = '';
    created.value = undefined;
    try {
        page.value = (await overview()).data;
        error.value = '';
        version.value++;
    } catch {
        error.value = '无法加载 Xray 信息，请核对管理员权限和当前节点。';
        page.value = undefined;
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
    tab.value = 'files';
    await bound();
    if (workspace.value?.token === token && workspace.value.files.some((f) => f.name === name)) {
        created.value = { name, token };
    }
}
function linkGenerated() {
    if (!created.value || created.value.token !== workspace.value?.token) return;
    gatewayFile.value = created.value.name;
    created.value = undefined;
    version.value++;
    tab.value = 'web';
}
async function restart() {
    if (!current.value || !workspace.value || restarting.value) return;
    const revision = workspace.value.token;
    if (
        !(await confirm(
            '重启 Xray 容器',
            '将重启 ' +
                current.value.name +
                ' 并加载启动命令所指定的全部配置。现有连接会中断，请先确认各文件的端口和入站标签没有冲突。',
            '确认重启',
        ))
    )
        return;
    restarting.value = true;
    try {
        await post('restart', { revision });
        MsgSuccess('容器已重启，当前状态为运行中');
    } finally {
        restarting.value = false;
        await reload();
    }
}
async function open(file: ConfigFile, restore = false) {
    if (!workspace.value || loading.value) return;
    const token = workspace.value.token;
    const name = file.name;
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
    reset();
    edit.content = '{\n  \n}\n';
    edit.token = workspace.value!.token;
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
        await reload();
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
});
onBeforeUnmount(() => window.removeEventListener('beforeunload', protect));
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
.xray :deep(.buttons),
.path-strip,
.path-strip > div {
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
    margin: 10px 0 22px;
}
.path-strip {
    background: var(--el-fill-color-lighter);
    padding: 14px 16px;
    gap: 18px;
    border-radius: 4px;
}
.path-strip > div {
    min-width: 0;
}
.path-strip code {
    font-size: 13px;
}
.toolbar {
    margin: 18px 0;
}
.suggestion {
    padding: 8px 12px;
    margin-bottom: 12px;
    background: var(--el-color-primary-light-9);
    border-radius: 4px;
}
.file-name {
    max-width: 100%;
    white-space: normal;
    text-align: left;
    overflow-wrap: anywhere;
}
.xray :deep(.pair) {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    column-gap: 16px;
}
.xray :deep(.el-tabs__item) {
    font-size: 14px;
}
@media (max-width: 650px) {
    .xray :deep(.pair) {
        grid-template-columns: 1fr;
    }
    .path-strip {
        align-items: flex-start;
        flex-direction: column;
        gap: 8px;
    }
    .path-strip > .el-icon {
        display: none;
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
