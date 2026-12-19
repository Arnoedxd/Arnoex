package notify

import (
	"errors"
	"net/url"
	"strings"
	"testing"
)

func TestRedactNestedLogURL(t *testing.T) {
	for _, scheme := range []string{"https", "HtTpS", "HTTP"} {
		inner := errors.New("failed " + scheme + "://example.invalid/private-key?q=private-key retry")
		for _, err := range []error{inner, &url.Error{Op: "Post", URL: "https://example.invalid", Err: inner}} {
			got := redactTransportError(err)
			if strings.Contains(got, "private-key") || !strings.HasSuffix(got, " retry") {
				t.Errorf("unexpected log: %s", got)
			}
		}
	}
}

func BenchmarkLogRedaction(b *testing.B) {
	for _, s := range []string{"notification channel unavailable: connection timed out", "failed https://example.invalid/private?q=value retry"} {
		b.Run(strings.Fields(s)[0], func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_ = redactURLsInText(s)
			}
		})
	}
}
