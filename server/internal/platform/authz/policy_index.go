package authz

import (
	"regexp"
	"strings"

	"github.com/casbin/casbin/v2"
)

type methodPatterns map[string][]*regexp.Regexp

// Casbin keyMatch2 expands slash-wildcards and colon parameters before
// matching the resulting regular expression against the full path.
var pathParameter = regexp.MustCompile(`:[^/]+`)

func indexPolicies(enforcer *casbin.Enforcer) map[string]methodPatterns {
	policies, err := enforcer.GetNamedPolicy("p")
	if err != nil {
		return nil
	}
	index := make(map[string]methodPatterns)
	compiled := make(map[string]*regexp.Regexp)
	for _, policy := range policies {
		if len(policy) != 3 {
			return nil
		}
		subject, path, method := policy[0], policy[1], policy[2]
		pattern := compiled[path]
		if pattern == nil {
			expression := pathParameter.ReplaceAllString(strings.ReplaceAll(path, "/*", "/.*"), "[^/]+")
			pattern, err = regexp.Compile("^" + expression + "$")
			if err != nil {
				// Preserve Casbin's handling of malformed policy expressions.
				return nil
			}
			compiled[path] = pattern
		}
		if index[subject] == nil {
			index[subject] = make(methodPatterns)
		}
		index[subject][method] = append(index[subject][method], pattern)
	}
	return index
}

func (s *policySnapshot) enforce(subject, path, method string) (bool, error) {
	if s.policies == nil {
		return s.enforcer.Enforce(subject, path, method)
	}
	// Casbin's role manager supplies direct and inherited roles and applies
	// its hierarchy limit. The allow-only model succeeds on any match.
	roles, err := s.enforcer.GetNamedImplicitRolesForUser("g", subject)
	if err != nil {
		return false, err
	}
	for _, role := range append(roles, subject) {
		policies := s.policies[role]
		for _, pattern := range policies[method] {
			if pattern.MatchString(path) {
				return true, nil
			}
		}
		if method != "*" {
			for _, pattern := range policies["*"] {
				if pattern.MatchString(path) {
					return true, nil
				}
			}
		}
	}
	return false, nil
}
