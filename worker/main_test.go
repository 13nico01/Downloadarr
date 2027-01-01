package main

import (
	"net/http/httptest"
	"testing"
)

func TestRejectsForeignHost(t *testing.T) {
	s := &service{host: "127.0.0.1:8080"}
	r := httptest.NewRequest("GET", "http://attacker.example/", nil)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("got %d, want 403", w.Code)
	}
}
