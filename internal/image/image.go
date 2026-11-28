// Package image defines the validated v1 base-image set from ADR-0002.
// It does not know about container runtimes.
package image

import "fmt"

const (
	// Debian is the v1 default image.
	Debian = "debian:12-slim"
	// Alpine is the v1 alternative image.
	Alpine = "alpine:3.20"
)

var supported = []string{Debian, Alpine}

// Default returns the documented default image.
func Default() string {
	return Debian
}

// Supported returns the supported image identifiers in stable order.
func Supported() []string {
	out := make([]string, len(supported))
	copy(out, supported)
	return out
}

// IsSupported reports whether an image identifier is allowed in v1.
func IsSupported(name string) bool {
	for _, candidate := range supported {
		if candidate == name {
			return true
		}
	}
	return false
}

// Validate rejects arbitrary image strings with an actionable error.
func Validate(name string) error {
	if !IsSupported(name) {
		return fmt.Errorf("unsupported base image %q; supported: %v", name, Supported())
	}
	return nil
}
