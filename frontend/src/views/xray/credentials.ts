export function randomHex(size: number) {
    return Array.from(crypto.getRandomValues(new Uint8Array(size)), (byte) => byte.toString(16).padStart(2, '0')).join(
        '',
    );
}

export function base64(text: string) {
    return btoa(Array.from(new TextEncoder().encode(text), (byte) => String.fromCharCode(byte)).join(''));
}

export const base64URL = (str: string) => str.replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');

export function randomBase64(size: number) {
    return btoa(Array.from(crypto.getRandomValues(new Uint8Array(size)), (byte) => String.fromCharCode(byte)).join(''));
}

export function randomUUID() {
    if (crypto.randomUUID) return crypto.randomUUID();
    const value = randomHex(16);
    const variant = ((parseInt(value[16], 16) & 3) | 8).toString(16);
    return [
        value.slice(0, 8),
        value.slice(8, 12),
        '4' + value.slice(13, 16),
        variant + value.slice(17, 20),
        value.slice(20),
    ].join('-');
}

export const ssKeySize = (method: string) => (method.includes('128') ? 16 : 32);
export const randomPassword = () => base64URL(randomBase64(24));

export async function copyText(value: string) {
    try {
        if (navigator.clipboard) {
            await navigator.clipboard.writeText(value);
            return;
        }
    } catch {
        // Some browser policies also allow a user-initiated legacy copy.
    }
    const field = document.createElement('textarea');
    field.value = value;
    field.readOnly = true;
    field.style.cssText = 'position:fixed;inset:0;opacity:0;pointer-events:none';
    const active = document.activeElement;
    document.body.append(field);
    try {
        field.select();
        if (!document.execCommand('copy')) throw new Error('Clipboard unavailable');
    } finally {
        field.remove();
        if (active instanceof HTMLElement) active.focus({ preventScroll: true });
    }
}
