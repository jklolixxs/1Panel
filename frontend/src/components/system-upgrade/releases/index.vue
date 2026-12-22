<template>
    <DrawerPro v-model="drawerVisible" :header="$t('setting.release')" @close="handleClose" size="large">
        <div class="note" v-loading="loading">
            <el-form ref="formRef" :model="form" :rules="rules">
                <div class="release-settings">
                    <el-form-item :label="$t('setting.versionItem')" prop="version" class="compact-form-item">
                        <div class="setting-control">
                            <el-input disabled v-model="form.version" />
                            <CopyButton
                                class="setting-action-btn"
                                :isIcon="false"
                                :content="form.version"
                                type="primary"
                            />
                        </div>
                    </el-form-item>
                    <el-form-item :label="$t('setting.backupCopies')" prop="backupCopies" class="compact-form-item">
                        <div class="setting-control">
                            <el-input-number v-model="form.backupCopies" :min="0" controls-position="right" />
                            <el-button @click="onSave(formRef)" class="setting-action-btn" type="primary">
                                {{ $t('commons.button.save') }}
                            </el-button>
                        </div>
                        <span class="input-help">{{ $t('setting.backupCopiesHelper') }}</span>
                    </el-form-item>
                </div>
            </el-form>
            <el-collapse v-if="notes && notes.length !== 0" v-model="currentVersion" :accordion="true">
                <div v-for="(item, index) in notes" :key="index">
                    <el-collapse-item :name="index">
                        <template #title>
                            <span class="version">{{ item.version }}</span>
                            <span v-if="!isMobile" class="date">{{ item.createdAt }}</span>
                        </template>
                        <div class="panel-MdEditor">
                            <MarkDownEditor :content="item.content" />
                        </div>
                    </el-collapse-item>
                </div>
            </el-collapse>
            <el-empty v-else>
                <template #description>
                    <el-link
                        href="https://github.com/jklolixxs/1Panel/releases"
                        target="_blank"
                        rel="noopener noreferrer"
                        icon="Position"
                        type="primary"
                    >
                        jklolixxs/1Panel · GitHub Releases
                    </el-link>
                </template>
            </el-empty>
        </div>
        <template #footer>
            <span class="dialog-footer">
                <el-button @click="drawerVisible = false">{{ $t('commons.button.cancel') }}</el-button>
            </span>
        </template>
    </DrawerPro>
</template>

<script setup lang="ts">
import MarkDownEditor from '@/components/mkdown-editor/index.vue';

import { getSettingBaseInfo, listReleases, updateSetting } from '@/api/modules/setting';
import { ref } from 'vue';
import { FormInstance } from 'element-plus';
import { MsgSuccess } from '@/utils/message';
import i18n from '@/lang';
import { Rules } from '@/global/form-rules';
import { useGlobalStore } from '@/composables/useGlobalStore';

const { isMobile } = useGlobalStore();

const drawerVisible = ref(false);
const currentVersion = ref(0);
const notes = ref([]);
const loading = ref();
const formRef = ref();

const form = reactive({
    version: '',
    backupCopies: 0,
});
const rules = reactive({
    version: [Rules.requiredInput],
    backupCopies: [Rules.integerNumberWith0],
});

const acceptParams = (): void => {
    search();
    loadInfo();
    drawerVisible.value = true;
};

const loadInfo = async () => {
    const res = await getSettingBaseInfo();
    form.version = res.data.systemVersion;
    form.backupCopies = Number(res.data.upgradeBackupCopies) || 0;
};

const onSave = async (formEl: FormInstance | undefined) => {
    if (!formEl) return;
    formEl.validate(async (valid) => {
        if (!valid) return;
        loading.value = true;
        await updateSetting({ key: 'UpgradeBackupCopies', value: form.backupCopies + '' })
            .then(() => {
                loading.value = false;
                MsgSuccess(i18n.global.t('commons.msg.operationSuccess'));
            })
            .finally(() => {
                loading.value = false;
            });
    });
};

const handleClose = () => {
    drawerVisible.value = false;
};

const search = async () => {
    loading.value = true;
    await listReleases()
        .then((res) => {
            notes.value = res.data || [];
            loading.value = false;
        })
        .catch(() => {
            loading.value = false;
        });
};

defineExpose({
    acceptParams,
});
</script>

<style lang="scss" scoped>
.version {
    margin-left: 10px;
    display: inline-block;
    white-space: nowrap;
}
.date {
    margin-left: 20px;
    margin-right: 40px;
    display: inline-block;
    width: 100px;
}
.panel-MdEditor {
    :deep(.md-editor-preview) {
        font-size: 12px;
    }
}
:deep(.md-editor-dark) {
    background-color: var(--panel-main-bg-color-9);
}
:deep(.el-collapse-item__content) {
    padding: 0px;
}
.release-settings {
    margin-bottom: 16px;
    padding: 14px 14px 10px;
    border: 1px solid var(--el-border-color-light);
    border-radius: 10px;
}
.compact-form-item {
    margin-bottom: 12px;
}
.compact-form-item :deep(.el-form-item__label) {
    padding-bottom: 6px;
}
.setting-control {
    display: flex;
    align-items: center;
    gap: 8px;
    max-width: 340px;
    width: 100%;
}
.setting-control :deep(.el-input),
.setting-control :deep(.el-input-number) {
    flex: 1;
    width: 100%;
}
.setting-action-btn {
    min-width: 64px;
}
</style>
