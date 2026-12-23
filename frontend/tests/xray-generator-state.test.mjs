import test from 'node:test';
import assert from 'node:assert/strict';
import { effectScope, reactive } from 'vue';
import { maskGenerated, pruneSecurityCredentials, useGeneratorPreview } from '../src/views/xray/generator-state.ts';

test('compatible transport edits invalidate the preview while keeping credentials through refresh and clear', () => {
    const form = reactive({
        protocol: 'vless',
        network: 'raw',
        security: 'reality',
        encryption: false,
        clients: [{ value: '01890f4a-68d1-4e76-80c6-a4864c07d8e1' }],
        privateKey: 'private',
        publicKey: 'public',
        shortId: 'cafe',
        decryption: '',
        clientEncryption: '',
        certificate: '',
        key: '',
    });
    const credentials = () => [form.clients[0].value, form.privateKey, form.publicKey, form.shortId];
    const original = credentials();
    const signature = () => JSON.stringify(form);
    const doc = (tag) => ({ filename: tag + '.json', content: '{}', target: 'Xray' });
    const scope = effectScope();
    let draftsCleared = 0;
    try {
        const preview = scope.run(() => useGeneratorPreview(signature, () => draftsCleared++));
        const fromRaw = signature();
        const first = doc('raw');
        assert.ok(preview.acceptPreview(first, fromRaw));
        preview.showSecrets.value = true;
        form.network = 'xhttp';
        pruneSecurityCredentials(form);
        assert.deepEqual(credentials(), original);
        assert.equal(preview.result.value, first);
        assert.equal(preview.stale.value, true);
        assert.equal(preview.showSecrets.value, false);
        assert.equal(preview.acceptPreview(doc('late'), fromRaw), false);
        assert.equal(draftsCleared, 2);
        assert.ok(preview.acceptPreview(doc('xhttp'), signature()));
        assert.equal(preview.stale.value, false);
        assert.deepEqual(credentials(), original);
        form.network = 'raw';
        pruneSecurityCredentials(form);
        assert.equal(preview.stale.value, true);
        assert.deepEqual(credentials(), original);
        preview.clearPreview();
        assert.equal(preview.result.value, undefined);
        assert.equal(preview.stale.value, false);
        assert.deepEqual(credentials(), original);
        form.security = 'none';
        pruneSecurityCredentials(form);
        assert.deepEqual(credentials(), [original[0], '', '', '']);
    } finally {
        scope.stop();
    }
});

test('masks a TUIC password equal to none and keeps only the decryption sentinel', () => {
    const users = [{ name: 'client1', uuid: 'none', password: 'none', auth: 'none', privateKey: 'none' }];
    const actual = maskGenerated({
        filename: 'tuic.json',
        target: 'sing-box',
        content: JSON.stringify({
            inbounds: [
                { type: 'tuic', users },
                { settings: { decryption: 'none' } },
                { settings: { decryption: 'secret' } },
            ],
        }),
    });
    const doc = JSON.parse(actual);
    const mask = '••••••';
    assert.deepEqual(doc.inbounds[0].users[0], {
        name: 'client1',
        uuid: mask,
        password: mask,
        auth: mask,
        privateKey: mask,
    });
    assert.equal(doc.inbounds[1].settings.decryption, 'none');
    assert.equal(doc.inbounds[2].settings.decryption, mask);
});
