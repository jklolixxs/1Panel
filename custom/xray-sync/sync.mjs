import {
  readFileSync,
  writeFileSync,
  mkdirSync,
  existsSync,
  renameSync,
  rmSync,
} from "node:fs";
import { resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { parseArgs } from "node:util";
import { digest, dir, extract } from "./extract.mjs";

const read = (name) => JSON.parse(readFileSync(name, "utf8"));
const format = (x) => JSON.stringify(x, null, 2) + "\n";
const different = (a, b) => JSON.stringify(a) !== JSON.stringify(b);
const changes = (a, b) =>
  [...new Set([...Object.keys(a), ...Object.keys(b)])]
    .sort()
    .filter((k) => different(a[k], b[k]));
const fieldSources = {
  xhttpMode: "frontend/src/schemas/protocols/stream/xhttp.ts",
  kcpMTU: "frontend/src/schemas/protocols/stream/kcp.ts",
  tunMTU: "frontend/src/schemas/protocols/inbound/tun.ts",
  ssMethod: "frontend/src/schemas/protocols/inbound/shadowsocks.ts",
  ssNetwork: "frontend/src/schemas/protocols/inbound/shadowsocks.ts",
  tunnelNetwork: "frontend/src/schemas/protocols/inbound/tunnel.ts",
};
const file = "core/custom/xray/defaults.json";
const root = resolve(dir, "../..");
const localPath = resolve(root, file);

export function compare(before, after, current) {
  const files = changes(before.files, after.files);
  const cases = changes(before.cases, after.cases);
  const capabilities = changes(before.capabilities, after.capabilities);
  const defaults = changes(before.defaults, after.defaults);
  const newProtocols = after.protocols.filter(
    (p) => !before.protocols.includes(p),
  );
  const removedProtocols = before.protocols.filter(
    (p) => !after.protocols.includes(p),
  );
  const dependencies = different(before.dependencies, after.dependencies);
  const reasons = [];
  if (different(before.protocols, after.protocols)) reasons.push("protocols");
  if (dependencies) reasons.push("dependencies");
  if (capabilities.length) reasons.push("capabilities");
  if (
    cases.some(
      (k) =>
        !(
          (k === "stream/xhttp" && defaults.includes("xhttpMode")) ||
          (k === "stream/kcp" && defaults.includes("kcpMTU")) ||
          (k === "tun" && defaults.includes("tunMTU")) ||
          (k === "shadowsocks" &&
            (defaults.includes("ssMethod") ||
              defaults.includes("ssNetwork"))) ||
          (k === "tunnel" && defaults.includes("tunnelNetwork"))
        ),
    )
  )
    reasons.push("wire");
  const proposal = { ...current };
  const { xhttpMode, kcpMTU, tunMTU, ssMethod } = after.defaults;
  for (const key of defaults) {
    const path = fieldSources[key];
    if (
      !Object.hasOwn(fieldSources, key) ||
      !files.includes(path) ||
      !before.masked[path] ||
      before.masked[path] !== after.masked[path] ||
      different(current[key], before.defaults[key]) ||
      (key === "xhttpMode" && !current.xhttpModes.includes(xhttpMode)) ||
      (key === "tunMTU" &&
        !(Number.isInteger(tunMTU) && tunMTU >= 1280 && tunMTU <= 65535)) ||
      (key === "ssMethod" &&
        (!current.methods.includes(ssMethod) ||
          ssMethod === "2022-blake3-chacha20-poly1305")) ||
      (["ssNetwork", "tunnelNetwork"].includes(key) &&
        !["tcp", "udp", "tcp,udp"].includes(after.defaults[key])) ||
      (key === "kcpMTU" &&
        !(Number.isInteger(kcpMTU) && kcpMTU >= 21 && kcpMTU <= 1460))
    ) {
      reasons.push("review-default:" + key);
    } else proposal[key] = after.defaults[key];
  }
  if (files.some((f) => !defaults.some((k) => fieldSources[k] === f)))
    reasons.push("source-review");
  const status = reasons.length
    ? "review"
    : defaults.length
      ? "candidate"
      : "unrelated";
  return {
    status,
    reasons,
    files,
    cases,
    capabilities,
    defaults,
    dependencies,
    newProtocols,
    removedProtocols,
    ...(status === "candidate" ? { proposal } : {}),
  };
}

// Emit a small Git-compatible patch for approved destinations only. A review
// never advances the accepted snapshot or writes to the production generator.
function patch(before, after) {
  const a = format(before).trimEnd().split("\n");
  const b = format(after).trimEnd().split("\n");
  return [
    "--- a/" + file,
    "+++ b/" + file,
    "@@ -1," + a.length + " +1," + b.length + " @@",
    ...a.map((line) => "-" + line),
    ...b.map((line) => "+" + line),
    "",
  ].join("\n");
}

function writeJSON(path, value) {
  writeFileSync(path + ".tmp", format(value));
  renameSync(path + ".tmp", path);
}

export function record(out, commit, baseline, result, local, snapshot) {
  mkdirSync(out, { recursive: true });
  const last = resolve(out, "state.json");
  const pending = new Map(
    (existsSync(last) ? read(last).pending : []).map((p) => [p.commit, p]),
  );
  if (baseline.accepted) pending.delete(baseline.accepted);
  if (result.status !== "unrelated")
    pending.set(commit, {
      commit,
      status: result.status,
      reasons: result.reasons,
    });
  const report = {
    checked: commit,
    reference: baseline.reference,
    accepted: baseline.accepted,
    ...result,
  };
  const candidate = resolve(out, "candidate.patch");
  rmSync(candidate, { force: true });
  if (result.proposal) writeFileSync(candidate, patch(local, result.proposal));
  if (snapshot && result.status !== "unrelated")
    writeJSON(resolve(out, commit + ".json"), { ...report, snapshot });
  writeJSON(resolve(out, "report.json"), report);
  writeJSON(last, {
    checked: commit,
    accepted: baseline.accepted,
    pending: [...pending.values()],
  });
  return report;
}

async function main() {
  const { values } = parseArgs({
    options: {
      source: { type: "string" },
      commit: { type: "string" },
      out: { type: "string", default: resolve(dir, "out") },
      "base-source": { type: "string" },
    },
  });
  const commit = values.commit;
  if (!values.source || !/^[0-9a-f]{40}$/.test(commit || "")) {
    throw Error(
      "Usage: node sync.mjs --source <3x-ui checkout> --commit <40 lower-case hex> [--base-source <reference checkout>] [--out <dir>]",
    );
  }
  const baseline = read(resolve(dir, "baseline.json"));
  const local = read(localPath);
  const out = resolve(values.out);
  let result, snapshot;
  try {
    const before = values["base-source"]
      ? await extract(values["base-source"])
      : baseline.snapshot;
    if (digest(before) !== digest(baseline.snapshot))
      throw Error("Reference mismatch");
    snapshot = await extract(values.source);
    const protocols = read(resolve(root, "core/custom/xray/protocols.json"))
      .map((p) => p.id)
      .sort();
    if (different(protocols, [...before.protocols].sort()))
      throw Error("Refresh generator protocol reference");
    result = compare(before, snapshot, local);
  } catch {
    // No raw source, stack, exception text, credentials or process env in artifacts.
    result = { status: "failed", reasons: ["extraction-or-baseline"] };
  }
  const report = record(out, commit, baseline, result, local, snapshot);
  console.log(JSON.stringify(report, null, 2));
  if (result.status === "review" || result.status === "failed")
    process.exitCode = 2;
}

if (
  process.argv[1] &&
  resolve(process.argv[1]) === fileURLToPath(import.meta.url)
)
  await main();
