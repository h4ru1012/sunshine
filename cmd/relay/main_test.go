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

// testRelay is a relay with one PC; device fields and handlers can be used directly.
type testRelay struct {
	*device
	srv *relay
}

func (t testRelay) auth(h http.HandlerFunc) http.HandlerFunc { return t.srv.auth(h) }

func newTestRelay(agentURL string) testRelay {
	r := newRelay(config{APIToken: apiTok, Devices: []deviceConfig{testDevice("pc", "pc", agentURL)}})
	r.devices[0].wakeEvery = 20 * time.Millisecond
	return testRelay{r.devices[0], r}
}

func testDevice(id, typ, agentURL string) deviceConfig {
	return deviceConfig{ID: id, Name: id, Type: typ, MAC: "02-00-5E-10-00-01",
		AgentURL: agentURL, AgentToken: agentTok, Broadcasts: []string{"127.0.0.1:9"}}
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
	r.lastPower, r.lastWake = time.Now().Add(-2*r.grace().stop), time.Time{}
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

func (r *device) looping() bool { r.mu.Lock(); defer r.mu.Unlock(); return r.wakeLoop }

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
	call(r.schedule, "DELETE", "", "", "a")
	if s := state(t, call(r.status, "GET", "", "", "a")); s != "on" {
		t.Fatalf("want on after cancel, got %s", s)
	}
}

func do(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+apiTok)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestDevicesAreSeparate(t *testing.T) {
	pc, nas := &fakePC{}, &fakePC{}
	pc.code.Store(200)
	nas.code.Store(200)
	pc.uptime.Store(3600)
	nas.uptime.Store(3600)
	r := newRelay(config{APIToken: apiTok, Devices: []deviceConfig{
		testDevice("pc", "pc", pc.server(t)), testDevice("nas", "nas", nas.server(t))}})
	h := r.handler()

	if w := do(h, "POST", "/api/devices/nas/power", `{"action":"sleep"}`); w.Code != 400 {
		t.Fatalf("a NAS can't sleep: %d", w.Code)
	}
	time.Sleep(2 * time.Millisecond)
	if w := do(h, "POST", "/api/devices/nas/power", `{"action":"shutdown"}`); w.Code != 200 {
		t.Fatalf("nas shutdown: %d %s", w.Code, w.Body)
	}
	time.Sleep(2 * time.Millisecond)
	var out struct {
		Devices []struct {
			ID, Name, Type string
			Actions        []string
			Status         struct{ State string }
		}
	}
	if err := json.Unmarshal(do(h, "GET", "/api/devices", "").Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Devices) != 2 || out.Devices[0].Status.State != "on" || out.Devices[1].Status.State != "stopping" {
		t.Fatalf("only the NAS should be stopping: %+v", out)
	}
	if len(out.Devices[1].Actions) != 2 {
		t.Fatalf("nas actions: %v", out.Devices[1].Actions)
	}
	// Old apps know no devices: they get the first one.
	if s := state(t, do(h, "GET", "/api/status", "")); s != "on" {
		t.Fatalf("old path: %s", s)
	}
	if w := do(h, "POST", "/api/devices/tv/wake", ""); w.Code != 404 {
		t.Fatalf("unknown device: %d", w.Code)
	}
	req := httptest.NewRequest("GET", "/api/devices", nil)
	w := httptest.NewRecorder()
	if h.ServeHTTP(w, req); w.Code != 401 {
		t.Fatalf("no token: %d", w.Code)
	}
}

func TestCheckDevices(t *testing.T) {
	ok := testDevice("nas", "", "http://192.0.2.20:8766/")
	ok.MAC, ok.Broadcasts, ok.Name = "02-00-5E-10-00-01, 02:00:5E:10:00:02", nil, ""
	got, err := checkDevices([]deviceConfig{testDevice("pc", "pc", "http://192.0.2.10:8766"), ok}, []string{"192.0.2.255"})
	if err != nil {
		t.Fatal(err)
	}
	d := got[1]
	if d.Type != "pc" || d.Name != "nas" || len(d.macs()) != 2 || d.Broadcasts[0] != "192.0.2.255" || d.AgentURL != "http://192.0.2.20:8766" {
		t.Fatalf("defaults: %+v", d)
	}
	for name, change := range map[string]func(*deviceConfig){
		"id":    func(c *deviceConfig) { c.ID = "내 나스" },
		"type":  func(c *deviceConfig) { c.Type = "tv" },
		"mac":   func(c *deviceConfig) { c.MAC = "nope" },
		"nomac": func(c *deviceConfig) { c.MAC = "" },
		"url":   func(c *deviceConfig) { c.AgentURL = "192.0.2.20:8766" },
		"token": func(c *deviceConfig) { c.AgentToken = "short" },
	} {
		c := ok
		change(&c)
		if _, err := checkDevices([]deviceConfig{c}, nil); err == nil {
			t.Errorf("%s: should be refused", name)
		}
	}
	if _, err := checkDevices([]deviceConfig{ok, ok}, nil); err == nil {
		t.Error("same id twice should be refused")
	}
}
