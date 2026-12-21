import http from '@/api';
import { ElMessageBox } from 'element-plus';

export type Container = {
    id: string;
    name: string;
    kind: 'xray' | 'openresty';
    image: string;
    state: string;
    network: string;
    paths: string[];
    mounts: { source: string; destination: string; rw: boolean; type: string }[];
};
export type Binding = { id: string; path: string; host: boolean };
export type ConfigFile = { name: string; size: number; modified: number; backup: boolean };
export type Workspace = Binding & {
    hostPath: string;
    readOnly: boolean;
    single: boolean;
    directBind: boolean;
    token: string;
    files: ConfigFile[];
};
export type Document = { content: string; revision: string };
export type Link = {
    token: string;
    vision: string;
    xhttp: string;
    domain: string;
    webID: string;
    confDir: string;
    certID?: number;
    siteID: number;
};
export type Active = Link & {
    revision: string;
    webVersion: string;
    upstream: string;
    hostDir: string;
    origin: number;
    fingerprint: string;
    until: number;
    mapping: { domain: string; frontPort: number; webPort: number; xhttpPort: number; proxyVersion: number };
};
export type Preview = { confirmation: string; preview: Active & { config: string; conflict?: string } };
export type Page = {
    containers: Container[];
    warning: string;
    linkWarning: string;
    binding: Binding;
    workspace?: Workspace;
    active?: Active;
    inventory: {
        sites: { id: number; domain: string; port: number }[];
        certificates: { id: number; domain: string; until: number }[];
    };
};
export type Generated = {
    content: string;
    publicKey: string;
    clients: { name: string; vision: string; xhttp: string }[];
};
const api = '/core/xray';
export const overview = () => http.get<Page>(api, {}, { timeout: 40000 });
export const post = async <T = void>(op: string, data: object) =>
    (await http.post<T>(api + '/' + op, data, 130000)).data;
export const confirm = async (title: string, content: string, label: string) =>
    ElMessageBox.confirm(content, title, {
        type: 'warning',
        confirmButtonText: label,
        cancelButtonText: '取消',
        closeOnClickModal: false,
    })
        .then(() => true)
        .catch(() => false);
export const time = (t: number) => new Date(t).toLocaleString('zh-CN', { hour12: false });
export function download(content: string, filename: string) {
    const a = document.createElement('a');
    a.href = URL.createObjectURL(new Blob([content], { type: 'application/json' }));
    a.download = filename;
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 1500);
}
export const stateName = (state: string) =>
    ({ running: '运行中', restarting: '重启中', exited: '已停止', created: '已创建', paused: '已暂停', dead: '异常' })[
        state
    ] || state;
