package publicapi

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestDiscoveryXMLConditionalRequestsAndHEAD(t *testing.T) {
	body := []byte("<?xml version=\"1.0\"?><rss></rss>")
	first := httptest.NewRecorder()
	writeDiscoveryXML(first, httptest.NewRequest(http.MethodGet, "/api/v1/feed.xml", nil), "application/rss+xml; charset=utf-8", body)
	etag := first.Header().Get("ETag")
	if first.Code != http.StatusOK || first.Body.String() != string(body) || etag == "" || first.Header().Get("Cache-Control") != "public, max-age=60" {
		t.Fatalf("first response: %+v body=%q", first.Result(), first.Body.String())
	}
	for _, match := range []string{etag, "W/" + etag, `"old", W/` + etag, "*"} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/feed.xml", nil)
		req.Header.Set("If-None-Match", match)
		rec := httptest.NewRecorder()
		writeDiscoveryXML(rec, req, "application/rss+xml; charset=utf-8", body)
		if rec.Code != http.StatusNotModified || rec.Body.Len() != 0 || rec.Header().Get("ETag") != etag {
			t.Fatalf("If-None-Match %q: status=%d body=%q", match, rec.Code, rec.Body.String())
		}
	}
	head := httptest.NewRecorder()
	writeDiscoveryXML(head, httptest.NewRequest(http.MethodHead, "/api/v1/feed.xml", nil), "application/rss+xml; charset=utf-8", body)
	if head.Code != http.StatusOK || head.Body.Len() != 0 || head.Header().Get("Content-Length") != strconv.Itoa(len(body)) || head.Header().Get("ETag") != etag {
		t.Fatalf("HEAD response=%+v body=%q", head.Result(), head.Body.String())
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/feed.xml", nil)
	req.Header.Set("If-None-Match", etag)
	changed := httptest.NewRecorder()
	writeDiscoveryXML(changed, req, "application/rss+xml; charset=utf-8", []byte("<rss>changed</rss>"))
	if changed.Code != http.StatusOK || changed.Header().Get("ETag") == etag {
		t.Fatal("changed XML incorrectly returned 304")
	}
}
