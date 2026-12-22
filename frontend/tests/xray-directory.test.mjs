import test from 'node:test';
import assert from 'node:assert/strict';
import {
    preferredPath,
    translatedPath,
    containingDirectory,
    changedFiles,
    pendingLabel,
} from '../src/views/xray/directory.ts';

const source = '/opt/proxy/xray',
    destination = '/etc/xray';
const names = [
    '01_log.json',
    '02_dns.json',
    '03_VLESS_Reality_Vision.json',
    '04_VLESS_XHTTP.json',
    '07_outbounds.json',
    '08_routing.json',
];
const mounts = names.map((name) => ({ source: source + '/' + name, destination: destination + '/' + name }));
const container = {
    mounts,
    paths: mounts.map((m) => m.destination),
    directories: [{ source, destination, count: 6, individual: true }],
};

test('uses the whole folder for multiple individual mounts, with or without explicit -c', () => {
    for (const paths of [container.paths, [], [destination]])
        assert.equal(preferredPath({ ...container, paths }), destination);
    assert.equal(containingDirectory(container, container.paths[0]), destination);
    assert.equal(
        containingDirectory({ paths: [destination], mounts: [{ source, destination }] }, container.paths[0]),
        destination,
    );
    assert.equal(containingDirectory(container, destination + '2/01_log.json'), undefined);
    assert.equal(
        preferredPath({
            ...container,
            directories: [],
            mounts: mounts.slice(0, 1),
            paths: container.paths.slice(0, 1),
        }),
        container.paths[0],
    );
    assert.equal(
        preferredPath({
            ...container,
            directories: [],
            mounts: [{ source, destination }],
            paths: [destination + '/nested'],
        }),
        destination + '/nested',
    );
});
test('path switch preserves both directory and exact file choices, rejecting ambiguous aliases', () => {
    assert.equal(translatedPath(container, destination + '/', true), source);
    assert.equal(translatedPath(container, source, false), destination);
    assert.equal(translatedPath(container, source + '/01_log.json', false), container.paths[0]);
    assert.equal(translatedPath(container, source + '2', false), '');
    assert.equal(
        translatedPath(
            { ...container, directories: [...container.directories, { source, destination: '/elsewhere' }] },
            source,
            false,
        ),
        '',
    );
});
test('detects additions, deletions, renames, edits and changes in mounting state', () => {
    const before = { token: 'a', files: names.map((name) => ({ name, size: 5, modified: 123, backup: false })) };
    assert.equal(changedFiles(before, structuredClone(before)), false);
    assert.equal(changedFiles(before, { ...before, token: 'b' }), true);
    assert.equal(changedFiles(before, { ...before, files: before.files.slice(1) }), true);
    assert.equal(changedFiles(before, { ...before, files: [...before.files, { name: 'new.json' }] }), true);
    for (const patch of [
        { name: 'renamed.jsonc' },
        { modified: 124 },
        { size: 6 },
        { pending: true },
        { backup: true },
        { containerName: 'alias.json' },
    ]) {
        const after = structuredClone(before);
        Object.assign(after.files[0], patch);
        assert.equal(changedFiles(before, after), true);
    }
    assert.equal(pendingLabel({ individual: true }, {}), '待挂载');
    assert.equal(pendingLabel({ individual: true }, { containerName: 'unused.json' }), '待加入启动参数');
    assert.equal(pendingLabel({ individual: false }, {}), '待加入启动参数');
});
