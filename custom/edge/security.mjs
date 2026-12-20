// Adapted 2026-12-20 from jklolixxs/mypanel v2.1.1 (GPL-3.0). See NOTICE.md.
import { isIPv4 } from 'node:net';
import { ensure as requireThat, Notice as Failure } from './lib/base.mjs';
export function hostName(value) {
  requireThat(
    typeof value === 'string' &&
      value.length <= 253 &&
      ((isIPv4(value) && value !== '0.0.0.0') ||
        (/^[a-zA-Z0-9.-]+$/.test(value) &&
          !/^[0-9.]+$/.test(value) &&
          value.split('.').every((part) => /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/i.test(part)))),
    '主机须为单个 IPv4 或 ASCII 域名，不含协议、端口和路径。'
  );
  const name = value.toLowerCase();
  try {
    requireThat(new URL('https://' + name).hostname === name, '主机名格式不规范。');
  } catch {
    throw new Failure('主机名格式不规范。');
  }
  return name;
}
