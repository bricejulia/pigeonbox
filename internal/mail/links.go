package mail

import (
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

// textURL matches http(s) URLs in plain text, up to whitespace or a
// character that usually delimits a URL in prose or markup.
var textURL = regexp.MustCompile(`https?://[^\s<>"'\x60]+`)

// Links returns the http(s) URLs of a message: link targets of the HTML
// body first, then URLs found in the text body. Duplicates are dropped and
// first-seen order kept, so the most prominent link of the HTML comes first.
func Links(text, htmlBody string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(u string) {
		u = strings.TrimSpace(u)
		lower := strings.ToLower(u)
		if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
			return
		}
		if !seen[u] {
			seen[u] = true
			out = append(out, u)
		}
	}
	if htmlBody != "" {
		z := html.NewTokenizer(strings.NewReader(htmlBody))
		for {
			tt := z.Next()
			if tt == html.ErrorToken {
				break
			}
			if tt != html.StartTagToken && tt != html.SelfClosingTagToken {
				continue
			}
			name, hasAttr := z.TagName()
			if !hasAttr || (string(name) != "a" && string(name) != "area") {
				continue
			}
			for {
				k, v, more := z.TagAttr()
				if string(k) == "href" {
					add(string(v))
				}
				if !more {
					break
				}
			}
		}
	}
	for _, u := range textURL.FindAllString(text, -1) {
		// Trailing punctuation usually ends the sentence, not the URL.
		add(strings.TrimRight(u, ".,;:!?)]}>"))
	}
	return out
}
