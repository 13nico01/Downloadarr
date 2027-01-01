package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestObservedInfuseDownloadVersionIsDetected(t *testing.T) {
	r := httptest.NewRequest("GET", "http://example.test/Videos/0123456789abcdef0123456789abcdef/stream", nil)
	r.Header.Set("User-Agent", "Infuse-Download/8.5.13")
	r.Header.Set("Range", "bytes=0-")
	if _, ok := candidate(r); !ok {
		t.Fatal("observed Infuse download version was not detected")
	}
}

func TestUntrustedHintsAndHeadArePassthrough(t *testing.T) {
	var hooks atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(403); _, _ = io.WriteString(w, "denied") }))
	defer up.Close()
	u, _ := url.Parse(up.URL)
	gw := httptest.NewServer(New(u, func(Event) { hooks.Add(1) }))
	defer gw.Close()
	for _, tc := range []struct{ method, path, agent, br string }{
		{"GET", "/Videos/0123456789abcdef0123456789abcdef/stream", "Infuse-Download-fake", ""},
		{"GET", "/Videos/0123456789abcdef0123456789abcdef/stream", "Other Infuse-Download", ""},
		{"GET", "/Videos/a/stream", "Infuse-Download", ""},
		{"GET", "/Videos/0123456789abcdef0123456789abcdef/stream", "Infuse-Direct", ""},
		{"GET", "/Videos/a/other", "Infuse-Download", ""},
		{"GET", "/Videos/0123456789abcdef0123456789abcdef/stream", "Infuse-Download", "bytes=secret"},
		{"HEAD", "/Videos/0123456789abcdef0123456789abcdef/stream", "Infuse-Download", ""},
	} {
		req, _ := http.NewRequest(tc.method, gw.URL+tc.path, nil)
		req.Header.Set("User-Agent", tc.agent)
		if tc.br != "" {
			req.Header.Set("Range", tc.br)
		}
		resp, err := gw.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != 403 || (tc.method != "HEAD" && string(body) != "denied") {
			t.Fatalf("passthrough failed: status %d", resp.StatusCode)
		}
	}
	if hooks.Load() != 0 {
		t.Fatal("unexpected hook")
	}
}

func TestBrokenUpstreamIsBadGatewayWithoutHook(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	u, _ := url.Parse(up.URL)
	up.Close()
	var n atomic.Int32
	gw := httptest.NewServer(New(u, func(Event) { n.Add(1) }))
	defer gw.Close()
	req, _ := http.NewRequest("GET", gw.URL+"/Videos/0123456789abcdef0123456789abcdef/stream?api_key=synthetic-secret", nil)
	req.Header.Set("User-Agent", "Infuse-Download")
	resp, err := gw.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 502 || len(body) != 0 || n.Load() != 0 {
		t.Fatal("unexpected broken upstream result")
	}
}

func TestHookWaitsForUpstreamHeaders(t *testing.T) {
	arrived := make(chan struct{})
	release := make(chan struct{})
	events := make(chan Event, 1)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { close(arrived); <-release; w.WriteHeader(200) }))
	defer up.Close()
	u, _ := url.Parse(up.URL)
	gw := httptest.NewServer(New(u, func(e Event) { events <- e }))
	defer gw.Close()
	done := make(chan error, 1)
	go func() {
		req, _ := http.NewRequest("GET", gw.URL+"/Videos/0123456789abcdef0123456789abcdef/stream", nil)
		req.Header.Set("User-Agent", "Infuse-Download")
		resp, err := gw.Client().Do(req)
		if err == nil {
			resp.Body.Close()
		}
		done <- err
	}()
	<-arrived
	select {
	case <-events:
		t.Error("hook before response")
	default:
	}
	close(release)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timeout")
	}
	select {
	case <-events:
	default:
		t.Fatal("hook missing")
	}
}

func TestConcurrentDownloads(t *testing.T) {
	const count = 30
	var n atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(206); _, _ = io.WriteString(w, "ok") }))
	defer up.Close()
	u, _ := url.Parse(up.URL)
	gw := httptest.NewServer(New(u, func(Event) { n.Add(1) }))
	defer gw.Close()
	var wg sync.WaitGroup
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req, _ := http.NewRequest("GET", gw.URL+"/Videos/0123456789abcdef0123456789abcdef/stream", nil)
			req.Header.Set("User-Agent", "Infuse-Download")
			resp, err := gw.Client().Do(req)
			if err != nil {
				t.Error(err)
				return
			}
			defer resp.Body.Close()
			_, err = io.Copy(io.Discard, resp.Body)
			if err != nil || resp.StatusCode != 206 {
				t.Error("unexpected response")
			}
		}()
	}
	wg.Wait()
	if n.Load() != count {
		t.Fatalf("hooks=%d", n.Load())
	}
}
