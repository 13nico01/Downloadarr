package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type job struct {
	ID     string `json:"id"`
	Input  string `json:"input"`
	Output string `json:"output"`
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}
type service struct {
	host, inputRoot, outputRoot, binary, encoder, decoder string
	mu                                                    sync.Mutex
	jobs                                                  map[string]*job
	outputs                                               map[string]bool
	queue                                                 chan string
	next                                                  int
}

func validPath(root, name string, input bool) (string, error) {
	if name == "" || filepath.IsAbs(name) || filepath.Clean(name) != name || name == "." || strings.HasPrefix(name, ".."+string(filepath.Separator)) || name == ".." {
		return "", errors.New("invalid relative path")
	}
	parts := strings.Split(name, string(filepath.Separator))
	p := root
	for i, part := range parts {
		p = filepath.Join(p, part)
		info, err := os.Lstat(p)
		if err != nil {
			if !input && i == len(parts)-1 && errors.Is(err, os.ErrNotExist) {
				return p, nil
			}
			return "", errors.New("path unavailable")
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("symlinks are not allowed")
		}
		if i < len(parts)-1 && !info.IsDir() {
			return "", errors.New("parent is not a directory")
		}
		if i == len(parts)-1 {
			if !input {
				return "", errors.New("output already exists")
			}
			if !info.Mode().IsRegular() {
				return "", errors.New("input is not a regular file")
			}
		}
	}
	return p, nil
}
func (s *service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; connect-src 'self'; frame-ancestors 'none'")
	if r.Host != s.host {
		http.Error(w, "forbidden host", 403)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		origin, err := url.Parse(r.Header.Get("Origin"))
		if err != nil || origin == nil || origin.Scheme != "http" || origin.Host != s.host || origin.User != nil || origin.Path != "" || origin.RawQuery != "" || origin.Fragment != "" {
			http.Error(w, "forbidden origin", 403)
			return
		}
	}
	switch {
	case r.URL.Path == "/" && r.Method == "GET":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, indexHTML)
	case r.URL.Path == "/app.js" && r.Method == "GET":
		w.Header().Set("Content-Type", "application/javascript")
		io.WriteString(w, appJS)
	case r.URL.Path == "/api/jobs" && r.Method == "GET":
		s.mu.Lock()
		list := make([]job, 0, len(s.jobs))
		for _, j := range s.jobs {
			list = append(list, *j)
		}
		s.mu.Unlock()
		json.NewEncoder(w).Encode(list)
	case r.URL.Path == "/api/jobs" && r.Method == "POST":
		s.submit(w, r)
	case strings.HasPrefix(r.URL.Path, "/api/jobs/") && r.Method == "GET":
		s.mu.Lock()
		j, ok := s.jobs[strings.TrimPrefix(r.URL.Path, "/api/jobs/")]
		var copy job
		if ok {
			copy = *j
		}
		s.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		json.NewEncoder(w).Encode(copy)
	default:
		http.NotFound(w, r)
	}
}
func (s *service) submit(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Content-Type") != "application/json" {
		http.Error(w, "application/json required", 415)
		return
	}
	var req struct {
		Input  string `json:"input"`
		Output string `json:"output"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if d.Decode(&req) != nil || d.Decode(&struct{}{}) != io.EOF {
		http.Error(w, "invalid request", 400)
		return
	}
	if _, err := validPath(s.inputRoot, req.Input, true); err != nil {
		http.Error(w, "invalid input", 400)
		return
	}
	if _, err := validPath(s.outputRoot, req.Output, false); err != nil {
		http.Error(w, "invalid output", 400)
		return
	}
	if !strings.EqualFold(filepath.Ext(req.Output), ".mp4") {
		http.Error(w, "output must end in .mp4", 400)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.outputs[req.Output] {
		http.Error(w, "output already queued", 409)
		return
	}
	if len(s.queue) == cap(s.queue) {
		http.Error(w, "queue full", 503)
		return
	}
	s.next++
	id := fmt.Sprint(s.next)
	j := &job{ID: id, Input: req.Input, Output: req.Output, Status: "queued"}
	s.jobs[id] = j
	s.outputs[req.Output] = true
	s.queue <- id
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(j)
}
func (s *service) run() {
	for id := range s.queue {
		s.mu.Lock()
		j := s.jobs[id]
		j.Status = "running"
		input, output := j.Input, j.Output
		s.mu.Unlock()
		in, e := validPath(s.inputRoot, input, true)
		var out string
		if e == nil {
			out, e = validPath(s.outputRoot, output, false)
		}
		if e == nil {
			cmd := exec.Command(s.binary, "-input", in, "-output", out, "-profile", "mobile", "-encoder", s.encoder, "-decoder", s.decoder)
			e = cmd.Run()
		}
		s.mu.Lock()
		if e != nil {
			j.Status = "failed"
			j.Error = "Pfadprüfung fehlgeschlagen oder Transcoder konnte nicht gestartet werden"
			var exit *exec.ExitError
			if errors.As(e, &exit) {
				j.Error = fmt.Sprintf("Transcoder fehlgeschlagen (Exit-Code %d)", exit.ExitCode())
			}
			delete(s.outputs, output)
		} else {
			j.Status = "completed"
		}
		s.mu.Unlock()
	}
}
func root(path string) (string, error) {
	if path == "" || !filepath.IsAbs(path) {
		return "", errors.New("root must be an absolute path")
	}
	p, e := filepath.EvalSymlinks(path)
	if e != nil {
		return "", e
	}
	st, e := os.Stat(p)
	if e != nil || !st.IsDir() {
		return "", errors.New("root must be a directory")
	}
	return p, nil
}
func main() {
	addr := flag.String("listen", "127.0.0.1:8080", "loopback IP and port")
	in := flag.String("input-root", "", "trusted absolute input directory")
	out := flag.String("output-root", "", "trusted absolute output directory")
	bin := flag.String("transcoder", "", "absolute transcoder executable")
	encoder := flag.String("encoder", "cpu", "cpu or vaapi")
	decoder := flag.String("decoder", "cpu", "cpu or vaapi")
	flag.Parse()
	host, _, err := net.SplitHostPort(*addr)
	ip := net.ParseIP(host)
	if err != nil || ip == nil || !ip.IsLoopback() {
		log.Fatal("listen must use a loopback IP")
	}
	ir, err := root(*in)
	if err != nil {
		log.Fatal("invalid input root")
	}
	or, err := root(*out)
	if err != nil {
		log.Fatal("invalid output root")
	}
	if !filepath.IsAbs(*bin) {
		log.Fatal("transcoder must be an absolute path")
	}
	st, err := os.Stat(*bin)
	if err != nil || !st.Mode().IsRegular() || st.Mode()&0111 == 0 {
		log.Fatal("invalid transcoder executable")
	}
	if (*encoder != "cpu" && *encoder != "vaapi") || (*decoder != "cpu" && *decoder != "vaapi") || (*decoder == "vaapi" && *encoder != "vaapi") {
		log.Fatal("invalid encoder/decoder")
	}
	l, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal("cannot listen")
	}
	s := &service{host: l.Addr().String(), inputRoot: ir, outputRoot: or, binary: *bin, encoder: *encoder, decoder: *decoder, jobs: map[string]*job{}, outputs: map[string]bool{}, queue: make(chan string, 32)}
	go s.run()
	log.Printf("listening on http://%s (volatile jobs)", s.host)
	server := &http.Server{Handler: s, ReadHeaderTimeout: 5 * time.Second, MaxHeaderBytes: 8192}
	if err = server.Serve(l); err != nil {
		log.Fatal("HTTP server stopped")
	}
}

const indexHTML = `<!doctype html><html lang="de"><meta charset="utf-8"><title>Downloadarr Worker</title><h1>Aufträge</h1><p>Lokaler Prototyp – Aufträge sind flüchtig.</p><form id="job"><label>Input (relativ) <input name="input" required></label><label>Output (relativ, .mp4) <input name="output" required></label><button>Einreihen</button></form><p id="message"></p><pre id="jobs"></pre><script src="/app.js"></script></html>`
const appJS = `const form=document.querySelector('#job'), message=document.querySelector('#message'), jobs=document.querySelector('#jobs'); async function refresh(){let r=await fetch('/api/jobs');jobs.textContent=JSON.stringify(await r.json(),null,2)} form.onsubmit=async e=>{e.preventDefault();let data=Object.fromEntries(new FormData(form));let r=await fetch('/api/jobs',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(data)});message.textContent=r.ok?'Eingereiht':await r.text();refresh()};refresh();setInterval(refresh,2000);`
