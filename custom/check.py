"""Basic invariants for a proposed upstream update. Run from the checkout root."""
import json
import sys
from pathlib import Path

required = {
    'core/constant/common.go': ['"/websites/xray"', '"/personal"', '"/personal/mobile"', '"/personal/waf"', '"/personal/nodes"', '"/personal/reports"', '"/personal/monitor"', '"/personal/sync"', '"/personal/integrity"', '"/personal/availability"', '"/personal/appearance"'],
    'core/server/server.go': ['server.ServeTLS(', 'constant.CertStore.Load()'],
    'core/init/hook/hook.go': ['paneltls.Bootstrap', 'global.CONF.Conn.SSL = constant.StatusEnable'],
    'core/app/service/setting.go': ['req.SSL != constant.StatusEnable'],
    'core/cmd/server/cmd/reset.go': ['paneltls.Reset('],
    'core/app/service/upgrade.go': ['jklolixxs/1Panel/releases'],
    'core/router/common.go': ['&CustomRouter{}'],
    'core/router/ro_custom.go': ['customAdmin', 'CheckCSRFToken', '/edge/preview', '/edge/apply'],
    'core/init/migration/migrate.go': ['migrations.AddCustomMenu','migrations.AddPersonalMenu'],
    'core/router/ro_personal.go': ['personalRoutes', 'localOps().StartChecks()', '/report','/guard','/services','/look'],
    'frontend/src/routers/modules/personal.ts': ['PersonalMobile','PersonalWaf','PersonalNodes','PersonalReports',
        'PersonalMonitor','PersonalSync','PersonalIntegrity','PersonalAvailability','PersonalAppearance'],
    'custom/services/1panel-personal.service': ['DynamicUser=yes','NoNewPrivileges=yes','LoadCredential='],
    'custom/services/peers.go': ['RequireAndVerifyClientCert', 'MinVersion:', 'tls.VersionTLS13'],
    'custom/services/gateway.go': ['@owasp_crs/', 'SecAuditEngine Off', '127.0.0.1:'],
    'core/cmd/server/docs/x-log.json': ['/core/custom/edge/apply','/core/custom/guard','/core/custom/services'],
    'custom/installer/upgrade.sh': ['sha256sum -c', 'personal-state', 'trap recover EXIT'],
    'core/init/migration/helper/menu.go': ['PersonalXray', '/websites/xray'],
    'agent/app/service/website_listen.go': ['guardEdge('],
    'agent/app/service/website_ssl.go': ['guardEdge('],
    'frontend/src/routers/modules/website.ts': ['PersonalXray', 'views/custom/edge/index.vue'],
    'frontend/src/views/custom/edge/index.vue': ['OpenResty 与 Xray', '1pctl edge enable'],
    'custom/installer/install.sh': ['https://%s', 'panel-ips', '--cacert', '1panel-custom/'],
    'custom/installer/1pctl': ['edge/control.sh', 'ORIGINAL_VERSION='+json.loads(Path('custom/upstream.json').read_text())['version']],
    'custom/edge/serve.mjs': ['1panel-edge', 'control.sock'],
    'custom/edge/1panel-edge.service': ['DynamicUser=yes', 'NoNewPrivileges=yes'],
}
forbidden = {
    'core/server/server.go': ['server.Serve(', 'handleMuxHttpConn'],
    'custom/services/peers.go': ['InsecureSkipVerify'],
    'custom/services/gateway.go': ['.Message()', '.MatchedDatas()', '.AuditLog()'],
    'custom/installer/install.sh': ['http://$PUBLIC_IP', 'http://$LOCAL_IP'],
    'custom/installer/quick_start.sh': ['resource.1panel.pro', 'resource.fit2cloud.com'],
}
failed = []
for name, items in required.items():
    content = Path(name).read_text(encoding='utf-8')
    failed.extend((name, 'missing', item) for item in items if item not in content)
for name, items in forbidden.items():
    content = Path(name).read_text(encoding='utf-8')
    failed.extend((name, 'unexpected', item) for item in items if item in content)
key = Path('custom/release.pub').read_text().strip()
quick = Path('custom/installer/quick_start.sh').read_text()
if key not in quick or 'PANEL_CUSTOM_VERSION:-'+json.loads(Path('custom/upstream.json').read_text())['version'] not in quick:
    failed.append(('quick_start.sh','signing key/version','unexpected'))
if failed:
    sys.exit(str(failed))
print('PASS: HTTPS only, personal updater, Xray route, menu, dependencies and site guards')
