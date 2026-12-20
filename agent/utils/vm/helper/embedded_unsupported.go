//go:build personal_external_kvm || (!amd64 && !arm64)

package helper

func embeddedHelperBytes() ([]byte, bool) {
	return nil, false
}
