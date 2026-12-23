import test from 'node:test';
import assert from 'node:assert/strict';
import { build } from 'esbuild';
import { fileURLToPath } from 'node:url';
import { randomBase64, randomHex, randomUUID, ssKeySize } from '../src/views/xray/credentials.ts';

const { outputFiles } = await build({
    entryPoints: [fileURLToPath(new URL('../src/views/xray/client-export.ts', import.meta.url))],
    bundle: true,
    format: 'esm',
    write: false,
});
const { clientExport, publicAddress } = await import(
    'data:text/javascript;base64,' + Buffer.from(outputFiles[0].text).toString('base64')
);
const config = (inbound, extra = {}) => ({ content: JSON.stringify({ inbounds: [inbound] }), ...extra });

test('generates protocol-sized secrets locally', () => {
    assert.match(randomUUID(), /^[a-f\d]{8}-[a-f\d]{4}-4[a-f\d]{3}-[89ab][a-f\d]{3}-[a-f\d]{12}$/);
    assert.match(randomHex(8), /^[a-f\d]{16}$/);
    assert.equal(Buffer.from(randomBase64(ssKeySize('2022-blake3-aes-128-gcm')), 'base64').length, 16);
    assert.equal(Buffer.from(randomBase64(ssKeySize('2022-blake3-aes-256-gcm')), 'base64').length, 32);
});

test('VLESS export separates public endpoint from REALITY SNI and excludes private keys', () => {
    const g = config(
        {
            protocol: 'vless',
            tag: '入口',
            port: 443,
            settings: { clients: [{ id: 'valid-id', email: 'alice', flow: 'xtls-rprx-vision' }] },
            streamSettings: {
                network: 'raw',
                security: 'reality',
                realitySettings: {
                    serverNames: ['site.test'],
                    shortIds: ['ff00'],
                    privateKey: 'server-secret',
                },
            },
        },
        { publicKey: 'public-key', encryption: 'client-encryption' },
    );
    const e = clientExport(g, '2001:db8::1', 1443, 0);
    const url = new URL(e.link);
    assert.equal(url.hostname, '[2001:db8::1]');
    assert.equal(url.port, '1443');
    assert.equal(url.searchParams.get('sni'), 'site.test');
    assert.equal(url.searchParams.get('sid'), 'ff00');
    assert.equal(url.searchParams.get('pbk'), 'public-key');
    assert.equal(url.searchParams.get('encryption'), 'client-encryption');
    assert.ok(!e.snippet.includes('server-secret'));
    for (const host of ['', 'https://example.com', '1.2.3.4:8443', 'foo@bar.test', '::'])
        assert.equal(publicAddress(host), '');
    assert.equal(clientExport(g, 'proxy.test', 0, 0), undefined);
    assert.equal(clientExport(g, 'proxy.test', 443, 1), undefined);
});

test('exports Shadowsocks multi-user keys and Hysteria TLS parameters', () => {
    const ss = clientExport(
        config({
            protocol: 'shadowsocks',
            tag: 'SS',
            settings: {
                method: '2022-blake3-aes-128-gcm',
                password: 'server=',
                clients: [{ password: 'client=' }],
            },
        }),
        'proxy.test',
        443,
        0,
    );
    const url = new URL(ss.link);
    assert.equal(decodeURIComponent(url.password), 'server=:client=');
    assert.equal(JSON.parse(ss.snippet).outbounds[0].settings.servers[0].password, 'server=:client=');
    const hy = clientExport(
        config({
            protocol: 'hysteria',
            tag: 'HY',
            settings: { clients: [{ auth: 'a@b' }] },
            streamSettings: { network: 'hysteria', security: 'tls', tlsSettings: { serverName: 'site.test' } },
        }),
        'proxy.test',
        443,
        0,
    );
    assert.match(hy.link, /^hysteria2:\/\/a%40b@proxy\.test:443/);
    assert.equal(JSON.parse(hy.snippet).outbounds[0].tls.server_name, 'site.test');
});
