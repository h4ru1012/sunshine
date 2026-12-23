package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	apiTok   = "api-0123456789abcdef0123456789abcdef"
	agentTok = "agent-0123456789abcdef0123456789abcd"
)

func newTestRelay(agentURL string) *relay {
	return &relay{
		cfg: config{APIToken: apiTok, AgentURL: agentURL, AgentToken: agentTok,
			PCMAC: "02-00-5E-10-00-01", Broadcasts: []string{"127.0.0.1:9"}},
		client: &http.Client{Timeout: time.Second},
		fails:  map[string][]time.Time{},

		wakeEvery: 20 * time.Millisecond,
	}
}

func call(h http.HandlerFunc, method, body, token, ip string) *httptest.ResponseRecorder {
	time.Sleep(2 * time.Millisecond) // the Windows clock is coarse; keep the steps apart
	req := httptest.NewRequest(method, "/x", strings.NewReader(body))
	req.Header.Set("X-Real-IP", ip)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h(w, req)
	return w
}

func state(t *testing.T, w *httptest.ResponseRecorder) string {
	var m map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	s, _ := m["state"].(string)
	return s
}

func TestStatusAndWake(t *testing.T) {
	up := true
	agent := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+agentTok {
			w.WriteHeader(401)
			return
		}
		if !up {
			w.WriteHeader(503)
			return
		}
		w.Write([]byte(`{"ok":true,"hostname":"pc","uptime_seconds":3600}`))
	}))
	defer agent.Close()
	r := newTestRelay(agent.URL)

	if s := state(t, call(r.auth(r.status), "GET", "", apiTok, "a")); s != "on" {
		t.Fatalf("want on, got %s", s)
	}
	up = false
	if s := state(t, call(r.auth(r.status), "GET", "", apiTok, "a")); s != "off" {
		t.Fatalf("want off, got %s", s)
	}
	if w := call(r.auth(r.wake), "POST", "", apiTok, "a"); w.Code != 200 {
		t.Fatalf("wake: %d %s", w.Code, w.Body)
	}
	if s := state(t, call(r.auth(r.status), "GET", "", apiTok, "a")); s != "waking" {
		t.Fatalf("want waking, got %s", s)
	}
	up = true
	if w := call(r.auth(r.power), "POST", `{"action":"shutdown"}`, apiTok, "a"); w.Code != 200 {
		t.Fatalf("power: %d", w.Code)
	}
	if s := state(t, call(r.auth(r.status), "GET", "", apiTok, "a")); s != "stopping" {
		t.Fatalf("want stopping, got %s", s)
	}
	if w := call(r.auth(r.power), "POST", `{"action":"rm -rf"}`, apiTok, "a"); w.Code != 400 {
		t.Fatalf("bad action: %d", w.Code)
	}
	// Agent gone right after shutdown: Windows is still going down.
	up = false
	if s := state(t, call(r.auth(r.status), "GET", "", apiTok, "a")); s != "stopping" {
		t.Fatalf("want stopping after shutdown, got %s", s)
	}
	r.mu.Lock()
	r.lastPower, r.lastWake = time.Now().Add(-2*stopGrace), time.Time{}
	r.mu.Unlock()
	if s := state(t, call(r.auth(r.status), "GET", "", apiTok, "a")); s != "off" {
		t.Fatalf("want off later, got %s", s)
	}
	// Restart: agent down -> waking.
	r.mu.Lock()
	r.lastPower, r.lastPowerAction = time.Now(), "restart"
	r.mu.Unlock()
	if s := state(t, call(r.auth(r.status), "GET", "", apiTok, "a")); s != "waking" {
		t.Fatalf("want waking during restart, got %s", s)
	}
}

func TestAuthLockout(t *testing.T) {
	r := newTestRelay("http://127.0.0.1:1")
	ok := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }
	for i := 0; i < failLimit; i++ {
		if w := call(r.auth(ok), "GET", "", "nope", "1.2.3.4"); w.Code != 401 {
			t.Fatalf("try %d: %d", i, w.Code)
		}
	}
	if w := call(r.auth(ok), "GET", "", apiTok, "1.2.3.4"); w.Code != 429 {
		t.Fatalf("want 429 after %d fails, got %d", failLimit, w.Code)
	}
	if w := call(r.auth(ok), "GET", "", apiTok, "5.6.7.8"); w.Code != 204 {
		t.Fatalf("other ip should pass: %d", w.Code)
	}
}

// fakePC answers /status with the given code and uptime; code 0 means "not answering".
type fakePC struct{ code, uptime atomic.Int64 }

func (f *fakePC) server(t *testing.T) string {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		c := int(f.code.Load())
		if c == 0 {
			c = 503
		}
		w.WriteHeader(c)
		fmt.Fprintf(w, `{"ok":true,"uptime_seconds":%d}`, f.uptime.Load())
	}))
	t.Cleanup(s.Close)
	return s.URL
}

func (r *relay) looping() bool { r.mu.Lock(); defer r.mu.Unlock(); return r.wakeLoop }

func TestWakeWhileStillShuttingDown(t *testing.T) {
	pc := &fakePC{}
	pc.code.Store(200)
	pc.uptime.Store(3600)
	r := newTestRelay(pc.server(t))
	call(r.power, "POST", `{"action":"shutdown"}`, "", "a")
	call(r.wake, "POST", "", "", "a")
	if s := state(t, call(r.status, "GET", "", "", "a")); s != "waking" {
		t.Fatalf("want waking, got %s", s)
	}
	time.Sleep(100 * time.Millisecond)
	if !r.looping() {
		t.Fatal("stopped waking because the PC on its way down still answered")
	}
	pc.code.Store(0)
	time.Sleep(100 * time.Millisecond)
	pc.uptime.Store(1)
	pc.code.Store(200)
	time.Sleep(150 * time.Millisecond)
	if r.looping() {
		t.Fatal("should stop once the PC is back")
	}
	if s := state(t, call(r.status, "GET", "", "", "a")); s != "on" {
		t.Fatalf("want on, got %s", s)
	}
}

func TestResumeFromSleepIsOn(t *testing.T) {
	pc := &fakePC{}
	pc.code.Store(200)
	pc.uptime.Store(3600) // sleep does not reset uptime
	r := newTestRelay(pc.server(t))
	call(r.power, "POST", `{"action":"sleep"}`, "", "a")
	pc.code.Store(0)
	call(r.status, "GET", "", "", "a")
	pc.code.Store(200)
	if s := state(t, call(r.status, "GET", "", "", "a")); s != "on" {
		t.Fatalf("want on after resume, got %s", s)
	}
}

func TestPowerStopsWaking(t *testing.T) {
	pc := &fakePC{}
	r := newTestRelay(pc.server(t))
	call(r.wake, "POST", "", "", "a")
	pc.code.Store(200)
	pc.uptime.Store(3600)
	call(r.power, "POST", `{"action":"shutdown"}`, "", "a")
	time.Sleep(100 * time.Millisecond)
	if r.looping() {
		t.Fatal("shutdown should end the wake loop")
	}
}

func TestAgentRefusesRelay(t *testing.T) {
	pc := &fakePC{}
	pc.code.Store(401)
	r := newTestRelay(pc.server(t))
	w := call(r.status, "GET", "", "", "a")
	if s := state(t, w); s != "on" || !strings.Contains(w.Body.String(), `"agent_error":"auth"`) {
		t.Fatalf("status: %s", w.Body)
	}
	if w := call(r.power, "POST", `{"action":"sleep"}`, "", "a"); w.Code != 502 || !strings.Contains(w.Body.String(), "agent_auth") {
		t.Fatalf("power: %d %s", w.Code, w.Body)
	}
}

func TestCancelClearsStopping(t *testing.T) {
	pc := &fakePC{}
	pc.code.Store(200)
	pc.uptime.Store(3600)
	r := newTestRelay(pc.server(t))
	call(r.power, "POST", `{"action":"shutdown"}`, "", "a")
	call(r.forward("DELETE", "/schedule"), "DELETE", "", "", "a")
	if s := state(t, call(r.status, "GET", "", "", "a")); s != "on" {
		t.Fatalf("want on after cancel, got %s", s)
	}
}
