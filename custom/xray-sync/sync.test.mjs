import test from "node:test";
import assert from "node:assert/strict";
import {
  mkdtempSync,
  readFileSync,
  cpSync,
  writeFileSync,
  mkdirSync,
  rmSync,
  existsSync,
} from "node:fs";
import { execFileSync } from "node:child_process";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { extract, dir } from "./extract.mjs";
import { compare, record } from "./sync.mjs";

const base = {
  protocols: ["vless", "vmess"],
  defaults: {
    xhttpMode: "auto",
    xhttpModes: ["auto", "packet-up", "stream-up", "stream-one"],
    kcpMTU: 1350,
    methods: ["aes-256-gcm"],
  },
  dependencies: { go: ["xray"], zod: "4.6.7" },
  files: {
    "frontend/src/schemas/protocols/stream/xhttp.ts": "x",
    "frontend/src/schemas/protocols/stream/kcp.ts": "k",
    "internal/database/model/model.go": "m",
    "internal/web/service/xray.go": "s",
  },
  masked: {
    "frontend/src/schemas/protocols/stream/xhttp.ts": "x",
    "frontend/src/schemas/protocols/stream/kcp.ts": "k",
  },
  cases: { vless: "v", "stream/xhttp": "xh", "stream/kcp": "kp" },
  capabilities: { vless: "v" },
};
const clone = (value) => structuredClone(value);

test("unchanged source is unrelated", () => {
  const result = compare(base, clone(base), base.defaults);
  assert.equal(result.status, "unrelated");
  assert.deepEqual(result.reasons, []);
});

test("new or renamed tracked source requires review even with no sample difference", () => {
  const after = clone(base);
  after.files["frontend/src/schemas/protocols/inbound/new.ts"] = "changed";
  assert.equal(compare(base, after, base.defaults).status, "review");
});

test("default-only change is a candidate", () => {
  const after = clone(base);
  after.defaults.xhttpMode = "stream-up";
  after.files["frontend/src/schemas/protocols/stream/xhttp.ts"] = "new";
  const result = compare(base, after, base.defaults);
  assert.equal(result.status, "candidate");
  assert.equal(result.proposal.xhttpMode, "stream-up");
});

test("protocol, backend, capability and mixed changes require review", () => {
  const after = clone(base);
  after.protocols.push("newproto");
  after.dependencies.go.push("new-dependency");
  after.capabilities.vless = "changed";
  after.cases.vless = "changed";
  const result = compare(base, after, base.defaults);
  assert.equal(result.status, "review");
  assert.ok(result.reasons.includes("protocols"));
  assert.ok(result.reasons.includes("dependencies"));
  assert.ok(result.reasons.includes("capabilities"));
  assert.ok(result.reasons.includes("wire"));
});

test("candidate cannot overwrite a locally changed default", () => {
  const after = clone(base);
  after.defaults.xhttpMode = "stream-up";
  after.files["frontend/src/schemas/protocols/stream/xhttp.ts"] = "new";
  const result = compare(base, after, {
    ...base.defaults,
    xhttpMode: "packet-up",
  });
  assert.equal(result.status, "review");
  assert.ok(result.reasons.includes("review-default:xhttpMode"));
});
test("failed checks stay pending on retry and subsequent unrelated work", (t) => {
  const out = mkdtempSync(join(tmpdir(), "xray-state-"));
  t.after(() => rmSync(out, { recursive: true, force: true }));
  const baseline = { reference: "a".repeat(40), accepted: null };
  const save = (c, status) =>
    record(out, c.repeat(40), baseline, { status, reasons: [] }, base.defaults);
  save("b", "failed");
  save("b", "failed");
  save("c", "unrelated");
  const state = JSON.parse(readFileSync(join(out, "state.json"), "utf8"));
  assert.equal(state.checked, "c".repeat(40));
  assert.equal(state.pending.length, 1);
  assert.equal(state.pending[0].commit, "b".repeat(40));
  assert.equal(state.accepted, null);
  assert.equal(existsSync(join(out, "candidate.patch")), false);
});

const reference = process.env.THREEXUI_REFERENCE;
test(
  "replay the pinned snapshot on disposable upstream sources",
  { skip: !reference },
  async (t) => {
    const work = mkdtempSync(join(tmpdir(), "xray-fixture-"));
    t.after(() => rmSync(work, { recursive: true, force: true }));
    for (const name of [
      "frontend/src",
      "frontend/package.json",
      "internal",
      "go.mod",
    ]) {
      cpSync(join(reference, name), join(work, name), { recursive: true });
    }
    const baseline = JSON.parse(
      readFileSync(join(dir, "baseline.json"), "utf8"),
    );
    const original = await extract(work);
    assert.deepEqual(original, baseline.snapshot);
    const read = (name) => readFileSync(join(work, name), "utf8");
    const write = (name, v) => writeFileSync(join(work, name), v);
    const run = async () =>
      compare(original, await extract(work), original.defaults);
    const unrelated = "frontend/src/pages/subscription.tsx";
    mkdirSync(join(work, "frontend/src/pages"), { recursive: true });
    write(unrelated, 'export const label = "example"');
    write(
      "internal/web/service/xray.go",
      read("internal/web/service/xray.go") + "\nfunc updateBilling() {}\n",
    );
    assert.equal((await run()).status, "unrelated");
    const x = "frontend/src/schemas/protocols/stream/xhttp.ts";
    const previous = read(x);
    write(
      x,
      previous.replace(
        "XHttpModeSchema.default('auto')",
        "XHttpModeSchema.default('packet-up')",
      ),
    );
    const candidate = await run();
    assert.equal(candidate.status, "candidate");
    assert.deepEqual(candidate.files, [x]);
    assert.equal(candidate.proposal.xhttpMode, "packet-up");
    write(x, previous);
    const k = "frontend/src/schemas/protocols/stream/kcp.ts";
    const old = read(k);
    write(k, old.replace("default(1350)", "default(1320)"));
    assert.equal((await run()).proposal.kcpMTU, 1320);
    write(k, old);
    for (const [file, from, to, field, expected] of [
      ["tun", "default(1500)", "default(1480)", "tunMTU", 1480],
      [
        "shadowsocks",
        "default('2022-blake3-aes-256-gcm')",
        "default('aes-256-gcm')",
        "ssMethod",
        "aes-256-gcm",
      ],
      [
        "shadowsocks",
        "default('tcp,udp')",
        "default('tcp')",
        "ssNetwork",
        "tcp",
      ],
      [
        "tunnel",
        "default('tcp,udp')",
        "default('udp')",
        "tunnelNetwork",
        "udp",
      ],
    ]) {
      const filename = "frontend/src/schemas/protocols/inbound/" + file + ".ts";
      const originalFile = read(filename);
      write(filename, originalFile.replace(from, to));
      const check = await run();
      assert.equal(check.status, "candidate", JSON.stringify(check));
      assert.equal(check.proposal[field], expected);
      write(filename, originalFile);
    }
    const caps = "frontend/src/lib/xray/protocol-capabilities.ts";
    const capSource = read(caps);
    write(caps, capSource.replace("['vless', 'trojan']", "['vless']"));
    assert.ok((await run()).capabilities.includes("trojan"));
    write(caps, capSource);
    const protocol = "frontend/src/schemas/primitives/protocol.ts";
    const previousProtocol = read(protocol);
    write(
      protocol,
      previousProtocol.replace("  'vmess',", "  'newproto', 'vmess',"),
    );
    assert.deepEqual((await run()).newProtocols, ["newproto"]);
    write(protocol, previousProtocol);
    const oldGo = read("go.mod");
    write("go.mod", oldGo.replace("20261109052709", "20261119052709"));
    assert.equal((await run()).dependencies, true);
    write("go.mod", oldGo);
    write(x, "export const broken = ");
    await assert.rejects(extract(work));
  },
);

test("a candidate applies to only the generator defaults and reverses cleanly", (t) => {
  const root = mkdtempSync(join(tmpdir(), "xray-patch-"));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const file = "core/custom/xray/defaults.json";
  const target = join(root, file);
  mkdirSync(join(root, "core/custom/xray"), { recursive: true });
  const current = readFileSync(join(dir, "../..", file), "utf8").replaceAll(
    "\r\n",
    "\n",
  );
  writeFileSync(target, current);
  const git = (...args) =>
    execFileSync("git", ["-c", "core.autocrlf=false", ...args], {
      cwd: root,
      stdio: "pipe",
    });
  git("init", "--quiet");
  const before = JSON.parse(current);
  const proposal = { ...before, kcpMTU: before.kcpMTU === 1320 ? 1330 : 1320 };
  const out = join(root, "report");
  const rev = "a".repeat(40);
  const snapshot = { reference: "b".repeat(40), accepted: null };
  record(
    out,
    rev,
    snapshot,
    { status: "candidate", reasons: [], proposal },
    before,
  );
  const path = join(out, "candidate.patch");
  git("apply", "--check", path);
  git("apply", path);
  assert.deepEqual(JSON.parse(readFileSync(target)), proposal);
  git("apply", "--reverse", path);
  assert.equal(readFileSync(target, "utf8"), current);
  record(out, rev, snapshot, { status: "unrelated", reasons: [] }, before);
  assert.equal(existsSync(path), false);
});
