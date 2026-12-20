<template>
    <div class="logo" style="cursor: pointer" @click="goHome">
        <Mark v-if="brand.name || brand.icon" :value="brand" :compact="isCollapse" />
        <template v-else-if="isCollapse">
            <img
                v-if="themeConfig.logo && !logoLoadFailed"
                :src="`/api/v2/images/logo?t=${Date.now()}`"
                style="cursor: pointer"
                alt="logo"
                @error="logoLoadFailed = true"
            />
            <MenuLogo v-else />
        </template>
        <template v-else>
            <img
                v-if="themeConfig.logoWithText && !logoWithTextLoadFailed"
                :src="`/api/v2/images/logoWithText?t=${Date.now()}`"
                style="cursor: pointer"
                alt="logo"
                @error="logoWithTextLoadFailed = true"
            />
            <PrimaryLogo v-else />
        </template>
    </div>
</template>

<script setup lang="ts">
import { useGlobalStore } from '@/composables/useGlobalStore';
import PrimaryLogo from '@/assets/images/1panel-logo.svg?component';
import MenuLogo from '@/assets/images/1panel-menu-logo.svg?component';
import { onMounted, ref } from 'vue';
import Mark from '@/views/custom/personal/mark.vue';
import { applyLook, brand } from '@/views/custom/personal/brand';
import { getLoginSetting } from '@/api/modules/auth';
import { routerToNameWithQuery } from '@/utils/router';

defineProps<{ isCollapse: boolean }>();

const logoLoadFailed = ref(false);
const logoWithTextLoadFailed = ref(false);
const { themeConfig } = useGlobalStore();

onMounted(async () => {
    const { data } = await getLoginSetting();
    if (data.personalLook) applyLook(data.personalLook);
});

const goHome = () => {
    routerToNameWithQuery('home', { t: Date.now() });
};
</script>

<style scoped lang="scss">
.logo {
    display: flex;
    align-items: center;
    justify-content: center;
    height: 49px;
    z-index: 1;
    img {
        object-fit: contain;
        width: 95%;
        height: 45px;
    }
}
</style>
