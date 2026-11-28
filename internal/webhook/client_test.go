package webhook

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type deliveryRoundTripFunc func(*http.Request) (*http.Response, error)

func (f deliveryRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestDeliveryClientDoesNotFollowRedirects(t *testing.T) {
	for _, status := range []int{301, 302, 303, 307, 308} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			calls := 0
			client := NewDeliveryClient(true)
			client.Transport = deliveryRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				calls++
				if calls > 1 {
					t.Fatal("redirect forwarded a signed request to another endpoint")
				}
				body, err := io.ReadAll(req.Body)
				if err != nil || string(body) != `{"event":"post.published"}` {
					t.Fatalf("request body=%q err=%v", body, err)
				}
				return &http.Response{
					StatusCode: status,
					Header:     http.Header{"Location": {"https://other.example.com/collect"}},
					Body:       io.NopCloser(strings.NewReader("endpoint moved")),
					Request:    req,
				}, nil
			})
			req, err := http.NewRequest(http.MethodPost, "https://receiver.example.com/hook",
				strings.NewReader(`{"event":"post.published"}`))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("X-PocketPress-Signature", "sha256=test")
			resp, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != status || calls != 1 {
				t.Fatalf("status=%d calls=%d, want %d / 1", resp.StatusCode, calls, status)
			}
			body, err := io.ReadAll(resp.Body)
			if err != nil || string(body) != "endpoint moved" {
				t.Fatalf("response body=%q err=%v, want readable redirect response", body, err)
			}
		})
	}
}

func TestDeliveryTransportValidatesBeforeSending(t *testing.T) {
	for _, tc := range []struct {
		name       string
		url        string
		production bool
		allowed    bool
	}{
		{"production HTTPS", "https://receiver.example.com/hook", true, true},
		{"development HTTP", "http://localhost:3000/hook", false, true},
		{"production HTTP from development database", "http://receiver.example.com/hook", true, false},
		{"production private target", "https://127.0.0.1/hook", true, false},
		{"production internal target", "https://service.internal/hook", true, false},
		{"production credentials", "https://user:password@example.com/hook", true, false},
		{"development credentials", "https://user:password@example.com/hook", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			client := NewDeliveryClient(tc.production)
			transport := client.Transport.(*deliveryTransport)
			transport.base = deliveryRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				called = true
				return &http.Response{
					StatusCode: http.StatusNoContent,
					Header:     make(http.Header),
					Body:       http.NoBody,
					Request:    req,
				}, nil
			})
			req, err := http.NewRequest(http.MethodPost, tc.url, nil)
			if err != nil {
				t.Fatal(err)
			}
			resp, err := client.Do(req)
			if resp != nil {
				resp.Body.Close()
			}
			if called != tc.allowed || (err == nil) != tc.allowed {
				t.Fatalf("transport called=%v error=%v, allowed=%v", called, err, tc.allowed)
			}
			if client.Timeout != deliveryTimeout {
				t.Fatalf("timeout=%v, want %v", client.Timeout, deliveryTimeout)
			}
		})
	}
}
