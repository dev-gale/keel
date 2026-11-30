package auth

import "net/url"

// sameOrigin reports whether origin is covered by the configured allowlist.
// Entries may be a full origin, a bare host or a scheme plus host.
func sameOrigin(origin string, allowed []string) bool {
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	for _, item := range allowed {
		if item == origin || item == u.Host || item == u.Scheme+"://"+u.Host {
			return true
		}
	}
	return false
}
