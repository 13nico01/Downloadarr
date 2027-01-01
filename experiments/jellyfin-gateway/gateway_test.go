package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestDownloadHookAfterUpstreamSuccess(t *testing.T) {
	for _, status := range []int{200, 206, 403, 404} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			called := make(chan Event, 1)
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "synthetic-secret" {
					t.Error("authorization not forwarded")
				}
				w.WriteHeader(status)
				_, _ = io.WriteString(w, "upstream-body")
			}))
			defer upstream.Close()
			u, _ := url.Parse(upstream.URL)
			gw := httptest.NewServer(New(u, func(e Event) { called <- e }))
			defer gw.Close()
			req, _ := http.NewRequest("GET", gw.URL+"/Videos/0123456789abcdef0123456789abcdef/stream?api_key=synthetic-secret", nil)
			req.Header.Set("User-Agent", "Infuse-Download")
			req.Header.Set("Authorization", "synthetic-secret")
			req.Header.Set("Range", "bytes=0-")
			resp, err := gw.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != status {
				t.Fatalf("status=%d", resp.StatusCode)
			}
			if status == 200 || status == 206 {
				if string(body) != "upstream-body" {
					t.Fatal("successful body missing")
				}
				select {
				case e := <-called:
					if e.ItemID != "0123456789abcdef0123456789abcdef" || e.Range != "bytes=0-" {
						t.Fatalf("unexpected event: %#v", e)
					}
				default:
					t.Fatal("missing hook")
				}
			} else {
				if len(body) != 0 {
					t.Fatal("error body exposed")
				}
				select {
				case <-called:
					t.Fatal("hook on rejected request")
				default:
				}
			}
		})
	}
}

func TestPlaybackPassesThrough(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Upstream", "yes")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = io.WriteString(w, "media")
	}))
	defer upstream.Close()
	u, _ := url.Parse(upstream.URL)
	gateway := httptest.NewServer(New(u, nil))
	defer gateway.Close()
	resp, err := gateway.Client().Get(gateway.URL + "/Videos/example/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != 206 || string(body) != "media" || resp.Header.Get("X-Upstream") != "yes" {
		t.Fatalf("unexpected upstream response: status=%d body=%q error=%v", resp.StatusCode, body, err)
	}
}
