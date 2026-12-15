package service

import "testing"

func TestNormalizeTimestampRFC3339(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "rfc3339", in: "2026-12-15T15:04:05Z", want: "2026-12-15T15:04:05Z"},
		{name: "legacy sql", in: "2026-12-15 15:04:05", want: "2026-12-15T15:04:05Z"},
		{name: "invalid", in: "Nunca", want: ""},
		{name: "empty", in: "", want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := normalizeTimestampRFC3339(tc.in)
			if tc.want == "" {
				if got != nil {
					t.Fatalf("expected nil, got %q", *got)
				}
				return
			}
			if got == nil || *got != tc.want {
				t.Fatalf("expected %q, got %v", tc.want, got)
			}
		})
	}
}
