<template>
    <div v-loading="busy">
        <div v-if="!sites.length" class="op-empty">
            <h3>暂无可检查的静态站点</h3>
            <p>创建静态网站并发布可信文件后，在此建立首份基线。基线保存在网站目录外，供后续比对与恢复。</p>
            <el-button type="primary" @click="router.push('/websites')">打开网站管理</el-button>
        </div>
        <template v-else>
            <div class="op-row">
                <div class="op-actions">
                    <el-select v-model="site" aria-label="选择静态网站" filterable :disabled="busy" @change="clear">
                        <el-option v-for="s in sites" :key="s.id" :label="s.domain" :value="s.id" />
                    </el-select>
                    <el-button type="primary" :icon="Search" @click="scan">立即检查</el-button>
                </div>
                <el-button v-if="result" @click="baseline">{{ result.baseline ? '更新基线' : '建立基线' }}</el-button>
            </div>
            <el-alert
                v-if="notice?.problem"
                title="上次检查未完成，请重新检查站点目录和访问权限。"
                type="warning"
                :closable="false"
                show-icon
                class="op-block"
            />
            <p v-if="!result" class="op-block tinted">
                {{
                    notice
                        ? '上次检查于 ' +
                          time(notice.last) +
                          '，发现 ' +
                          notice.changes +
                          ' 项变化。点击“立即检查”获取最新结果。'
                        : '该站点尚未建立基线。先检查现有文件，确认来源可信后再保存基线。'
                }}
            </p>
            <template v-if="result">
                <div class="op-metrics">
                    <div class="op-metric">
                        <span>检查文件</span>
                        <strong>{{ num(result.files) }}</strong>
                        <small>{{ bytes(result.bytes) }}</small>
                    </div>
                    <div class="op-metric">
                        <span>与基线不同</span>
                        <strong :class="{ warn: result.differences.length }">
                            {{ result.baseline ? num(result.differences.length) : '—' }}
                        </strong>
                        <small>检查于 {{ time(result.now) }}</small>
                    </div>
                    <div class="op-metric">
                        <span>跳过的文件或目录</span>
                        <strong>{{ num(result.skipped) }}</strong>
                        <small>不计入变更记录</small>
                    </div>
                </div>
                <div class="op-block">
                    <h3>{{ result.baseline ? '基线 · ' + time(result.baseline) : '当前站点尚未建立基线' }}</h3>
                    <el-table
                        v-if="result.baseline"
                        :data="result.differences"
                        empty-text="本次检查范围内，文件与基线一致。"
                        row-key="file"
                        max-height="540"
                    >
                        <el-table-column label="相对路径" min-width="205">
                            <template #default="{ row }">
                                <span class="mono">{{ row.file }}</span>
                            </template>
                        </el-table-column>
                        <el-table-column label="变化" min-width="84">
                            <template #default="{ row }">{{ titles[row.kind] }}</template>
                        </el-table-column>
                        <el-table-column label="大小" min-width="100">
                            <template #default="{ row }">{{ bytes(row.size) }}</template>
                        </el-table-column>
                        <el-table-column label="操作" min-width="124">
                            <template #default="{ row }">
                                <el-button v-if="row.canRestore" link type="primary" @click="restore(row.file)">
                                    恢复基线文件
                                </el-button>
                                <small v-else>请人工核对</small>
                            </template>
                        </el-table-column>
                    </el-table>
                </div>
            </template>
            <div class="op-block tinted">
                <h3>检查范围</h3>
                <p>
                    每站最多 3,000 个文件、64 MiB，单文件上限 8
                    MiB。跳过上传、缓存、日志、依赖、版本库和验证目录，以及链接、特殊文件、.env、.key、.pem。
                </p>
                <p>
                    此功能检测变化并提供单文件恢复。它不会锁定文件、阻止写入或删除新增文件。基线不等同于完整网站备份。
                </p>
            </div>
        </template>
    </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRouter } from 'vue-router';
import { ElMessageBox } from 'element-plus';
import { Search } from '@element-plus/icons-vue';
import { MsgSuccess } from '@/utils/message';
import { inspect, bytes, num, time, type Report, type Inspection } from './api';
const props = defineProps<{ report: Report }>();
const router = useRouter();
const sites = computed(() => props.report.traffic.sites.filter((s) => s.type === 'static'));
const site = ref(sites.value[0]?.id);
const selected = computed(() => sites.value.find((s) => s.id === site.value));
const notice = computed(() => props.report.integrity.find((n) => n.site === site.value));
const titles: Record<string, string> = { added: '新增', changed: '已修改', missing: '缺失' };
const result = ref<Inspection>();
const busy = ref(false);
const clear = () => {
    result.value = undefined;
};
async function perform(action: string, file = '') {
    if (!site.value || busy.value) return;
    busy.value = true;
    try {
        result.value = (await inspect(site.value, action, result.value?.revision || '', file)).data;
        if (action !== 'scan') MsgSuccess(action === 'restore' ? '已恢复并重新检查' : '基线已保存');
    } catch {
        clear();
    } finally {
        busy.value = false;
    }
}
const scan = () => perform('scan');
async function ask(message: string, label: string) {
    return ElMessageBox.confirm(message, label, {
        type: 'warning',
        confirmButtonText: '确认' + label,
        cancelButtonText: '取消',
    })
        .then(() => true)
        .catch(() => false);
}
async function baseline() {
    if (!result.value) return;
    const label = result.value.baseline ? '更新基线' : '建立基线';
    if (
        await ask(
            '将 ' +
                selected.value?.domain +
                ' 当前的 ' +
                result.value.files +
                ' 个文件设为可信版本。请确认这些文件来自可信发布，本次记录将成为后续恢复依据。',
            label,
        )
    )
        await perform('baseline');
}
async function restore(name: string) {
    if (
        await ask(
            '将 ' + selected.value?.domain + ' 的 ' + name + ' 恢复为基线版本。当前文件内容将被覆盖。',
            '恢复文件',
        )
    )
        await perform('restore', name);
}
</script>
