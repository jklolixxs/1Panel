import type { ConfigFile, Container, Workspace } from './api';

export function preferredPath(container?: Container) {
    if (!container) return '';
    const groups = container.directories || [];
    const first = container.paths[0];
    const matching = groups.find((g) => first === g.destination || first?.startsWith(g.destination + '/'));
    if (matching) return matching.destination;
    if (first) return first;
    if (groups.length === 1) return groups[0].destination;
    if (groups.length > 1) return '';
    return (
        container.mounts.find((m) => m.destination === '/etc/xray')?.destination ||
        container.mounts[0]?.destination ||
        ''
    );
}
export function containingDirectory(container: Container | undefined, path: string): string | undefined {
    if (!container) return;
    const parent = path.slice(0, path.lastIndexOf('/'));
    if (!parent) return;
    if (container.directories?.some((group) => group.destination === parent)) return parent;
    const directoryMounted = container.mounts.some(
        (m) => parent === m.destination || parent.startsWith(m.destination + '/'),
    );
    if (directoryMounted && (!container.paths.length || container.paths.includes(parent))) return parent;
}
export function translatedPath(container: Container | undefined, value: string, toHost: boolean) {
    const from = toHost ? 'destination' : 'source',
        to = toHost ? 'source' : 'destination';
    const p = value.replace(/\/$/, '');
    const matches = [...(container?.directories || []), ...(container?.mounts || [])]
        .filter((m) => p === m[from] || p.startsWith(m[from] + '/'))
        .sort((a, b) => b[from].length - a[from].length);
    const best = matches[0];
    if (!best || matches.some((m) => m[from] === best[from] && m[to] !== best[to])) return '';
    return best[to] + p.slice(best[from].length);
}
export function changedFiles(before: Workspace, after: Workspace) {
    if (before.token !== after.token || before.files.length !== after.files.length || before.grouped !== after.grouped)
        return true;
    return before.files.some((f, i) => {
        const current = after.files[i];
        return (
            f.name !== current.name ||
            f.modified !== current.modified ||
            f.size !== current.size ||
            f.pending !== current.pending ||
            f.backup !== current.backup ||
            f.containerName !== current.containerName
        );
    });
}
export function pendingLabel(w: Workspace, file: ConfigFile) {
    return w.individual && !file.containerName ? '待挂载' : '待加入启动参数';
}
export function directoryHint(w: Workspace) {
    return w.individual
        ? '当前逐个挂载文件。新文件保存到宿主机后，请补充 Docker 挂载，核对启动参数，重建容器并重新关联。'
        : '启动命令逐个指定配置文件。新增文件需加入启动参数，或改用 -confdir 加载整个目录。';
}
