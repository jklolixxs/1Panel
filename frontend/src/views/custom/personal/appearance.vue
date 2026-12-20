<template>
    <div class="op-split look-grid">
        <div>
            <el-form label-position="top" @submit.prevent="submit">
                <el-form-item label="侧栏与登录页名称">
                    <el-input
                        v-model.trim="form.name"
                        placeholder="留空使用原版标识"
                        maxlength="24"
                        show-word-limit
                        clearable
                    />
                </el-form-item>
                <el-form-item label="图标">
                    <div class="op-actions">
                        <button
                            v-for="(name, id) in names"
                            :key="id"
                            type="button"
                            class="icon-option"
                            :class="{ chosen: form.icon === id }"
                            @click="form.icon = String(id)"
                            :aria-pressed="form.icon === id"
                            :aria-label="name"
                            :title="name"
                        >
                            <svg
                                v-if="id"
                                viewBox="0 0 24 24"
                                width="23"
                                height="23"
                                stroke="currentColor"
                                fill="none"
                                stroke-width="1.8"
                                stroke-linejoin="round"
                                stroke-linecap="round"
                                aria-hidden="true"
                            >
                                <path :d="icons[id]" />
                            </svg>
                            <span v-else>默认</span>
                        </button>
                    </div>
                </el-form-item>
                <el-form-item label="主题色">
                    <div class="op-actions">
                        <button
                            v-for="color in colors"
                            :key="color"
                            type="button"
                            class="swatch"
                            :style="{ background: color }"
                            @click="form.color = color"
                            :aria-label="'使用颜色 ' + color"
                            :title="color"
                        >
                            <el-icon v-if="(form.color || colors[0]).toLowerCase() === color"><Check /></el-icon>
                        </button>
                        <el-color-picker
                            v-model="form.color"
                            :show-alpha="false"
                            color-format="hex"
                            aria-label="自定义主题色"
                        />
                    </div>
                </el-form-item>
                <el-form-item label="登录提示">
                    <el-input
                        v-model="form.welcome"
                        maxlength="72"
                        placeholder="例如：个人实验环境，仅供本人使用"
                        show-word-limit
                        clearable
                    />
                    <small>提示对登录页访客公开，请勿填写密码、地址或安全入口。</small>
                </el-form-item>
                <div class="op-actions">
                    <el-button native-type="submit" type="primary" :loading="busy">保存设置</el-button>
                    <el-button @click="reset">恢复默认</el-button>
                    <el-button @click="menus" :icon="Setting">菜单显隐与排序</el-button>
                </div>
            </el-form>
        </div>
        <div>
            <h3>登录页预览</h3>
            <div class="preview" :style="{ '--sample': form.color || '#005eeb' }">
                <div class="sample">
                    <Mark :value="form" />
                    <p>{{ form.welcome || '登录面板' }}</p>
                    <div class="placeholder">用户名</div>
                    <div class="placeholder">••••••••</div>
                    <div class="submit">登录</div>
                </div>
            </div>
            <small>此处预览标识与配色，实际登录选项由当前安全设置决定。恢复默认后仍需点击保存。</small>
        </div>
        <HideMenu ref="drawer" @search="syncMenus" />
    </div>
</template>
<script setup lang="ts">
import { reactive, ref } from 'vue';
import { Check, Setting } from '@element-plus/icons-vue';
import { MsgSuccess } from '@/utils/message';
import { getSettingInfo } from '@/api/modules/setting';
import HideMenu from '@/views/setting/panel/hidemenu/index.vue';
import { useGlobalStore } from '@/composables/useGlobalStore';
import { saveLook, type Look } from './api';
import { applyLook, blankLook, icons } from './brand';
import Mark from './mark.vue';
const props = defineProps<{ value: Look }>();
const form = reactive<Look>({ ...props.value });
const colors = ['#005eeb', '#057269', '#00668f', '#6747bf', '#a83951', '#a44e10'];
const names: Record<string, string> = { '': '默认', terminal: '终端', cloud: '云端', box: '方盒', leaf: '叶子' };
const busy = ref(false);
const drawer = ref<InstanceType<typeof HideMenu>>();
const { themeConfig } = useGlobalStore();
const reset = () => Object.assign(form, blankLook);
async function submit() {
    busy.value = true;
    try {
        const saved = (await saveLook({ ...form, color: form.color || '' })).data;
        applyLook(saved);
        if (!saved.name) document.title = themeConfig.value.panelName || '1Panel';
        MsgSuccess('界面设置已保存');
    } finally {
        busy.value = false;
    }
}
async function menus() {
    const item = (await getSettingInfo()).data;
    drawer.value?.acceptParams({ hideMenu: item.hideMenu, menuAccordion: item.menuAccordion });
}
function syncMenus() {
    window.location.reload();
}
</script>
<style scoped lang="scss">
.look-grid {
    gap: 48px;
    max-width: 1040px;
}
.swatch,
.icon-option {
    display: flex;
    align-items: center;
    justify-content: center;
    cursor: pointer;
    background: transparent;
    border: 1px solid var(--line);
    color: var(--muted);
    min-width: 42px;
    height: 40px;
    padding: 4px 10px;
    border-radius: 6px;
}
.icon-option.chosen,
.icon-option:hover {
    border-color: var(--accent);
    color: var(--accent);
    background: var(--el-color-primary-light-9);
}
.swatch {
    min-width: 28px;
    width: 28px;
    height: 28px;
    padding: 0;
    border-radius: 50%;
    color: #fff;
    font-size: 18px;
}
.preview {
    display: flex;
    justify-content: center;
    margin: 10px 0 12px;
    padding: 24px 14px;
    border-radius: 8px;
    background: color-mix(in srgb, var(--sample) 8%, var(--el-bg-color));
}
.sample {
    width: 100%;
    max-width: 280px;
    background: var(--el-bg-color);
    padding: 30px 22px 22px;
    box-sizing: border-box;
    border-radius: 8px;
    box-shadow: var(--el-box-shadow-light);
    text-align: center;
}
.sample p {
    margin: 8px 0 16px;
    font-size: 13px;
    min-height: 22px;
}
.placeholder,
.submit {
    padding: 10px 12px;
    border-radius: 5px;
    font-size: 13px;
    line-height: 1.35;
    margin-top: 10px;
}
.placeholder {
    border: 1px solid var(--line);
    color: var(--el-text-color-secondary);
    text-align: left;
}
.submit {
    background: var(--sample);
    color: white;
    margin-top: 16px;
}
@media (max-width: 850px) {
    .look-grid {
        gap: 24px;
        grid-template-columns: 1fr;
    }
}
</style>
