// Compiled with the selected 3x-ui source, executed inside QuickJS (no host APIs).
import { ProtocolSchema } from "@/schemas/primitives/protocol";
import {
  InboundSettingsSchema,
  TunInboundSettingsSchema,
  ShadowsocksInboundSettingsSchema,
  TunnelInboundSettingsSchema,
} from "@/schemas/protocols/inbound";
import { XHttpModeSchema } from "@/schemas/protocols/stream/xhttp";
import { SSMethodSchema } from "@/schemas/protocols/shared/shadowsocks";
import {
  canEnableTls,
  canEnableReality,
  canEnableTlsFlow,
} from "@/lib/xray/protocol-capabilities";
import { fillStreamDefaults } from "@/lib/xray/stream-defaults";
import {
  rawInboundToFormValues,
  formValuesToWirePayload,
} from "@/lib/xray/inbound-form-adapter";

const networks = [
  "tcp",
  "ws",
  "httpupgrade",
  "grpc",
  "xhttp",
  "xdrive",
  "kcp",
  "hysteria",
  "masque",
];
const clients = ["a", "b"].map((email, i) => ({
  email,
  id: "00000000-0000-4000-8000-00000000000" + i,
  enable: true,
  password: "sample-password-" + i,
  auth: "sample-auth-" + i,
}));
const sample: Record<string, unknown> = {
  vless: { decryption: "none", clients },
  vmess: { clients },
  trojan: { clients },
  shadowsocks: { method: "aes-256-gcm", clients },
  hysteria: { version: 2, clients },
  tunnel: {
    allowedNetwork: "tcp",
    rewriteAddress: "127.0.0.1",
    rewritePort: 8000,
  },
  http: { accounts: [{ user: "example", pass: "sample" }] },
  mixed: { auth: "password", accounts: [{ user: "example", pass: "sample" }] },
  tun: { name: "test0" },
  wireguard: { secretKey: "sample", peers: [] },
  masque: {
    address: ["10.0.0.1/24"],
    clients: [{ email: "test", password: "sample" }],
  },
  tuic: { clients },
  amneziawg: { server: {}, clients: [] },
  mtproto: { clients: [] },
};
function wire(protocol: string, network?: string) {
  const settings = sample[protocol] || {};
  const parsed = InboundSettingsSchema.safeParse({ protocol, settings });
  const form = rawInboundToFormValues({
    protocol,
    tag: "example",
    listen: "127.0.0.1",
    port: 20080,
    settings,
    streamSettings: network
      ? fillStreamDefaults({ network, security: "none" })
      : undefined,
  });
  const result = formValuesToWirePayload(form);
  return {
    valid: parsed.success,
    defaults: parsed.success
      ? parsed.data.settings
      : parsed.error.issues.map((e) => [e.path, e.code]),
    inbound: {
      tag: result.tag,
      listen: result.listen,
      port: result.port,
      protocol: result.protocol,
      settings: JSON.parse(result.settings),
      streamSettings: result.streamSettings
        ? JSON.parse(result.streamSettings)
        : undefined,
    },
  };
}
const protocols = ProtocolSchema.options;
const combinations = {};
const cases = {};
for (const protocol of protocols) {
  cases[protocol] = wire(protocol);
  for (const network of networks) {
    const model = {
      protocol,
      settings: { network: "tcp" },
      streamSettings: { network },
    };
    combinations[protocol + "/" + network] = [
      canEnableTls(model),
      canEnableReality(model),
      ...["none", "tls", "reality"].map((security) =>
        canEnableTlsFlow({ ...model, streamSettings: { network, security } }),
      ),
    ];
  }
}
for (const network of networks)
  cases["stream/" + network] = wire("vless", network);
const defaults = {
  xhttpMode: fillStreamDefaults({ network: "xhttp" }).xhttpSettings.mode,
  xhttpModes: XHttpModeSchema.options,
  kcpMTU: fillStreamDefaults({ network: "kcp" }).kcpSettings.mtu,
  tunMTU: TunInboundSettingsSchema.parse({}).mtu,
  ssMethod: ShadowsocksInboundSettingsSchema.parse({}).method,
  ssNetwork: ShadowsocksInboundSettingsSchema.parse({}).network,
  tunnelNetwork: TunnelInboundSettingsSchema.parse({}).allowedNetwork,
  methods: SSMethodSchema.options,
};
globalThis.result = JSON.stringify({
  protocols,
  defaults,
  combinations,
  cases,
});
