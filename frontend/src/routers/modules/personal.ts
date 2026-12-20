import { Layout } from '@/routers/constant';

export default {
    sort: 10.5,
    path: '/personal',
    name: 'Personal-Menu',
    component: Layout,
    redirect: '/personal/mobile',
    meta: { icon: 'p-cluster-3', title: 'menu.personal' },
    children: [
        {
            path: '/personal/mobile',
            name: 'PersonalMobile',
            component: () => import('@/views/custom/personal/index.vue'),
            meta: { title: 'menu.PersonalMobile', icon: 'p-mobile-menu' },
        },
        {
            path: '/personal/waf',
            name: 'PersonalWaf',
            component: () => import('@/views/custom/personal/index.vue'),
            meta: { title: 'menu.PersonalWaf', icon: 'p-waf-menu' },
        },
        {
            path: '/personal/nodes',
            name: 'PersonalNodes',
            component: () => import('@/views/custom/personal/index.vue'),
            meta: { title: 'menu.PersonalNodes', icon: 'p-node-menu' },
        },
        {
            path: '/personal/reports',
            name: 'PersonalReports',
            component: () => import('@/views/custom/personal/index.vue'),
            meta: { title: 'menu.PersonalReports', icon: 'p-system-monitor-menu' },
        },
        {
            path: '/personal/monitor',
            name: 'PersonalMonitor',
            component: () => import('@/views/custom/personal/index.vue'),
            meta: { title: 'menu.PersonalMonitor', icon: 'p-monitor-menu' },
        },
        {
            path: '/personal/sync',
            name: 'PersonalSync',
            component: () => import('@/views/custom/personal/index.vue'),
            meta: { title: 'menu.PersonalSync', icon: 'p-exchange-menu' },
        },
        {
            path: '/personal/integrity',
            name: 'PersonalIntegrity',
            component: () => import('@/views/custom/personal/index.vue'),
            meta: { title: 'menu.PersonalIntegrity', icon: 'p-tamper-menu' },
        },
        {
            path: '/personal/availability',
            name: 'PersonalAvailability',
            component: () => import('@/views/custom/personal/index.vue'),
            meta: { title: 'menu.PersonalAvailability', icon: 'p-ah-menu' },
        },
        {
            path: '/personal/appearance',
            name: 'PersonalAppearance',
            component: () => import('@/views/custom/personal/index.vue'),
            meta: { title: 'menu.PersonalAppearance', icon: 'p-xsetting-menu' },
        },
    ],
};
