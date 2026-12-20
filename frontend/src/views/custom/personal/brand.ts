import { reactive } from 'vue';
import type { Look } from './api';

export const blankLook: Look = { name: '', color: '', icon: '', welcome: '' };
export const brand = reactive<Look>({ ...blankLook });
export const icons: Record<string, string> = {
    cloud: 'M7 18a5 5 0 0 1-1-9.9A6.5 6.5 0 0 1 18.5 10 4 4 0 0 1 18 18H7Z M12 9v6 M9 12l3-3 3 3',
    box: 'M3 7l9-5 9 5v10l-9 5-9-5Z M3 7l9 5 9-5 M12 12v10 M7.5 4.5l9 5',
    terminal: 'M3 5h18v14H3Z M7 9l3 3-3 3 M13 15h4',
    leaf: 'M4 19C-1 4 14 7 20 2c1 7 2 20-13 17 M3 22l12-12',
};
export function applyLook(v: Look) {
    const color = /^#[a-f0-9]{6}$/i.test(v.color) ? v.color : '';
    Object.assign(brand, {
        name: v.name || '',
        welcome: v.welcome || '',
        icon: Object.hasOwn(icons, v.icon) ? v.icon : '',
        color,
    });
    const target = document.documentElement.style;
    for (const prefix of ['--panel-color-primary', '--el-color-primary']) {
        if (color) target.setProperty(prefix, color);
        else target.removeProperty(prefix);
        for (let i = 1; i <= 9; i++) {
            const k = prefix + '-light-' + i;
            if (color)
                target.setProperty(k, 'color-mix(in srgb, ' + color + ' ' + (100 - 10 * i) + '%, var(--el-bg-color))');
            else target.removeProperty(k);
        }
    }
    if (color) target.setProperty('--el-color-primary-dark-2', 'color-mix(in srgb, ' + color + ' 80%, black)');
    else target.removeProperty('--el-color-primary-dark-2');
    if (v.name) document.title = v.name;
}
