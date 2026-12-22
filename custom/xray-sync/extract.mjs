import { createHash } from "node:crypto";
import { readdirSync, readFileSync, realpathSync, lstatSync } from "node:fs";
import { resolve, relative, dirname, isAbsolute, sep, posix } from "node:path";
import { fileURLToPath } from "node:url";
import { build } from "esbuild";
import { getQuickJS, shouldInterruptAfterDeadline } from "quickjs-emscripten";

export const dir = dirname(fileURLToPath(import.meta.url));
function ordered(value) {
  if (Array.isArray(value)) return value.map(ordered);
  if (value && typeof value === "object")
    return Object.fromEntries(
      Object.keys(value)
        .sort()
        .map((k) => [k, ordered(value[k])]),
    );
  return value;
}
export const digest = (data) =>
  createHash("sha256")
    .update(typeof data === "string" ? data : JSON.stringify(ordered(data)))
    .digest("hex");
export function source(root, name) {
  const path = resolve(root, name);
  const rel = relative(root, realpathSync(path));
  const info = lstatSync(path);
  if (
    isAbsolute(rel) ||
    rel.split(sep)[0] === ".." ||
    !info.isFile() ||
    info.size > 4 * 1024 * 1024
  )
    throw Error("Unusable upstream file");
  return readFileSync(path, "utf8").replaceAll("\r\n", "\n");
}

// Do not install upstream dependencies, evaluate upstream JS on the host, or
// grant the snapshot access to the filesystem, the network or environment.
async function runFixtures(root, files) {
  const plugin = {
    name: "upstream",
    setup(b) {
      b.onResolve({ filter: /.*/ }, ({ path, importer, namespace }) => {
        if (namespace !== "upstream" && !path.startsWith("@/")) return;
        if (path === "zod")
          return { path: resolve(dir, "node_modules/zod/index.js") };
        if (!path.startsWith("@/") && !path.startsWith("."))
          throw Error("New upstream dependency");
        const base = path.startsWith("@/")
          ? "frontend/src/" + path.slice(2)
          : posix.join(posix.dirname(importer), path);
        if (!posix.normalize(base).startsWith("frontend/src/"))
          throw Error("Unexpected import");
        for (const name of [base + ".ts", base + "/index.ts", base]) {
          if (!name.endsWith(".ts")) continue;
          try {
            const text = source(root, name);
            files[name] = digest(text);
            return { path: name, namespace: "upstream", pluginData: text };
          } catch (e) {
            if (e.code !== "ENOENT") throw e;
          }
        }
        throw Error("Missing upstream module");
      });
      b.onLoad({ filter: /.*/, namespace: "upstream" }, (args) => ({
        contents: args.pluginData,
        loader: "ts",
      }));
    },
  };
  const bundle = await build({
    absWorkingDir: dir,
    entryPoints: ["fixtures.ts"],
    bundle: true,
    write: false,
    format: "iife",
    platform: "browser",
    logLevel: "silent",
    plugins: [plugin],
    tsconfigRaw: {},
  });
  const vm = await getQuickJS();
  const raw = vm.evalCode(bundle.outputFiles[0].text + "\n;globalThis.result", {
    memoryLimitBytes: 96 * 1024 * 1024,
    shouldInterrupt: shouldInterruptAfterDeadline(Date.now() + 6000),
  });
  if (typeof raw !== "string" || raw.length > 512 * 1024)
    throw Error("Unexpected result");
  const out = JSON.parse(raw);
  if (
    !Array.isArray(out.protocols) ||
    !out.protocols.length ||
    out.protocols.some((x) => !/^[a-z0-9_-]{1,32}$/.test(x)) ||
    Object.keys(out.cases).length < out.protocols.length
  )
    throw Error("Incomplete sample set");
  return out;
}

// Always scan the tracked trees, including new/removed files. This is
// independent of Git's rename heuristic and of the sample coverage.
function* walk(root, name) {
  for (const item of readdirSync(resolve(root, name), {
    withFileTypes: true,
  }).sort((a, b) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0))) {
    const file = name + "/" + item.name;
    if (item.isSymbolicLink()) throw Error("Unexpected source symlink");
    if (item.isDirectory()) yield* walk(root, file);
    else if (item.isFile()) yield file;
  }
}

function backend(root, files) {
  for (const file of walk(root, "internal")) {
    if (!file.endsWith(".go") || file.endsWith("_test.go")) continue;
    const code = source(root, file);
    // Scope multi-purpose files to generator/validation functions. A changed
    // Go path is always review-only, even if all TS examples are unchanged.
    const relevant = code
      .split(/^(?=func |type |const |var )/m)
      .filter((block) => {
        const head = block.split("\n", 1)[0];
        if (!/^(?:func |type |const |var )/.test(head)) return false;
        if (
          /GenXrayInboundConfig|buildXrayConfig|[Vv]alidateInboundBuildInput|inboundCanEnableTlsFlow/.test(
            head,
          )
        )
          return true;
        if (
          /^internal\/(?:database\/model|web\/service|xray|util\/wirecodec|config)\//.test(
            file,
          )
        ) {
          if (
            /(?:[Vv]alidate|[Nn]ormalize|[Ss]anitize|[Hh]eal|[Ss]trip|[Cc]onvert|[Ll]ift|[Pp]arse|[Bb]uild|[Gg]en)[^(]*(?:Vless|Vmess|Reality|TLS|Tls|XHTTP|Xhttp|XDrive|StreamSettings|Wireguard|Shadowsocks|Masque|Hysteria|Tuic|Mtproto|Amneziawg|InboundSettings|FinalMask)/i.test(
              head,
            )
          )
            return true;
          if (/^type (?:InboundConfig|Protocol|Inbound|Client) /.test(head))
            return true;
          if (/^const /.test(head) && /\bProtocol\s*=/.test(block)) return true;
        }
        return (
          /(?:\/mtproto|\/amneziawg|\/tuic|\/maskcompat)/.test(file) &&
          /[Cc]onfig|[Ss]ettings|[Vv]alidate|[Nn]ormalize/.test(head)
        );
      });
    if (relevant.length)
      files[file] = digest(
        relevant
          .join("")
          .replace(/^\s*\/\/.*$/gm, "")
          .trim(),
      );
  }
  const deps = source(root, "go.mod")
    .split("\n")
    .map((l) => l.trim())
    .filter((l) =>
      /(?:xtls\/xray-core|xtls\/reality|amneziawg-go|\/mtg|sing-box|go-json|json-iterator)/i.test(
        l,
      ),
    );
  if (
    !deps.find((l) => l.includes("xtls/xray-core")) ||
    !files["internal/database/model/model.go"] ||
    !files["internal/web/service/xray.go"]
  )
    throw Error("Missing backend reference");
  const pkg = JSON.parse(source(root, "frontend/package.json"));
  return { go: deps, zod: pkg.dependencies.zod };
}

function normalized(file, text) {
  if (file.endsWith("/stream/xhttp.ts"))
    return text.replace(
      /mode:\s*XHttpModeSchema\.default\(['"][a-z-]+['"]\)/,
      "mode: XHttpModeSchema.default(X)",
    );
  if (file.endsWith("/stream/kcp.ts"))
    return text.replace(
      /(mtu:\s*z\.number\(\)\.int\(\)\.min\(21\)\.max\(1460\)\.default\()\d+\)/,
      "$1X)",
    );
  if (file.endsWith("/inbound/tun.ts"))
    return text.replace(
      /(mtu:\s*z\.number\(\)\.int\(\)\.min\(0\)\.default\()\d+\)/,
      "$1X)",
    );
  if (file.endsWith("/inbound/shadowsocks.ts"))
    return text
      .replace(
        /method:\s*SSInboundMethodSchema\.default\(['"][a-z0-9-]+['"]\)/,
        "method: SSInboundMethodSchema.default(X)",
      )
      .replace(
        /network:\s*SSNetworkSchema\.default\(['"][a-z,]+['"]\)/,
        "network: SSNetworkSchema.default(X)",
      );
  if (file.endsWith("/inbound/tunnel.ts"))
    return text.replace(
      /allowedNetwork:\s*TunnelNetworkSchema\.default\(['"][a-z,]+['"]\)/,
      "allowedNetwork: TunnelNetworkSchema.default(X)",
    );
  return text;
}

export async function extract(root) {
  root = realpathSync(root);
  const files = {};
  const result = await runFixtures(root, files);
  for (const file of walk(root, "frontend/src")) {
    if (!/\.tsx?$/.test(file) || /\.(test|spec)\.tsx?$/.test(file)) continue;
    if (
      /\/schemas\/(?:forms\/inbound|protocols\/(?:inbound|stream|security|shared)\/|api\/inbound)/.test(
        file,
      ) ||
      /\/lib\/xray\/(?:forms\/|inbound-(?:defaults|tls-defaults)|vless-encryption|amneziawg-obfuscation)/.test(
        file,
      )
    ) {
      // React layout or labels are not generator behavior.
      const code = source(root, file);
      if (file.endsWith(".tsx")) {
        const fields = Array.from(
          code.matchAll(
            /(?:name|path|field|defaultValue)=['"{]([^'"}]*?)['"}]/g,
          ),
          (m) => m[1],
        );
        if (fields.length) files[file] = digest(fields.sort());
      } else files[file] = digest(code);
    }
  }
  const masked = {};
  for (const file of Object.keys(files)) {
    if (
      /\/(?:stream\/(?:kcp|xhttp)|inbound\/(?:shadowsocks|tunnel|tun))\.ts$/.test(
        file,
      )
    )
      masked[file] = digest(normalized(file, source(root, file)));
  }
  const dependencies = backend(root, files);
  const hashes = (entries) =>
    Object.fromEntries(
      Object.entries(entries)
        .sort(([a], [b]) => (a < b ? -1 : 1))
        .map(([k, v]) => [k, digest(v)]),
    );
  const { protocols, defaults, cases, combinations } = result;
  return {
    protocols,
    defaults,
    dependencies,
    cases: hashes(cases),
    capabilities: Object.fromEntries(
      protocols.map((p) => [
        p,
        digest(
          Object.entries(combinations).filter(([k]) => k.startsWith(p + "/")),
        ),
      ]),
    ),
    masked,
    files: Object.fromEntries(
      Object.keys(files)
        .sort()
        .map((k) => [k, files[k]]),
    ),
  };
}
