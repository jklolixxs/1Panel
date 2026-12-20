import http from '@/api';

export type Action = 'apply' | 'start' | 'stop' | 'restart' | 'rollback';
export const actions: Record<Action, string> = {
    apply: '保存配置',
    start: '启动',
    stop: '停止',
    restart: '重启',
    rollback: '回滚',
};

export type Fields = {
    domain: string;
    certId: string;
    originSite: string;
    bind: 'local' | 'public';
    frontPort: number;
    webPort: number;
    xhttpPort: number;
    loglevel: 'error' | 'warning';
};
export type Profile = Fields & {
    visionId: string;
    xhttpId: string;
    shortId: string;
    path: string;
    privateKey: string;
    decryption: string;
};
export type Snapshot = {
    version: string;
    created: number;
    config: Fields & { publicKey: string; customDecryption: boolean };
    until: number;
    originPort: number;
    fingerprint: string;
};
type Process = { running: boolean; installed: boolean; pid?: number };
export type Page = {
    enabled: boolean;
    checks: { name: string; path: string; ready: boolean }[];
    error?: string;
    warning?: string;
    inventory?: {
        certificates: { id: string; name: string; until: number }[];
        websites: { id: string; domain: string; port: number }[];
    };
    events?: { at: number; source: string; kind: string; label: string; ok: boolean }[];
    history?: {
        active?: Snapshot;
        previous?: Snapshot;
        activeUnavailable: boolean;
        desired: boolean;
        revision: string;
    };
    status?: {
        state: 'running' | 'degraded' | 'busy' | 'stopped' | 'empty';
        desired: boolean;
        revision: string;
        processes: { web: Process; xray: Process };
        recovered: boolean;
    };
};
export type Request = { action: Action; revision: string; config?: Profile };
export type Plan = {
    action: Action;
    domain: string;
    frontPort: number;
    public: boolean;
    credentials: boolean;
    ticket: string;
};

export const loadEdge = () => http.get<Page>('/core/custom/edge');
export const preview = (input: Request) => http.post<Plan>('/core/custom/edge/preview', input, 60000);
export const commit = (input: Request, ticket: string, confirmDomain: string, saved: boolean) =>
    http.post('/core/custom/edge/apply', { ...input, ticket, confirmDomain, saved }, 155000);

export const initial = (preset?: Snapshot): Profile => {
    const current = preset?.config;
    return {
        domain: current?.domain ?? '',
        certId: current?.certId ?? '',
        originSite: current?.originSite ?? '',
        bind: current?.bind ?? 'local',
        frontPort: current?.frontPort ?? 443,
        webPort: current?.webPort ?? 34443,
        xhttpPort: current?.xhttpPort ?? 34081,
        loglevel: current?.loglevel ?? 'warning',
        visionId: '',
        xhttpId: '',
        shortId: '',
        path: '',
        privateKey: '',
        decryption: '',
    };
};
