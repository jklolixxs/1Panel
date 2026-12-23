import { computed, ref, shallowRef, watch } from 'vue';
import type { Generated } from './api';

export function useGeneratorPreview(signature: () => string, clearDraft: () => void) {
    const preview = shallowRef<Generated>();
    const stale = ref(false);
    const showSecrets = ref(false);

    watch(
        signature,
        () => {
            if (preview.value && !stale.value) {
                stale.value = true;
                showSecrets.value = false;
                clearDraft();
            }
        },
        { flush: 'sync' },
    );

    function clearPreview() {
        preview.value = undefined;
        stale.value = false;
        showSecrets.value = false;
        clearDraft();
    }

    function acceptPreview(generated: Generated, expected: string) {
        if (signature() !== expected) return false;
        preview.value = generated;
        stale.value = false;
        showSecrets.value = false;
        clearDraft();
        return true;
    }

    return { result: computed(() => preview.value), stale, showSecrets, clearPreview, acceptPreview };
}

export function pruneSecurityCredentials(form: {
    protocol: string;
    security: string;
    encryption: boolean;
    privateKey: string;
    publicKey: string;
    shortId: string;
    decryption: string;
    clientEncryption: string;
    certificate: string;
    key: string;
}) {
    if (form.security !== 'reality') {
        form.shortId = '';
        if (form.protocol !== 'wireguard' && form.protocol !== 'amneziawg') {
            form.privateKey = '';
            form.publicKey = '';
        }
    }
    if (form.security !== 'tls') {
        form.certificate = '';
        form.key = '';
    }
    if (!form.encryption) {
        form.decryption = '';
        form.clientEncryption = '';
    }
}

const secretFields = new Set([
    'id',
    'uuid',
    'password',
    'pass',
    'privateKey',
    'secretKey',
    'auth',
    'shortIds',
    'secret',
]);
const mask = '••••••';

export function maskGenerated(generated: Generated) {
    if (!generated.filename.endsWith('.json')) {
        return generated.content.replace(/^(PrivateKey|secret) = .*$/gm, '$1 = ' + mask);
    }
    return JSON.stringify(
        JSON.parse(generated.content),
        (key, value) => {
            if (secretFields.has(key) || (key === 'decryption' && value !== 'none')) return mask;
            return value;
        },
        2,
    );
}
