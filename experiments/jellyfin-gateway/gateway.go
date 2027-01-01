// Package gateway provides a narrow Jellyfin reverse-proxy component.
package gateway

import (
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"strings"
)

// Hook observes a candidate after Jellyfin returned 200/206; it is not an authorization decision.
// It must be concurrency-safe, quick, nonblocking and must not log its argument.
type Hook func(Event)

// Event contains a syntactically validated item identifier and byte range, never credentials.
type Event struct {
	ItemID string
	Range  string
}
type eventKey struct{}

var itemPattern = regexp.MustCompile(`^(?:[A-Fa-f0-9]{32}|[A-Fa-f0-9]{8}-[A-Fa-f0-9]{4}-[A-Fa-f0-9]{4}-[A-Fa-f0-9]{4}-[A-Fa-f0-9]{12})$`)
var agentPattern = regexp.MustCompile(`^Infuse-Download(?:/[0-9]+(?:\.[0-9]+)*)?$`)
var rangePattern = regexp.MustCompile(`^bytes=[0-9]{0,20}-[0-9]{0,20}(,[0-9]{0,20}-[0-9]{0,20}){0,15}$`)

// New constructs a gateway for a trusted, fixed Jellyfin upstream.
func New(upstream *url.URL, hook Hook) http.Handler {
	proxy := httputil.NewSingleHostReverseProxy(upstream)
	// The standard logger can include URL paths, query strings and transport errors.
	proxy.ErrorLog = log.New(io.Discard, "", 0)
	proxy.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, _ error) { w.WriteHeader(http.StatusBadGateway) }
	proxy.ModifyResponse = func(resp *http.Response) error {
		e, candidate := resp.Request.Context().Value(eventKey{}).(Event)
		if !candidate {
			return nil
		}
		if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
			_ = resp.Body.Close()
			resp.Body = http.NoBody
			resp.ContentLength = 0
			resp.Header.Del("Content-Length")
			resp.Header.Del("Content-Range")
			resp.Header.Del("Transfer-Encoding")
			return nil
		}
		if hook != nil {
			hook(e)
		}
		return nil
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if e, ok := candidate(r); ok {
			r = r.WithContext(context.WithValue(r.Context(), eventKey{}, e))
		}
		proxy.ServeHTTP(w, r)
	})
}

func candidate(r *http.Request) (Event, bool) {
	if r.Method != http.MethodGet || len(r.Header.Values("User-Agent")) != 1 || !agentPattern.MatchString(r.Header.Get("User-Agent")) {
		return Event{}, false
	}
	parts := strings.Split(r.URL.Path, "/")
	if len(parts) != 4 || parts[1] != "Videos" || parts[3] != "stream" || !itemPattern.MatchString(parts[2]) {
		return Event{}, false
	}
	ranges := r.Header.Values("Range")
	if len(ranges) > 1 {
		return Event{}, false
	}
	var br string
	if len(ranges) == 1 {
		br = ranges[0]
		if len(br) > 700 || !rangePattern.MatchString(br) {
			return Event{}, false
		}
	}
	return Event{ItemID: parts[2], Range: br}, true
}
