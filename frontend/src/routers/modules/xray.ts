import { Layout } from '@/routers/constant';

export default {
    sort: 4.5,
    path: '/xray',
    name: 'Xray-Menu',
    component: Layout,
    meta: { title: 'menu.xray', icon: 'p-exchange-menu', adminOnly: true },
    children: [
        {
            path: '',
            name: 'Xray',
            hidden: true,
            component: () => import('@/views/xray/index.vue'),
            meta: { title: 'menu.xray', activeMenu: '/xray', adminOnly: true },
        },
    ],
};
