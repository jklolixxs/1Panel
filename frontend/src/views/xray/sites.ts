import type { Active, Certificate, Domain, HostBinding, Inventory, NodeRef, Website } from './api';

export const refKey = (ref: NodeRef) => JSON.stringify([ref.file, ref.tag]);
export const siteKey = (b: Pick<HostBinding, 'websiteID' | 'domain'>) => b.websiteID + '/' + b.domain;
export const siteTypes: Record<string, string> = {
    static: '静态网站',
    proxy: '反向代理',
    runtime: '运行环境',
    deployment: '应用',
    subsite: '子网站',
    stream: 'TCP / UDP',
};
export function matches(c: Certificate, name: string, now = Date.now()) {
    const d = name.toLowerCase();
    const dot = d.indexOf('.');
    return (
        c.start <= now &&
        c.until > now &&
        c.names?.some((n) => n.toLowerCase() === d || (dot > 0 && n.toLowerCase() === '*' + d.slice(dot)))
    );
}

export function sources(d: Domain, site: Website, all: Domain[], inv: Inventory) {
    let tls = d.ssl;
    if (site.protocol === 'HTTPS' && !tls) {
        tls = d.port !== inv.httpPort && !all.some((a) => a.ssl || a.port === inv.httpPort);
        if (!tls && site.httpConfig !== 'HTTPAlso') return;
    }
    if (d.port === 443 || !d.port) return;
    return { id: d.id, port: d.port, https: tls, label: (tls ? 'HTTPS ' : 'HTTP ') + d.port };
}
export function groupSites(inv: Inventory) {
    const index = new Map<number, Domain[]>();
    for (const d of inv.sites || []) {
        if (!index.has(d.websiteID)) index.set(d.websiteID, []);
        index.get(d.websiteID).push(d);
    }
    return (inv.websites || []).map((site) => {
        const all = index.get(site.id) || [];
        const aliases = [...new Set(all.map((d) => d.domain.toLowerCase()))].map((domain) => {
            const bindings = all.filter((d) => d.domain.toLowerCase() === domain);
            const options = bindings.map((d) => sources(d, site, all, inv)).filter(Boolean);
            const certs = (inv.certificates || [])
                .filter((c) => matches(c, domain))
                .sort((a, b) => Number(b.id === site.certID) - Number(a.id === site.certID) || b.until - a.until);
            const affected = bindings.some(
                (b) =>
                    b.port === 443 ||
                    (site.protocol === 'HTTPS' && all.some((p) => p.port === inv.httpPort) && inv.httpsPort === 443),
            );
            let reason = '';
            if (site.status !== 'Running') reason = '已停止';
            else if (['stream', 'subsite'].includes(site.type)) reason = '需要独立网站来源';
            else if (!domain.includes('.') || domain.includes('*') || /^[\d.]+$/.test(domain)) reason = '需要明确域名';
            else if (!options.length) reason = '需调整来源端口或跳转';
            else if (!certs.length) reason = '缺少有效证书';
            const ports = bindings.map((item) => (item.ssl ? 'HTTPS ' : 'HTTP ') + item.port);
            return { websiteID: site.id, domain, options, certs, affected, reason, ports };
        });
        return { ...site, aliases };
    });
}

export type SiteRow = ReturnType<typeof groupSites>[number];
export type Alias = SiteRow['aliases'][number];

export function activeDomains(active: Active | undefined, inv: Inventory): HostBinding[] {
    if (!active) return [];
    if (active.domains) return active.domains.map((b) => ({ ...b, routes: (b.routes || []).map((n) => ({ ...n })) }));
    if (!active.vision || !active.domain) return [];
    const old = inv.sites?.find(
        (d) =>
            d.id === active.siteID &&
            d.domain.toLowerCase() === active.domain.toLowerCase() &&
            d.port === active.origin &&
            !d.ssl,
    );
    // Do not turn a deleted original site into an implicit built-in page.
    return [
        {
            domain: active.domain.toLowerCase(),
            websiteID: active.siteID ? old?.websiteID || -1 : 0,
            siteID: active.siteID || 0,
            certID: active.certID || 0,
            routes: active.xhttp ? [{ file: active.xhttp, tag: '' }] : [],
        },
    ];
}
