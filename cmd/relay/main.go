// sunshine-relay runs on an always-on box in the same LAN as the devices (a Raspberry Pi here).
// It sends Wake-on-LAN packets and forwards power commands to sunshine-agent on each PC or NAS.
// It is meant to sit behind nginx (TLS + client certificate) and listens on localhost only.
//
// Settings and the first PC come from environment variables (see deploy/pi/relay.env.example),
// more devices from devices.json (see devices.go).
package main

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/h4ru1012/sunshine/internal/wol"
)

var version = "dev"

type config struct {
	Listen   string
	APIToken string
	Iface    string // LAN interface for raw Ethernet WoL frames
	Devices  []deviceConfig
}

func loadConfig() (config, error) {
	c := config{
		Listen:   env("SUNSHINE_LISTEN", "127.0.0.1:8765"),
		APIToken: os.Getenv("SUNSHINE_API_TOKEN"),
		Iface:    env("SUNSHINE_IFACE", "eth0"),
	}
	first := deviceConfig{
		ID:         "pc",
		Name:       os.Getenv("SUNSHINE_PC_NAME"), // empty: the app uses the name in its setup file,
		Type:       "pc",
		MAC:        os.Getenv("SUNSHINE_PC_MAC"),
		AgentURL:   os.Getenv("SUNSHINE_AGENT_URL"),
		AgentToken: os.Getenv("SUNSHINE_AGENT_TOKEN"),
	}
	for _, b := range strings.Split(env("SUNSHINE_BROADCAST", "255.255.255.255"), ",") {
		if b = strings.TrimSpace(b); b != "" {
			first.Broadcasts = append(first.Broadcasts, b)
		}
	}
	var missing []string
	for k, v := range map[string]string{
		"SUNSHINE_API_TOKEN": c.APIToken, "SUNSHINE_AGENT_URL": first.AgentURL,
		"SUNSHINE_AGENT_TOKEN": first.AgentToken, "SUNSHINE_PC_MAC": first.MAC,
	} {
		if v == "" {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return c, fmt.Errorf("missing settings: %s", strings.Join(missing, ", "))
	}
	if len(c.APIToken) < 32 {
		return c, errors.New("SUNSHINE_API_TOKEN must be at least 32 characters")
	}
	more, err := readDevices(os.Getenv("SUNSHINE_DEVICES"))
	if err != nil {
		return c, err
	}
	c.Devices, err = checkDevices(append([]deviceConfig{first}, more...), first.Broadcasts)
	return c, err
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// ---- state ----

type relay struct {
	cfg     config
	devices []*device

	mu    sync.Mutex
	fails map[string][]time.Time
}

// device is one PC or NAS and what we remember about it.
type device struct {
	cfg    deviceConfig
	iface  string
	client *http.Client

	mu              sync.Mutex
	lastWake        time.Time
	lastPower       time.Time // last shutdown/restart/sleep we forwarded
	lastPowerAction string
	lastDown        time.Time // last time the agent did not answer
	wakeUntil       time.Time // keep re-sending wake packets until then (or until the agent answers)
	wakeLoop        bool
	rawWarned       bool
	wakeEvery       time.Duration
}

const (
	wakeEvery  = 5 * time.Second // a PC that is still shutting down ignores magic packets, so keep sending
	failWindow = 15 * time.Minute
	failLimit  = 10
)

// graces are how long a state is assumed while the agent can't tell.
type graces struct {
	wake  time.Duration // "waking" this long after a wake packet if the agent isn't up yet
	power time.Duration // "stopping" this long after a power command while the agent still answers
	stop  time.Duration // after shutdown/sleep, the machine keeps going down after the agent stops answering
}

var gracesOf = map[string]graces{
	"pc":  {wake: 3 * time.Minute, power: 2 * time.Minute, stop: time.Minute},
	"nas": {wake: 10 * time.Minute, power: 5 * time.Minute, stop: 3 * time.Minute}, // stops services and disks first
}

func (d *device) grace() graces { return gracesOf[d.cfg.Type] }

func newRelay(cfg config) *relay {
	r := &relay{cfg: cfg, fails: map[string][]time.Time{}}
	for _, c := range cfg.Devices {
		r.devices = append(r.devices, &device{
			cfg: c, iface: cfg.Iface, client: &http.Client{Timeout: 4 * time.Second}, wakeEvery: wakeEvery,
		})
	}
	return r
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "-version" {
		fmt.Println(version)
		return
	}
	cfg, err := loadConfig()
	if err != nil {
		log.Fatal(err)
	}
	r := newRelay(cfg)
	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           r.handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	log.Printf("sunshine-relay %s listening on %s", version, cfg.Listen)
	for _, d := range cfg.Devices {
		log.Printf("device %s (%s): agent %s", d.ID, d.Type, d.AgentURL)
	}
	log.Fatal(srv.ListenAndServe())
}

func (r *relay) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "version": version})
	})
	mux.HandleFunc("GET /api/devices", r.auth(r.list))
	// The paths without a device are for apps older than 0.2.0 and mean the first device.
	for _, base := range []string{"/api", "/api/devices/{id}"} {
		mux.HandleFunc("GET "+base+"/status", r.auth(r.on((*device).status)))
		mux.HandleFunc("POST "+base+"/wake", r.auth(r.on((*device).wake)))
		mux.HandleFunc("POST "+base+"/power", r.auth(r.on((*device).power)))
		mux.HandleFunc("POST "+base+"/schedule", r.auth(r.on((*device).schedule)))
		mux.HandleFunc("DELETE "+base+"/schedule", r.auth(r.on((*device).schedule)))
	}
	return mux
}

// on runs a device handler for the device named in the path, or the first one.
func (r *relay) on(h func(*device, http.ResponseWriter, *http.Request)) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		id := req.PathValue("id")
		for _, d := range r.devices {
			if id == "" || d.cfg.ID == id {
				h(d, w, req)
				return
			}
		}
		writeJSON(w, 404, map[string]any{"ok": false, "code": "no_device", "error": "no such device"})
	}
}

// list answers with every device and its current state, asked at the same time.
func (r *relay) list(w http.ResponseWriter, req *http.Request) {
	out := make([]map[string]any, len(r.devices))
	var wg sync.WaitGroup
	for i, d := range r.devices {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out[i] = map[string]any{
				"id": d.cfg.ID, "name": d.cfg.Name, "type": d.cfg.Type,
				"actions": actionsOf[d.cfg.Type], "status": d.state(req.Context()),
			}
		}()
	}
	wg.Wait()
	writeJSON(w, 200, map[string]any{"devices": out})
}

// ---- auth ----

func clientIP(req *http.Request) string {
	// nginx sets X-Real-IP; we only listen on localhost so it can be trusted.
	if ip := req.Header.Get("X-Real-IP"); ip != "" {
		return ip
	}
	host, _, _ := net.SplitHostPort(req.RemoteAddr)
	return host
}

func (r *relay) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		ip := clientIP(req)
		now := time.Now()
		r.mu.Lock()
		recent := r.fails[ip][:0]
		for _, t := range r.fails[ip] {
			if now.Sub(t) < failWindow {
				recent = append(recent, t)
			}
		}
		if len(recent) == 0 {
			delete(r.fails, ip)
		} else {
			r.fails[ip] = recent
		}
		blocked := len(recent) >= failLimit
		r.mu.Unlock()
		if blocked {
			writeErr(w, 429, "too many failed attempts, try later")
			return
		}
		tok := strings.TrimPrefix(req.Header.Get("Authorization"), "Bearer ")
		if subtle.ConstantTimeCompare([]byte(tok), []byte(r.cfg.APIToken)) != 1 {
			r.mu.Lock()
			r.fails[ip] = append(r.fails[ip], now)
			r.mu.Unlock()
			log.Printf("auth fail from %s %s %s", ip, req.Method, req.URL.Path)
			writeErr(w, 401, "unauthorized")
			return
		}
		next(w, req)
	}
}

// ---- agent calls ----

func (d *device) callAgent(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, d.cfg.AgentURL+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+d.cfg.AgentToken)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	return resp.StatusCode, b, err
}

// probeAgent asks the agent for its status and remembers when it did not answer.
// authErr means the PC is on but refused our token or address.
func (d *device) probeAgent(ctx context.Context) (agent map[string]any, up, authErr bool) {
	code, body, err := d.callAgent(ctx, "GET", "/status", nil)
	switch {
	case err == nil && code == 200:
		_ = json.Unmarshal(body, &agent)
		return agent, true, false
	case err == nil && (code == 401 || code == 403):
		return nil, true, true
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		return nil, false, false // the phone hung up; says nothing about the PC
	}
	d.mu.Lock()
	d.lastDown = time.Now()
	d.mu.Unlock()
	return nil, false, false
}

// goingDown: a power command went out a moment ago and this is still the same boot,
// so an answering agent does not mean the PC is staying on. Callers hold d.mu.
func (d *device) goingDown(agent map[string]any, now time.Time) bool {
	if d.lastPower.IsZero() || now.Sub(d.lastPower) >= d.grace().power || d.lastDown.After(d.lastPower) {
		return false
	}
	up, ok := agent["uptime_seconds"].(float64)
	return ok && now.Add(-time.Duration(up)*time.Second).Before(d.lastPower)
}

// ---- handlers ----

func (d *device) status(w http.ResponseWriter, req *http.Request) {
	writeJSON(w, 200, d.state(req.Context()))
}

func (d *device) state(parent context.Context) map[string]any {
	ctx, cancel := context.WithTimeout(parent, 2500*time.Millisecond)
	defer cancel()
	agent, up, authErr := d.probeAgent(ctx)

	now := time.Now()
	d.mu.Lock()
	lastWake, lastPower, lastAction := d.lastWake, d.lastPower, d.lastPowerAction
	goingDown := d.goingDown(agent, now)
	d.mu.Unlock()

	out := map[string]any{"checked_at": now.UTC().Format(time.RFC3339)}
	powerRecent := !lastPower.IsZero() && lastPower.After(lastWake)
	if up {
		out["state"] = "on"
		if authErr {
			out["agent_error"] = "auth"
		} else {
			out["agent"] = agent
		}
		if goingDown && powerRecent {
			out["state"] = "stopping"
			out["stopping_action"] = lastAction
		} else if goingDown {
			out["state"] = "waking" // asked to wake again before it finished going down
		}
	} else {
		out["state"] = "off"
		switch {
		case !lastWake.IsZero() && now.Sub(lastWake) < d.grace().wake && lastWake.After(lastPower):
			out["state"] = "waking"
		case powerRecent && lastAction == "restart" && now.Sub(lastPower) < d.grace().wake:
			out["state"] = "waking"
		case powerRecent && now.Sub(lastPower) < d.grace().stop:
			out["state"] = "stopping"
			out["stopping_action"] = lastAction
		}
	}
	if !lastWake.IsZero() {
		out["last_wake"] = lastWake.UTC().Format(time.RFC3339)
	}
	return out
}

// sendWake sends the magic packet both as UDP broadcast and as a raw Ethernet frame.
func (d *device) sendWake() error {
	var udpErr, rawErr error
	for _, mac := range d.cfg.macs() {
		udpErr = errors.Join(udpErr, wol.Send(mac, d.cfg.Broadcasts))
		rawErr = errors.Join(rawErr, wol.SendRaw(mac, d.iface))
	}
	if rawErr != nil {
		d.mu.Lock()
		if !d.rawWarned {
			log.Printf("raw WoL frame not sent: %v", rawErr)
			d.rawWarned = true
		}
		d.mu.Unlock()
	}
	if udpErr != nil && rawErr != nil {
		return udpErr
	}
	return nil
}

// awake reports whether the PC is up and staying up.
func (d *device) awake() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	agent, up, _ := d.probeAgent(ctx)
	d.mu.Lock()
	defer d.mu.Unlock()
	return up && !d.goingDown(agent, time.Now())
}

// keepWaking re-sends the wake packet every wakeEvery until wakeUntil or the PC is up.
// An agent that is still answering while Windows shuts down does not count.
func (d *device) keepWaking() {
	n := 1
	for {
		time.Sleep(d.wakeEvery)
		d.mu.Lock()
		done := time.Now().After(d.wakeUntil)
		if done {
			d.wakeLoop = false
		}
		d.mu.Unlock()
		if done {
			log.Printf("%s: wake stopped after %d sends", d.cfg.ID, n)
			return
		}
		if d.awake() {
			d.mu.Lock()
			d.wakeLoop = false
			d.mu.Unlock()
			log.Printf("%s: answered after %d wake sends", d.cfg.ID, n)
			return
		}
		if err := d.sendWake(); err != nil {
			log.Printf("%s: wake resend failed: %v", d.cfg.ID, err)
		}
		n++
	}
}

func (d *device) wake(w http.ResponseWriter, req *http.Request) {
	if err := d.sendWake(); err != nil {
		log.Printf("%s: wake failed: %v", d.cfg.ID, err)
		writeErr(w, 500, "could not send wake packet")
		return
	}
	now := time.Now()
	d.mu.Lock()
	d.lastWake = now
	d.wakeUntil = now.Add(d.grace().wake)
	start := !d.wakeLoop
	d.wakeLoop = true
	d.mu.Unlock()
	if start {
		go d.keepWaking()
	}
	log.Printf("%s: wake sent by %s", d.cfg.ID, clientIP(req))
	writeJSON(w, 200, map[string]any{"ok": true})
}

// actionsOf lists what a kind of device can do. DSM has no suspend.
var actionsOf = map[string][]string{
	"pc":  {"shutdown", "restart", "sleep"},
	"nas": {"shutdown", "restart"},
}

func (d *device) power(w http.ResponseWriter, req *http.Request) {
	body, err := io.ReadAll(io.LimitReader(req.Body, 4<<10))
	if err != nil {
		writeErr(w, 400, "bad body")
		return
	}
	var in struct {
		Action string `json:"action"`
	}
	if json.Unmarshal(body, &in) != nil || !slices.Contains(actionsOf[d.cfg.Type], in.Action) {
		writeErr(w, 400, "action must be one of "+strings.Join(actionsOf[d.cfg.Type], ", "))
		return
	}
	code, out, err := d.callAgent(req.Context(), "POST", "/power", body)
	if err != nil {
		writeErr(w, 502, "PC is not answering")
		return
	}
	if agentRefused(w, code) {
		return
	}
	if code == 200 {
		d.mu.Lock()
		d.wakeUntil = time.Time{} // do not wake it again unless asked after this
		d.lastPower = time.Now()
		d.lastPowerAction = in.Action
		d.mu.Unlock()
		log.Printf("%s: power %s by %s", d.cfg.ID, in.Action, clientIP(req))
	}
	writeRaw(w, code, out)
}

// schedule passes a schedule (POST) or its cancellation (DELETE) on to the agent.
func (d *device) schedule(w http.ResponseWriter, req *http.Request) {
	var body []byte
	if req.Method != "DELETE" {
		b, err := io.ReadAll(io.LimitReader(req.Body, 4<<10))
		if err != nil {
			writeErr(w, 400, "bad body")
			return
		}
		body = b
	}
	code, out, err := d.callAgent(req.Context(), req.Method, "/schedule", body)
	if err != nil {
		writeErr(w, 502, "PC is not answering")
		return
	}
	if agentRefused(w, code) {
		return
	}
	if req.Method == "DELETE" && code == 200 {
		// This also aborts a shutdown that was still counting down.
		d.mu.Lock()
		d.lastPower = time.Time{}
		d.mu.Unlock()
	}
	log.Printf("%s: %s schedule by %s -> %d", d.cfg.ID, req.Method, clientIP(req), code)
	writeRaw(w, code, out)
}

// agentRefused answers for an agent that rejected the relay itself, so the phone does not
// take it for a problem with its own token.
func agentRefused(w http.ResponseWriter, code int) bool {
	if code != 401 && code != 403 {
		return false
	}
	log.Printf("agent refused the relay: %d", code)
	writeJSON(w, 502, map[string]any{"ok": false, "code": "agent_auth", "error": "the PC agent refused the relay"})
	return true
}

// ---- helpers ----

func writeJSON(w http.ResponseWriter, code int, v any) {
	b, _ := json.Marshal(v)
	writeRaw(w, code, b)
}

func writeRaw(w http.ResponseWriter, code int, b []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	w.Write(b)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"ok": false, "error": msg})
}
