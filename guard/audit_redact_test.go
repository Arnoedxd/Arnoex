package guard

import (
	"strings"
	"testing"
)

func TestRedactAuditCommand(t *testing.T) {
	cases := []struct {
		in, secret string
	}{
		{`curl --token abc123secret http://target/`, "abc123secret"},
		{`curl -H "Authorization: Bearer eyJhbGciOi.secret.sig" http://target/`, "eyJhbGciOi.secret.sig"},
		{`curl --api-key=sk-live-123456 http://target/`, "sk-live-123456"},
		{`curl https://alice:s3cr3t@example.com/path`, "s3cr3t"},
		{`tool --password "hunter2"`, "hunter2"},
		{`curl -H "Cookie: session=abc123; theme=dark" http://target/`, "abc123"},
		{`curl -H "X-Api-Key: secret-header-value" http://target/`, "secret-header-value"},
	}
	for _, tc := range cases {
		out := redactAuditCommand(tc.in)
		if strings.Contains(out, tc.secret) {
			t.Fatalf("secret %q leaked in %q", tc.secret, out)
		}
		if !strings.Contains(out, "***") {
			t.Fatalf("no redaction marker in %q", out)
		}
	}
	safe := "nmap -sV 127.0.0.1"
	if got := redactAuditCommand(safe); got != safe {
		t.Fatalf("safe command changed: %q", got)
	}
}
