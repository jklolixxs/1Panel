// Local supervisor. Only the root-owned panel may enter the socket directory.
import fs from 'node:fs';
import { createServer } from 'node:http';
import { once } from 'node:events';
import { Edge } from './lib/edge.mjs';
import { Notice, ensure, message, key, number } from './lib/base.mjs';

process.umask(0o077);
const state = '/var/lib/1panel-edge';
const runtime = '/run/1panel-edge';
const socket = runtime + '/control.sock';
ensure(process.platform === 'linux' && process.getuid() > 0, '需要独立的服务账号。');
for (const dir of [state, runtime]) {
  const info = fs.statSync(dir);
  ensure(info.uid === process.getuid() && !(info.mode & 0o077), '服务目录权限错误。');
}
const service = new Edge(state, undefined, key(process.env.EDGE_AUTH), {
  port: number(process.env.PANEL_PORT),
});
if (fs.lstatSync(socket, { throwIfNoEntry: false })?.isSocket()) fs.unlinkSync(socket);
let active = 0;
const api = createServer({headersTimeout: 5000, requestTimeout: 12000, maxHeaderSize: 2048}, async (req, res) => {
  const send = (status, data) => {
    res.writeHead(status, {'Content-Type':'application/json', 'Cache-Control':'no-store'});
    res.end(JSON.stringify(data));
  };
  if (active >= 8) return send(429, {error: '请稍后重试。'});
  active++;
  try {
    ensure(req.method === 'POST' && req.url === '/run' && req.headers['content-type'] === 'application/json'
      && +req.headers['content-length'] > 0 && +req.headers['content-length'] <= 300000, '请求格式错误。');
    const parts = [];
    for await (const part of req) parts.push(part);
    const { op, input } = JSON.parse(Buffer.concat(parts));
    send(200, await service.handle(op, input));
  } catch (e) {
    send(e instanceof Notice ? e.status : 500, {error: message(e)});
  } finally {
    active--;
  }
});
api.maxConnections = 12;
api.setTimeout(150000);
api.listen(socket);
await once(api, 'listening');
fs.chmodSync(socket, 0o600);
process.once('SIGTERM', () => {
  api.close(async () => { await service.close(); process.exit(0); });
  api.closeIdleConnections();
});
await service.initialize();
