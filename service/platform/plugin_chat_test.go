package platform

import (
	"strings"
	"testing"
)

func TestAiChatWikiDownloadURLs(t *testing.T) {
	urls := aiChatWikiDownloadURLs("https://ghfast.top/")
	if len(urls) < 2 {
		t.Fatalf("expected fallback URLs, got %v", urls)
	}
	if urls[0] != "https://ghfast.top/"+aiChatWikiURL {
		t.Fatalf("expected proxy first, got %s", urls[0])
	}
	if urls[1] != aiChatWikiURL {
		t.Fatalf("expected direct GitHub fallback second, got %s", urls[1])
	}
	joined := strings.Join(urls, ",")
	if !strings.Contains(joined, "https://gh-proxy.com/"+aiChatWikiURL) {
		t.Fatalf("expected gh-proxy mirror, got %v", urls)
	}
	if len(aiChatWikiDownloadURLs("")) != 1+len(aiChatWikiMirrorPrefixes) {
		t.Fatalf("unexpected direct/mirror URLs: %v", aiChatWikiDownloadURLs(""))
	}
	// proxy 与备用镜像重复时应去重
	duplicate := aiChatWikiDownloadURLs("https://gh-proxy.com/")
	seen := make(map[string]bool)
	for _, u := range duplicate {
		if seen[u] {
			t.Fatalf("duplicate URL: %s", u)
		}
		seen[u] = true
	}
}
