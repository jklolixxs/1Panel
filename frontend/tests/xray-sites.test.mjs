import test from 'node:test';
import assert from 'node:assert/strict';
import { activeDomains, groupSites, matches, refKey } from '../src/views/xray/sites.ts';

function inventory() {
    const domains = ['a.test', 'b.test', 'c.test', 'd.test', 'e.test', 'f.test', 'g.test'];
    return {
        httpPort: 80,
        httpsPort: 443,
        websites: domains.map((domain, i) => ({
            id: i + 1,
            primaryDomain: domain,
            type: ['static', 'runtime', 'proxy'][i % 3],
            status: i === 5 ? 'Stopped' : 'Running',
            protocol: 'HTTP',
            httpConfig: 'HTTPAlso',
            certID: 10,
        })),
        sites: [
            ...domains.map((domain, i) => ({ id: i + 100, websiteID: i + 1, port: 80, domain, ssl: false })),
            { id: 201, websiteID: 1, domain: 'www.a.test', port: 80, ssl: false },
            { id: 202, websiteID: 1, domain: 'api.a.test', port: 80, ssl: false },
            { id: 203, websiteID: 1, domain: 'A.TEST', port: 8443, ssl: true },
        ],
        certificates: [
            { id: 1, start: 1, until: Date.now() + 300000, names: domains.slice(0, 6) },
            { id: 10, start: 1, until: Date.now() + 200000, names: ['a.test', '*.a.test'] },
        ],
    };
}
test('seven websites, nine names, HTTP/HTTPS deduplication and certificate preference', () => {
    const inv = inventory();
    const rows = groupSites(inv);
    assert.equal(rows.length, 7);
    assert.equal(rows.flatMap((row) => row.aliases).length, 9);
    assert.deepEqual(
        rows[0].aliases[0].options.map((item) => item.port),
        [80, 8443],
    );
    assert.equal(rows[0].aliases[0].certs[0].id, 10);
    assert.equal(rows[5].aliases[0].reason, '已停止');
    assert.equal(rows[6].aliases[0].reason, '缺少有效证书');
    assert.equal(matches(inv.certificates[1], 'nested.www.a.test'), false);
    assert.equal(matches(inv.certificates[1], 'www.a.test', 0), false);
    assert.equal(matches(inv.certificates[1], 'a.test', inv.certificates[1].until), false);
    inv.websites.push({ ...inv.websites[0], id: 8 });
    assert.equal(groupSites(inv).length, 8);
});
test('legacy source must match binding, hostname and port', () => {
    const inv = inventory();
    const old = { siteID: 201, origin: 80, vision: 'old.json', xhttp: 'old.json', certID: 10, domain: 'www.a.test' };
    assert.equal(activeDomains(old, inv)[0].websiteID, 1);
    assert.equal(activeDomains({ ...old, origin: 8888 }, inv)[0].websiteID, -1);
    assert.equal(activeDomains({ ...old, siteID: 0 }, inv)[0].websiteID, 0);
    const ref = { file: 'old.json', tag: 'one' };
    assert.notEqual(refKey(ref), refKey({ ...ref, tag: 'two' }));
});
test('implicit 443 affects aliases, redirect-only origins do not become selectable', () => {
    const inv = inventory();
    inv.websites[0].protocol = 'HTTPS';
    inv.websites[0].httpConfig = 'HTTPToHTTPS';
    const aliases = groupSites(inv)[0].aliases;
    assert.ok(aliases.every((item) => item.affected));
    assert.deepEqual(
        aliases[0].options.map((o) => o.port),
        [8443],
    );
    assert.equal(aliases[1].options.length, 0);
});
