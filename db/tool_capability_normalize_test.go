package db

import "testing"

func TestNormalizeToolRequiredMode(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"", "any", false},
		{"any", "any", false},
		{"all", "any", false},
		{"pentest", "pentest", false},
		{"standard", "pentest", false},
		{"normal", "pentest", false},
		{"shell", "shell", false},
		{"unrestricted", "shell", false},
		{"lab", "shell", false},
		{"lab_only", "shell", false},
		{"disabled", "disabled", false},
		{"disable", "disabled", false},
		{"off", "disabled", false},
		{"none", "disabled", false},
		{"false", "disabled", false},
		{"  SHELL  ", "shell", false},
		{"invalid-mode", "", true},
	}
	for _, tc := range cases {
		got, err := NormalizeToolRequiredMode(tc.in)
		if (err != nil) != tc.wantErr {
			t.Fatalf("NormalizeToolRequiredMode(%q) err=%v wantErr=%v", tc.in, err, tc.wantErr)
		}
		if got != tc.want {
			t.Fatalf("NormalizeToolRequiredMode(%q)=%q want=%q", tc.in, got, tc.want)
		}
	}
}
