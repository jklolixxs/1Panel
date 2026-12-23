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
    directories?: ConfigDirectory[];
    mounts: { source: string; destination: string; rw: boolean; type: string }[];
};
export type Binding = { id: string; path: string; host: boolean };
export type ConfigDirectory = { source: string; destination: string; count: number; individual: boolean };
export type ConfigFile = {
    name: string;
    size: number;
    modified: number;
    backup: boolean;
    pending?: boolean;
    containerName?: string;
};
export type Workspace = Binding & {
    hostPath: string;
    readOnly: boolean;
    single: boolean;
    directBind: boolean;
    grouped?: boolean;
    individual?: boolean;
    token: string;
    files: ConfigFile[];
};
export type Document = { content: string; revision: string };
export type NodeRef = { file: string; tag: string };
export type Inbound = NodeRef & {
    listen: string;
    port: number;
    protocol: string;
    network: string;
    security: string;
    transport: string;
    role: 'entry' | 'web' | '';
    reason?: string;
    names?: string[];
    host?: string;
    path?: string;
    mode?: string;
    webPort?: number;
    xver?: number;
    offline?: boolean;
    state: 'unknown' | 'listening' | 'occupied' | 'missing';
};
export type HostBinding = { domain: string; websiteID: number; siteID: number; certID: number; routes: NodeRef[] };
export type Link = { token: string; entry: NodeRef; webID: string; confDir: string; domains: HostBinding[] };
export type Host = { domain: string; origin: number; https: boolean; until: number; routes: Inbound[] };
export type Removal = { release: boolean; lines: string[]; conflict: string; confirmation: string };
export type HostCheck = { domain: string; status: number; error?: string };
export type Active = Link & {
    prepared?: boolean;
    handoff?: boolean;
    verified?: number;
    checks?: HostCheck[];
    origin?: number;
    revision: string;
    webVersion: string;
    upstream: string;
    hostDir: string;
    mapping: { webPort: number; frontPort: number; proxyVersion: number };
    hosts?: Host[];
    applied?: number;
    suspended?: string[];
    vision?: string;
    xhttp?: string;
    domain?: string;
    siteID?: number;
    certID?: number;
};
export type Preview = {
    confirmation: string;
    preview: Active & {
        config: string;
        conflict?: string;
        canPrepare?: boolean;
        affected: string[];
        warnings: string[];
    };
};
export type Website = {
    id: number;
    primaryDomain: string;
    type: string;
    status: string;
    protocol: string;
    httpConfig: string;
    certID: number;
};
export type Domain = { id: number; websiteID: number; domain: string; port: number; ssl: boolean };
export type Certificate = {
    id: number;
    domain: string;
    until: number;
    start: number;
    names: string[];
    fingerprint: string;
};
export type Inventory = {
    sites: Domain[];
    websites: Website[];
    certificates: Certificate[];
    httpPort: number;
    httpsPort: number;
};
export type Protocol = {
    id: string;
    label: string;
    target: string;
    ext: string;
    networks: { network: string; security: string[] }[];
};
export type Page = {
    newEntry?: string;
    recovery?: boolean;
    containers: Container[];
    warning: string;
    linkWarning: string;
    binding: Binding;
    workspace?: Workspace;
    active?: Active;
    inventory: Inventory;
    inventoryError: boolean;
    protocols: Protocol[];
    defaults: {
        methods: string[];
        xhttpMode: string;
        xhttpModes: string[];
        kcpMTU: number;
        tunMTU: number;
        ssMethod: string;
        ssNetwork: string;
        tunnelNetwork: string;
    };
    report?: {
        time: number;
        version: string;
        started: number;
        nodes: Inbound[];
        errors: string[];
        changed: boolean;
        directory: boolean;
        revision: string;
    };
};
export type Generated = {
    content: string;
    filename: string;
    target: string;
    publicKey?: string;
    shortId?: string;
    encryption?: string;
};
export type KeyKind = 'x25519' | 'vless-encryption' | 'wireguard' | 'amneziawg';
export type KeyPair = { privateKey: string; publicKey: string; decryption: string; encryption: string };
export type Draft = { content: string; tag: string; domain: string; webPort: number };
export const endpoint = (ip: string, port: number) => (ip.includes(':') ? '[' + ip + ']:' + port : ip + ':' + port);
export const networkLabel = (key: string) =>
    ({
        raw: 'RAW / TCP',
        ws: 'WebSocket',
        xhttp: 'XHTTP',
        grpc: 'gRPC',
        httpupgrade: 'HTTPUpgrade',
        kcp: 'mKCP',
        xdrive: 'XDRIVE',
        hysteria: 'Hysteria 2',
        masque: 'MASQUE',
    })[key] || key;
const api = '/core/xray';
export const overview = (silent = false) =>
    http.get<Page>(api, {}, { timeout: 40000, errorMessageMode: silent ? 'manual' : 'default' });
export const listFiles = () => http.get<Workspace>(api + '/files', {}, { timeout: 15000, errorMessageMode: 'manual' });
export const post = async <T = void>(op: string, data: object) =>
    (await http.post<T>(api + '/' + op, data, 130000)).data;
// The existing authenticated route also dispatches stateless key generation by kind.
export const keygen = (kind: KeyKind) => post<Partial<KeyPair>>('generate', { kind });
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
    a.href = URL.createObjectURL(
        new Blob([content], { type: filename.endsWith('.json') ? 'application/json' : 'text/plain' }),
    );
    a.download = filename;
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 1500);
}
export const stateName = (state: string) =>
    ({ running: '运行中', restarting: '重启中', exited: '已停止', created: '已创建', paused: '已暂停', dead: '异常' })[
        state
    ] || state;
