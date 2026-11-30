package session

import (
	"sort"
	"strings"
)

// DefaultTenantID is the tenant that owns platform administration.
const DefaultTenantID int64 = 1

// Truncate limits value to max runes.
func Truncate(value string, max int) string {
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max])
}

// SummarizeAgent derives a device label from a User-Agent string.
func SummarizeAgent(ua string) string {
	lower := strings.ToLower(ua)
	switch {
	case strings.Contains(lower, "edg"):
		return "Edge"
	case strings.Contains(lower, "chrome"):
		return "Chrome"
	case strings.Contains(lower, "safari"):
		return "Safari"
	case strings.Contains(lower, "firefox"):
		return "Firefox"
	default:
		return "Browser"
	}
}

// IsSuper reports whether the role codes grant platform super administration.
func IsSuper(roles []string) bool {
	for _, role := range roles {
		if role == "super_admin" {
			return true
		}
	}
	return false
}

func roleCodes(roles []string) []string {
	codes := append([]string(nil), roles...)
	sort.Strings(codes)
	return codes
}
