package escape

import (
	"strings"
	"testing"
)

func TestParseAndBuildQuery(t *testing.T) {
	base, pairs := ParseQueryParams("https://example.com/search?q=tol+toolbox&lang=zh&tags[0]=go#top")
	if base != "https://example.com/search#top" {
		t.Fatalf("base=%q", base)
	}
	if len(pairs) != 3 || pairs[0].Key != "q" || pairs[0].Value != "tol toolbox" || pairs[2].Value != "go" {
		t.Fatalf("pairs=%v", pairs)
	}
	pairs[0].Value = "new value"
	url := BuildQuery(base, pairs)
	if url != "https://example.com/search?q=new+value&lang=zh&tags[0]=go#top" {
		t.Fatalf("built=%q", url)
	}
	// 纯 query 字符串：无 base
	base, pairs = ParseQueryParams("a=1&b=2")
	if base != "" || len(pairs) != 2 {
		t.Fatalf("plain: base=%q pairs=%v", base, pairs)
	}
	if got := BuildQuery(base, pairs); got != "a=1&b=2" {
		t.Fatalf("plain build=%q", got)
	}
	if got := BuildQuery("https://x/y", nil); got != "https://x/y" {
		t.Fatalf("empty pairs=%q", got)
	}
}

func TestImageDataURI(t *testing.T) {
	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	uri := ImageDataURI("a.png", png)
	if !strings.HasPrefix(uri, "data:image/png;base64,") {
		t.Fatalf("uri=%q", uri)
	}
	uri = ImageDataURI("photo.jpg", []byte{0xff, 0xd8, 0xff})
	if !strings.HasPrefix(uri, "data:image/jpeg;base64,") {
		t.Fatalf("jpg uri=%q", uri)
	}
	uri = ImageDataURI("logo.svg", []byte("<svg/>"))
	if !strings.HasPrefix(uri, "data:image/svg+xml;base64,") {
		t.Fatalf("svg uri=%q", uri)
	}
}
