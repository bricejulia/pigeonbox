package mail

import (
	"slices"
	"testing"
)

func TestLinks(t *testing.T) {
	tests := []struct {
		name       string
		text, html string
		want       []string
	}{
		{name: "empty"},
		{
			name: "html hrefs then text urls, deduped",
			html: `<p><a href="https://app.test/verify?t=1&amp;u=2">Verify</a>
				<a href="mailto:x@y.test">mail</a><a href="#top">top</a>
				<img src="https://cdn.test/logo.png"><area href="http://map.test/a"/></p>`,
			text: "Verify: https://app.test/verify?t=1&u=2\nOr see https://docs.test/help.",
			want: []string{"https://app.test/verify?t=1&u=2", "http://map.test/a", "https://docs.test/help"},
		},
		{
			name: "text punctuation trimmed",
			text: "Go to (https://a.test/x), then <https://b.test/y>!",
			want: []string{"https://a.test/x", "https://b.test/y"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Links(tt.text, tt.html); !slices.Equal(got, tt.want) {
				t.Fatalf("Links = %q, want %q", got, tt.want)
			}
		})
	}
}
