import http from '@/api';

export type Section =
    'mobile' | 'waf' | 'nodes' | 'reports' | 'monitor' | 'sync' | 'integrity' | 'availability' | 'appearance';
export type Traffic = {
    requests: number;
    bytes: number;
    codes: number[];
    slow: number;
    timed: number;
};
export type Site = Traffic & {
    id: number;
    domain: string;
    protocol: string;
    type: string;
    status: string;
    port: number;
    last: number;
    partial: boolean;
    skipped: number;
    missing?: string;
};
type Counts = { total: number; failed: number };
export type Report = {
    version: string;
    traffic: Traffic & { start: number; end: number; sites: Site[]; trend: (Traffic & { time: number })[] };
    current: { cpu: number; memory: number; disk: number; uptime: number; free: number };
    usage: { samples: number; avgCpu: number; avgMemory: number; peakCpu: number; peakMemory: number };
    accounts: Counts;
    operations: Counts;
    tasks: Counts;
    backups: Counts;
    certificates: { domain: string; expires: number }[];
    panelExpiry: number;
    integrity: { site: number; domain: string; last: number; changes: number; problem: boolean }[];
    warnings: string[];
    apps: number;
    running: number;
};
export type Backend = {
    port: number;
    healthy: boolean;
    drained: boolean;
    status: number;
    latency: number;
    requests: number;
};
export type Mode = 'off' | 'observe' | 'block';
export type Gateway = {
    domain: string;
    port: number;
    health: string;
    mode: Mode;
    revision: string;
    nodes: Backend[];
    events: { time: number; rule: number; mode: Mode }[];
    requests: number;
    rejected: number;
    hits: number;
    failures: number;
    checked: number;
};
export type Peer = {
    name: string;
    group: string;
    address: string;
    fingerprint: string;
    share: boolean;
    error?: string;
    health?: {
        time: number;
        uptime: number;
        load: number;
        memory: number;
        used: number;
        disk: number;
        free: number;
        ready: number;
        total: number;
    };
};
export type Services = {
    enabled: boolean;
    data?: {
        listen: string;
        fingerprint: string;
        expires: number;
        gateways: Gateway[];
        exports: number;
        peerCount: number;
    };
};
export type SyncPlan = {
    changes: { name: string; action: 'add' | 'replace' | 'remove'; size: number }[];
    revision: string;
    count: number;
    size: number;
    previous: boolean;
    path: string;
};
export type Inspection = {
    revision: string;
    baseline: number;
    now: number;
    files: number;
    bytes: number;
    skipped: number;
    differences: { file: string; kind: 'missing' | 'changed' | 'added'; size: number; canRestore: boolean }[];
};
export type Probe = { code: number; ms: number; at: number };
export type Look = { name: string; icon: string; welcome: string; color: string };
export type Change = { op: string; name: string; mode?: Mode; port?: number; revision?: string };
const root = '/core/custom/';
export const getReport = (days: number) =>
    http.get<Report>(root + 'report?days=' + days, undefined, { timeout: 42000 });
export const getServices = () => http.get<Services>(root + 'services');
export const getPeers = () => http.get<Peer[]>(root + 'peers');
export const changeService = (req: Change) => http.post<Gateway>(root + 'services', req, 40000);
export const syncResources = (req: Change) => http.post<SyncPlan>(root + 'services', req, 40000);
export const inspect = (site: number, action: string, revision = '', file = '') =>
    http.post<Inspection>(root + 'guard', { site, action, revision, file }, 45000);
export const probe = (site: number) => http.post<Probe>(root + 'probe', { site });
export const getLook = () => http.get<Look>(root + 'look');
export const saveLook = (value: Look) => http.post<Look>(root + 'look', value);

export const time = (ms: number) => (ms ? new Date(ms).toLocaleString('zh-CN', { hour12: false }) : '—');
export const pct = (v: number) => (Number.isFinite(v) && v >= 0 ? v.toFixed(1) + '%' : '—');
export const num = (v: number) => (Number.isFinite(v) && v >= 0 ? v.toLocaleString('zh-CN') : '—');
export function bytes(n: number) {
    if (!Number.isFinite(n) || n < 0) return '—';
    let i = 0;
    while (n >= 1024 && i < 4) {
        i++;
        n /= 1024;
    }
    return (i ? n.toFixed(1) : n) + ' ' + ['B', 'KiB', 'MiB', 'GiB', 'TiB'][i];
}
export function left(expires: number) {
    if (!expires) return '未知';
    const days = Math.ceil((expires - Date.now()) / 86400000);
    return days <= 0 ? '已过期' : days + ' 天';
}
export const uptime = (seconds: number) =>
    seconds >= 86400
        ? Math.floor(seconds / 86400) + ' 天 ' + Math.floor((seconds % 86400) / 3600) + ' 小时'
        : Math.floor(seconds / 3600) + ' 小时 ' + Math.floor((seconds % 3600) / 60) + ' 分钟';

export function exportCSV(file: string, rows: (string | number)[][]) {
    const text = rows
        .map((row) =>
            row
                .map((cell) => {
                    let s = String(cell);
                    if (/^[\s]*[=+@-]/.test(s)) s = "'" + s;
                    return '"' + s.replaceAll('"', '""') + '"';
                })
                .join(','),
        )
        .join('\r\n');
    const url = URL.createObjectURL(new Blob(['\ufeff', text], { type: 'text/csv;charset=utf-8' }));
    const a = document.createElement('a');
    a.download = file + '.csv';
    a.href = url;
    a.click();
    setTimeout(() => URL.revokeObjectURL(url), 1500);
}
