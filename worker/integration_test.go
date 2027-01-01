package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func command(t *testing.T, name string, args ...string) {
	t.Helper()
	c := exec.Command(name, args...)
	if b, e := c.CombinedOutput(); e != nil {
		t.Fatalf("%s: %v: %s", name, e, b)
	}
}
func TestRealHTTPWorkflowAndSecurity(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in")
	out := filepath.Join(dir, "out")
	os.Mkdir(in, 0700)
	os.Mkdir(out, 0700)
	bin := filepath.Join(dir, "transcoder")
	c := exec.Command("go", "build", "-o", bin, ".")
	c.Dir = "../transcoder"
	if b, e := c.CombinedOutput(); e != nil {
		t.Fatalf("build: %v: %s", e, b)
	}
	command(t, "ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=128x72:rate=10", "-t", "1", "-c:v", "libx264", "-threads", "1", filepath.Join(in, "sample.mp4"))
	if e := os.Symlink(filepath.Join(in, "sample.mp4"), filepath.Join(in, "link.mp4")); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(dir, filepath.Join(out, "link")); e != nil {
		t.Fatal(e)
	}
	s := &service{inputRoot: in, outputRoot: out, binary: bin, encoder: "cpu", decoder: "cpu", jobs: map[string]*job{}, outputs: map[string]bool{}, queue: make(chan string, 32)}
	server := httptest.NewUnstartedServer(s)
	s.host = server.Listener.Addr().String()
	server.Start()
	defer server.Close()
	post := func(body, origin string) *http.Response {
		t.Helper()
		req, _ := http.NewRequest("POST", server.URL+"/api/jobs", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		r, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	for _, tc := range []struct {
		body, origin string
		status       int
	}{
		{`{"input":"sample.mp4","output":"a.mp4"}`, "http://evil.example", 403},
		{`{"input":"sample.mp4","output":"a.mp4"}`, "", 403},
		{`{"input":"../sample.mp4","output":"a.mp4"}`, server.URL, 400},
		{`{"input":"link.mp4","output":"a.mp4"}`, server.URL, 400},
		{`{"input":"sample.mp4","output":"link/a.mp4"}`, server.URL, 400},
	} {
		r := post(tc.body, tc.origin)
		io.Copy(io.Discard, r.Body)
		r.Body.Close()
		if r.StatusCode != tc.status {
			t.Fatalf("%s: got %d want %d", tc.body, r.StatusCode, tc.status)
		}
	}
	body := `{"input":"sample.mp4","output":"result.mp4"}`
	r := post(body, server.URL)
	if r.StatusCode != 202 {
		t.Fatal(r.Status)
	}
	var j job
	json.NewDecoder(r.Body).Decode(&j)
	r.Body.Close()
	r = post(body, server.URL)
	r.Body.Close()
	if r.StatusCode != 409 {
		t.Fatalf("duplicate: %s", r.Status)
	}
	go s.run()
	defer close(s.queue)
	deadline := time.Now().Add(60 * time.Second)
	for {
		r, e := http.Get(server.URL + "/api/jobs/" + j.ID)
		if e != nil {
			t.Fatal(e)
		}
		json.NewDecoder(r.Body).Decode(&j)
		r.Body.Close()
		if j.Status == "completed" || j.Status == "failed" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timeout")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if j.Status != "completed" {
		t.Fatalf("job: %+v", j)
	}
	command(t, "ffmpeg", "-v", "error", "-i", filepath.Join(out, "result.mp4"), "-f", "null", "-")
	r = post(body, server.URL)
	r.Body.Close()
	if r.StatusCode != 400 {
		t.Fatalf("overwrite: %s", r.Status)
	}
	os.WriteFile(filepath.Join(in, "broken.mp4"), []byte("not a video"), 0600)
	r = post(`{"input":"broken.mp4","output":"failure.mp4"}`, server.URL)
	var failed job
	json.NewDecoder(r.Body).Decode(&failed)
	r.Body.Close()
	deadline = time.Now().Add(10 * time.Second)
	for {
		r, _ = http.Get(server.URL + "/api/jobs/" + failed.ID)
		json.NewDecoder(r.Body).Decode(&failed)
		r.Body.Close()
		if failed.Status == "failed" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("failure not reported: %+v", failed)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if failed.Error == "" {
		t.Fatal("missing error")
	}
	req, _ := http.NewRequest("GET", server.URL+"/", nil)
	req.Host = "attacker.example"
	r, e := http.DefaultClient.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	r.Body.Close()
	if r.StatusCode != 403 {
		t.Fatal(fmt.Sprint("host: ", r.Status))
	}
	r, e = http.Get(server.URL + "/")
	if e != nil {
		t.Fatal(e)
	}
	data, _ := io.ReadAll(r.Body)
	r.Body.Close()
	if !bytes.Contains(data, []byte("Aufträge")) {
		t.Fatal("missing UI")
	}
}
