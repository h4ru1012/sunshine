package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeSys struct {
	mu    sync.Mutex
	calls []string
}

func (f *fakeSys) add(s string) { f.mu.Lock(); f.calls = append(f.calls, s); f.mu.Unlock() }
func (f *fakeSys) Shutdown(d time.Duration, restart bool) error {
	if restart {
		f.add("restart " + d.String())
	} else {
		f.add("shutdown " + d.String())
	}
	return nil
}
func (f *fakeSys) Abort() error          { f.add("abort"); return nil }
func (f *fakeSys) Sleep() error          { f.add("sleep"); return nil }
func (f *fakeSys) Uptime() time.Duration { return time.Hour }

const tok = "0123456789abcdef0123456789abcdef"

func setup() (*agent, *fakeSys, http.Handler) {
	fs := &fakeSys{}
	a := newAgent(config{Token: tok, Allow: []string{"192.0.2.1"}}, fs)
	return a, fs, a.handler()
}

func do(h http.Handler, method, path, body, from, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = from + ":5000"
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestGuard(t *testing.T) {
	_, _, h := setup()
	if w := do(h, "GET", "/status", "", "192.0.2.9", tok); w.Code != 403 {
		t.Fatalf("other IP: %d", w.Code)
	}
	if w := do(h, "GET", "/status", "", "192.0.2.1", "wrong"); w.Code != 401 {
		t.Fatalf("bad token: %d", w.Code)
	}
	if w := do(h, "GET", "/status", "", "192.0.2.1", tok); w.Code != 200 {
		t.Fatalf("ok: %d", w.Code)
	}
}

func TestScheduleFlow(t *testing.T) {
	_, fs, h := setup()
	if w := do(h, "POST", "/schedule", `{"minutes":0}`, "192.0.2.1", tok); w.Code != 400 {
		t.Fatalf("0 min: %d", w.Code)
	}
	if w := do(h, "POST", "/schedule", `{"minutes":30}`, "192.0.2.1", tok); w.Code != 200 {
		t.Fatalf("schedule: %d %s", w.Code, w.Body)
	}
	w := do(h, "GET", "/status", "", "192.0.2.1", tok)
	var st map[string]any
	json.Unmarshal(w.Body.Bytes(), &st)
	s, ok := st["schedule"].(map[string]any)
	if !ok || s["action"] != "shutdown" {
		t.Fatalf("status schedule: %v", st)
	}
	if rem := s["remaining_seconds"].(float64); rem < 1790 || rem > 1800 {
		t.Fatalf("remaining %v", rem)
	}
	// Re-scheduling aborts the old one first.
	do(h, "POST", "/schedule", `{"minutes":10,"action":"restart"}`, "192.0.2.1", tok)
	w = do(h, "DELETE", "/schedule", "", "192.0.2.1", tok)
	if !strings.Contains(w.Body.String(), `"cancelled":true`) {
		t.Fatalf("cancel: %s", w.Body)
	}
	want := []string{"shutdown 30m0s", "abort", "restart 10m0s", "abort"}
	if strings.Join(fs.calls, "|") != strings.Join(want, "|") {
		t.Fatalf("calls %v want %v", fs.calls, want)
	}
}

func TestPowerClearsSchedule(t *testing.T) {
	a, fs, h := setup()
	do(h, "POST", "/schedule", `{"minutes":30}`, "192.0.2.1", tok)
	if w := do(h, "POST", "/power", `{"action":"shutdown"}`, "192.0.2.1", tok); w.Code != 200 {
		t.Fatalf("power: %d", w.Code)
	}
	if a.currentSchedule() != nil {
		t.Fatal("schedule should be cleared")
	}
	want := "shutdown 30m0s|abort|shutdown 5s"
	if got := strings.Join(fs.calls, "|"); got != want {
		t.Fatalf("calls %s want %s", got, want)
	}
	if w := do(h, "POST", "/power", `{"action":"format c:"}`, "192.0.2.1", tok); w.Code != 400 {
		t.Fatalf("bad action: %d", w.Code)
	}
}
