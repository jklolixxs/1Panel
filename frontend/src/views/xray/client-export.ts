import { base64, base64URL } from './credentials';

type Client = {
    email?: string;
    name?: string;
    id?: string;
    uuid?: string;
    password?: string;
    auth?: string;
    flow?: string;
};
type Stream = {
    network: string;
    security: string;
    realitySettings?: { serverNames: string[]; shortIds: string[] };
    tlsSettings?: { serverName?: string };
    xhttpSettings?: { path: string; host?: string; mode?: string };
    wsSettings?: { path: string; host?: string };
    httpupgradeSettings?: { path: string; host?: string };
    grpcSettings?: { serviceName: string };
    kcpSettings?: { mtu: number };
};
type InboundConfig = {
    protocol?: string;
    type?: string;
    tag: string;
    port?: number;
    listen_port?: number;
    settings?: Client & { method?: string; clients?: Client[] };
    users?: Client[];
    streamSettings?: Stream;
};
type Output = { content: string; publicKey?: string; encryption?: string };

const linkProtocols = ['vless', 'vmess', 'trojan', 'shadowsocks', 'hysteria', 'tuic'];

export function publicAddress(raw: string) {
    const address = raw.trim();
    if (!address || /[\s/@?#%\\]/.test(address)) return '';
    const ipv6 = address.includes(':');
    if (ipv6 && !/^\[?[a-f\d:.]+\]?$/i.test(address)) return '';
    if (!ipv6 && !/^[a-z0-9](?:[a-z0-9.-]*[a-z0-9])?$/i.test(address)) return '';
    try {
        const host = ipv6 && !address.startsWith('[') ? '[' + address + ']' : address;
        const parsed = new URL('https://' + host);
        return parsed.hostname === '0.0.0.0' || parsed.hostname === '[::]' ? '' : parsed.hostname;
    } catch {
        return '';
    }
}

export function exportProfile(output: Output) {
    if (!output.content.startsWith('{')) return undefined;
    const inbound = JSON.parse(output.content).inbounds?.[0] as InboundConfig | undefined;
    const protocol = inbound?.protocol || inbound?.type;
    if (!inbound || !protocol || !linkProtocols.includes(protocol)) return undefined;
    return {
        inbound,
        protocol,
        clients: inbound.users || inbound.settings?.clients || (inbound.settings?.password ? [inbound.settings] : []),
    };
}

export function clientExport(output: Output, rawHost: string, port: number, index: number) {
    const profile = exportProfile(output);
    const host = publicAddress(rawHost);
    if (!profile || !host || !Number.isInteger(port) || port < 1 || port > 65535) return undefined;
    const { inbound, protocol, clients } = profile;
    const client = clients[index];
    if (!client) return undefined;
    const address = host.replace(/^\[|\]$/g, '');
    const label = inbound.tag + ' / ' + (client.email || client.name || 'client');
    const destination = host + ':' + port;
    const fragment = '#' + encodeURIComponent(label);
    const stream = inbound.streamSettings;
    const network = stream?.network || 'raw';
    const security = stream?.security || (protocol === 'tuic' ? 'tls' : 'none');
    const name = stream?.realitySettings?.serverNames[0] || stream?.tlsSettings?.serverName || '';
    const sid = stream?.realitySettings?.shortIds[0] || '';
    const transport = stream?.xhttpSettings || stream?.wsSettings || stream?.httpupgradeSettings;
    const query = new URLSearchParams({ type: network === 'raw' ? 'tcp' : network, security });
    if (name) query.set('sni', name);
    if (security === 'reality' && output.publicKey) {
        query.set('pbk', output.publicKey);
        query.set('sid', sid);
        query.set('fp', 'chrome');
    }
    if (transport?.host) query.set('host', transport.host);
    if (transport?.path) query.set('path', transport.path);
    if (stream?.xhttpSettings?.mode) query.set('mode', stream.xhttpSettings.mode);
    if (stream?.grpcSettings) query.set('serviceName', stream.grpcSettings.serviceName);
    const safeTransport = ['raw', 'ws', 'xhttp', 'grpc', 'httpupgrade', 'kcp'].includes(network);
    let link = '';
    let outbound: object;
    if (protocol === 'hysteria' || protocol === 'tuic') {
        const tls = { enabled: true, server_name: name || address, alpn: ['h3'] };
        const tlsQuery = new URLSearchParams({ sni: tls.server_name, alpn: 'h3' });
        if (protocol === 'hysteria') {
            link =
                'hysteria2://' + encodeURIComponent(client.auth || '') + '@' + destination + '?' + tlsQuery + fragment;
            outbound = { type: 'hysteria2', server: address, server_port: port, password: client.auth, tls };
        } else {
            link =
                'tuic://' +
                client.uuid +
                ':' +
                encodeURIComponent(client.password || '') +
                '@' +
                destination +
                '?' +
                tlsQuery +
                fragment;
            outbound = {
                type: 'tuic',
                server: address,
                server_port: port,
                uuid: client.uuid,
                password: client.password,
                tls,
            };
        }
        return { link, snippet: JSON.stringify({ outbounds: [outbound] }, null, 2), format: 'sing-box' };
    }
    if (protocol === 'vless' || protocol === 'vmess') {
        const user = {
            id: client.id,
            ...(protocol === 'vless'
                ? { encryption: output.encryption || 'none', flow: client.flow }
                : { security: 'auto' }),
        };
        outbound = { protocol, settings: { vnext: [{ address, port, users: [user] }] } };
        if (protocol === 'vless') {
            query.set('encryption', output.encryption || 'none');
            if (client.flow) query.set('flow', client.flow);
            if (safeTransport) link = 'vless://' + client.id + '@' + destination + '?' + query + fragment;
        } else if (security !== 'reality' && ['raw', 'ws', 'grpc', 'kcp'].includes(network)) {
            link =
                'vmess://' +
                base64(
                    JSON.stringify({
                        v: '2',
                        ps: label,
                        add: address,
                        port: String(port),
                        id: client.id,
                        aid: '0',
                        scy: 'auto',
                        net: query.get('type'),
                        type: 'none',
                        host: transport?.host || '',
                        path: stream?.grpcSettings?.serviceName || transport?.path || '',
                        tls: security === 'tls' ? 'tls' : '',
                        sni: name,
                    }),
                );
        }
    } else if (protocol === 'trojan') {
        outbound = { protocol, settings: { servers: [{ address, port, password: client.password }] } };
        if (safeTransport)
            link = 'trojan://' + encodeURIComponent(client.password || '') + '@' + destination + '?' + query + fragment;
    } else {
        const method = inbound.settings?.method || (client as Client & { method?: string }).method;
        const serverKey = inbound.settings?.clients ? inbound.settings.password : '';
        const password = serverKey ? serverKey + ':' + client.password : client.password || '';
        outbound = { protocol, settings: { servers: [{ address, port, method, password }] } };
        if (method && network === 'raw' && security === 'none') {
            const user = method.startsWith('2022-')
                ? encodeURIComponent(method) + ':' + encodeURIComponent(password)
                : base64URL(base64(method + ':' + password));
            link = 'ss://' + user + '@' + destination + fragment;
        }
    }
    const streamSettings = stream && {
        network,
        security,
        wsSettings: stream.wsSettings,
        xhttpSettings: stream.xhttpSettings,
        httpupgradeSettings: stream.httpupgradeSettings,
        grpcSettings: stream.grpcSettings,
        kcpSettings: stream.kcpSettings,
        tlsSettings: security === 'tls' ? { serverName: name || address } : undefined,
        realitySettings:
            security === 'reality'
                ? { serverName: name, password: output.publicKey, shortId: sid, fingerprint: 'chrome' }
                : undefined,
    };
    return { link, snippet: JSON.stringify({ outbounds: [{ ...outbound, streamSettings }] }, null, 2), format: 'Xray' };
}
