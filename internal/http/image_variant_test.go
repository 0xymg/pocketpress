package http

import (
	"bytes"
	"image"
	"io"
	"net/http"
	"strconv"
	"testing"
)

func TestImageVariantPublicGetHeadAndCache(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	original := pngBytes(t)
	m := env.createMedia(t, "hero.png", original)
	url := env.srv.URL + m["url"].(string)
	variantURL := url + "?width=2&height=2&format=webp"
	client := &http.Client{}
	request := func(method, url, etag string) (*http.Response, []byte) {
		t.Helper()
		req, err := http.NewRequest(method, url, nil)
		if err != nil {
			t.Fatal(err)
		}
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp, body
	}
	resp, data := request(http.MethodGet, variantURL, "")
	etag := resp.Header.Get("ETag")
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/webp" ||
		resp.Header.Get("Cache-Control") != "public, max-age=86400" || etag == "" ||
		resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("GET variant status = %d, headers = %v", resp.StatusCode, resp.Header)
	}
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil || format != "webp" || img.Bounds().Size() != image.Pt(2, 2) {
		t.Fatalf("unexpected variant image %v, format %q, error %v", img, format, err)
	}
	resp, body := request(http.MethodHead, variantURL, "")
	if resp.StatusCode != http.StatusOK || len(body) != 0 || resp.Header.Get("ETag") != etag ||
		resp.Header.Get("Content-Length") != strconv.Itoa(len(data)) {
		t.Fatalf("HEAD variant status = %d, headers = %v, body length = %d", resp.StatusCode, resp.Header, len(body))
	}
	resp, body = request(http.MethodGet, variantURL, "W/"+etag)
	if resp.StatusCode != http.StatusNotModified || len(body) != 0 {
		t.Fatalf("conditional GET status = %d, body length = %d", resp.StatusCode, len(body))
	}
	resp, _ = request(http.MethodGet, url+"?width=1&format=webp", etag)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("ETag") == etag {
		t.Fatalf("different variant status = %d, etag = %q", resp.StatusCode, resp.Header.Get("ETag"))
	}
	resp, body = request(http.MethodGet, url+"?revision=1", "")
	if resp.StatusCode != http.StatusOK || !bytes.Equal(body, original) || resp.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("original image status = %d, headers = %v", resp.StatusCode, resp.Header)
	}
	deleted := env.do(t, http.MethodDelete, "/api/admin/v1/media/"+m["id"].(string), nil)
	defer deleted.Body.Close()
	if deleted.StatusCode != http.StatusNoContent {
		t.Fatalf("delete status = %d", deleted.StatusCode)
	}
	resp, _ = request(http.MethodGet, variantURL, etag)
	if resp.StatusCode != http.StatusNotFound || resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("deleted variant status = %d, headers = %v", resp.StatusCode, resp.Header)
	}
}

func TestImageVariantErrors(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	pngURL := env.createMedia(t, "hero.png", pngBytes(t))["url"].(string)
	gifURL := env.createMedia(t, "icon.gif", gifBytes(t))["url"].(string)
	for _, tc := range []struct {
		path   string
		status int
		code   string
	}{
		{pngURL + "?width=2049", http.StatusBadRequest, "validation_failed"},
		{pngURL + "?height=0", http.StatusBadRequest, "validation_failed"},
		{pngURL + "?width=%ZZ", http.StatusBadRequest, "validation_failed"},
		{pngURL + "?width=1&width=2", http.StatusBadRequest, "validation_failed"},
		{pngURL + "?format=svg", http.StatusBadRequest, "validation_failed"},
		{gifURL + "?format=png", http.StatusUnsupportedMediaType, "unsupported_image"},
		{"/api/files/unknown/hero.png?width=1", http.StatusNotFound, "not_found"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			resp := env.doWith(t, &http.Client{}, http.MethodGet, tc.path, nil)
			_, payload := readJSON(t, resp)
			if resp.StatusCode != tc.status || resp.Header.Get("Cache-Control") != "no-store" || errorCode(t, payload) != tc.code {
				t.Fatalf("status = %d, headers = %v, response = %v", resp.StatusCode, resp.Header, payload)
			}
		})
	}
}
