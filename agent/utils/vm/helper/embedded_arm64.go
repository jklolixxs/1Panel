//go:build arm64 && !personal_external_kvm

package helper

import _ "embed"

//go:embed bin/1panel-kvm-arm64
var embeddedHelper []byte

func embeddedHelperBytes() ([]byte, bool) {
	return embeddedHelper, len(embeddedHelper) > 0
}
