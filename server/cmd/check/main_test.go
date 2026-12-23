package main

import "testing"

func TestValidate(t *testing.T) {
	base := []string{"000016_base.up.sql", "000016_base.down.sql"}
	for _, tc := range []struct {
		name  string
		files []string
		ok    bool
	}{
		{"empty", nil, false},
		{"existing", base, true},
		{"new", []string{"000017_a_2.up.sql", "000017_a_2.down.sql"}, true},
		{"invalid", []string{"000017_A.up.sql", "000017_A.down.sql"}, false},
		{"missing", []string{"000017_a.down.sql"}, false},
		{"duplicate", []string{"000017_a.up.sql", "000017_a.down.sql", "000017_b.up.sql", "000017_b.down.sql"}, false},
		{"old", []string{"000015_a.up.sql", "000015_a.down.sql"}, false},
		{"renamed", []string{"000016_a.up.sql", "000016_a.down.sql"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := validate(tc.files, base); (err == nil) != tc.ok {
				t.Fatalf("validate returned %v, want success=%t", err, tc.ok)
			}
		})
	}
	if validate([]string{"000000_a.up.sql", "000000_a.down.sql"}, nil) == nil {
		t.Fatal("accepted zero version")
	}
}
