// sunshine-relay runs on an always-on box in the same LAN as the PC (a Raspberry Pi here).
// It sends Wake-on-LAN packets and forwards power commands to sunshine-agent on the PC.
// It is meant to sit behind nginx (TLS + client certificate) and listens on localhost only.
//
// Settings come from environment variables (see deploy/pi/relay.env.example).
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
	"strings"
	"sync"
	"time"

	"github.com/h4ru1012/sunshine/internal/wol"
)

var version = "dev"

type config struct {
	Listen     string
	APIToken   string
	AgentURL   string
	AgentToken string
	PCMAC      string
	Broadcasts []string
	Iface      string // LAN interface for raw Ethernet WoL frames
}

func loadConfig() (config, error) {
	c := config{
		Listen:     env("SUNSHINE_LISTEN", "127.0.0.1:8765"),
		APIToken:   os.Getenv("SUNSHINE_API_TOKEN"),
		AgentURL:   strings.TrimRight(os.Getenv("SUNSHINE_AGENT_URL"), "/"),
		AgentToken: os.Getenv("SUNSHINE_AGENT_TOKEN"),
		PCMAC:      os.Getenv("SUNSHINE_PC_MAC"),
		Iface:      env("SUNSHINE_IFACE", "eth0"),
	}
	for _, b := range strings.Split(env("SUNSHINE_BROADCAST", "255.255.255.255"), ",") {
		if b = strings.TrimSpace(b); b != "" {
			c.Broadcasts = append(c.Broadcasts, b)
		}
	}
	var missing []string
	for k, v := range map[string]string{
		"SUNSHINE_API_TOKEN": c.APIToken, "SUNSHINE_AGENT_URL": c.AgentURL,
		"SUNSHINE_AGENT_TOKEN": c.AgentToken, "SUNSHINE_PC_MAC": c.PCMAC,
	} {
		if v == "" {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return c, fmt.Errorf("missing settings: %s", strings.Join(missing, ", "))
	}
	if len(c.APIToken) < 32 || len(c.AgentToken) < 32 {
		return c, errors.New("tokens must be at least 32 characters")
	}
	if _, err := wol.MagicPacket(c.PCMAC); err != nil {
		return c, err
	}
	return c, nil
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// ---- state ----

type relay struct {
	cfg    config
	client *http.Client

	mu              sync.Mutex
	lastWake        time.Time
	lastPower       time.Time // last shutdown/restart/sleep we forwarded
	lastPowerAction string
	lastDown        time.Time // last time the agent did not answer
	fails           map[string][]time.Time
	wakeUntil       time.Time // keep re-sending wake packets until then (or until the agent answers)
	wakeLoop        bool
	rawWarned       bool
	wakeEvery       time.Duration
}

const (
	wakeGrace  = 3 * time.Minute // "waking" this long after a wake packet if the agent isn't up yet
	powerGrace = 2 * time.Minute // "stopping" this long after a power command while the agent still answers
	stopGrace  = time.Minute     // after shutdown/sleep, Windows keeps going down after the agent stops answering
	wakeEvery  = 5 * time.Second // a PC that is still shutting down ignores magic packets, so keep sending
	failWindow = 15 * time.Minute
	failLimit  = 10
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "-version" {
		fmt.Println(version)
		return
	}
	cfg, err := loadConfig()
	if err != nil {
		log.Fatal(err)
	}
	r := &relay{
		cfg:    cfg,
		client: &http.Client{Timeout: 4 * time.Second},
		fails:  map[string][]time.Time{},

		wakeEvery: wakeEvery,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "version": version})
	})
	mux.HandleFunc("GET /api/status", r.auth(r.status))
	mux.HandleFunc("POST /api/wake", r.auth(r.wake))
	mux.HandleFunc("POST /api/power", r.auth(r.power))
	mux.HandleFunc("POST /api/schedule", r.auth(r.forward("POST", "/schedule")))
	mux.HandleFunc("DELETE /api/schedule", r.auth(r.forward("DELETE", "/schedule")))

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	log.Printf("sunshine-relay %s listening on %s, agent %s", version, cfg.Listen, cfg.AgentURL)
	log.Fatal(srv.ListenAndServe())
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

func (r *relay) callAgent(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, r.cfg.AgentURL+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+r.cfg.AgentToken)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	return resp.StatusCode, b, err
}

// probeAgent asks the agent for its status and remembers when it did not answer.
// authErr means the PC is on but refused our token or address.
func (r *relay) probeAgent(ctx context.Context) (agent map[string]any, up, authErr bool) {
	code, body, err := r.callAgent(ctx, "GET", "/status", nil)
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
	r.mu.Lock()
	r.lastDown = time.Now()
	r.mu.Unlock()
	return nil, false, false
}

// goingDown: a power command went out a moment ago and this is still the same boot,
// so an answering agent does not mean the PC is staying on. Callers hold r.mu.
func (r *relay) goingDown(agent map[string]any, now time.Time) bool {
	if r.lastPower.IsZero() || now.Sub(r.lastPower) >= powerGrace || r.lastDown.After(r.lastPower) {
		return false
	}
	up, ok := agent["uptime_seconds"].(float64)
	return ok && now.Add(-time.Duration(up)*time.Second).Before(r.lastPower)
}

// ---- handlers ----

func (r *relay) status(w http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 2500*time.Millisecond)
	defer cancel()
	agent, up, authErr := r.probeAgent(ctx)

	now := time.Now()
	r.mu.Lock()
	lastWake, lastPower, lastAction := r.lastWake, r.lastPower, r.lastPowerAction
	goingDown := r.goingDown(agent, now)
	r.mu.Unlock()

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
		case !lastWake.IsZero() && now.Sub(lastWake) < wakeGrace && lastWake.After(lastPower):
			out["state"] = "waking"
		case powerRecent && lastAction == "restart" && now.Sub(lastPower) < wakeGrace:
			out["state"] = "waking"
		case powerRecent && now.Sub(lastPower) < stopGrace:
			out["state"] = "stopping"
			out["stopping_action"] = lastAction
		}
	}
	if !lastWake.IsZero() {
		out["last_wake"] = lastWake.UTC().Format(time.RFC3339)
	}
	writeJSON(w, 200, out)
}

// sendWake sends the magic packet both as UDP broadcast and as a raw Ethernet frame.
func (r *relay) sendWake() error {
	udpErr := wol.Send(r.cfg.PCMAC, r.cfg.Broadcasts)
	rawErr := wol.SendRaw(r.cfg.PCMAC, r.cfg.Iface)
	if rawErr != nil {
		r.mu.Lock()
		if !r.rawWarned {
			log.Printf("raw WoL frame not sent: %v", rawErr)
			r.rawWarned = true
		}
		r.mu.Unlock()
	}
	if udpErr != nil && rawErr != nil {
		return udpErr
	}
	return nil
}

// awake reports whether the PC is up and staying up.
func (r *relay) awake() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	agent, up, _ := r.probeAgent(ctx)
	r.mu.Lock()
	defer r.mu.Unlock()
	return up && !r.goingDown(agent, time.Now())
}

// keepWaking re-sends the wake packet every wakeEvery until wakeUntil or the PC is up.
// An agent that is still answering while Windows shuts down does not count.
func (r *relay) keepWaking() {
	n := 1
	for {
		time.Sleep(r.wakeEvery)
		r.mu.Lock()
		done := time.Now().After(r.wakeUntil)
		if done {
			r.wakeLoop = false
		}
		r.mu.Unlock()
		if done {
			log.Printf("wake: stopped after %d sends", n)
			return
		}
		if r.awake() {
			r.mu.Lock()
			r.wakeLoop = false
			r.mu.Unlock()
			log.Printf("wake: PC answered after %d sends", n)
			return
		}
		if err := r.sendWake(); err != nil {
			log.Printf("wake resend failed: %v", err)
		}
		n++
	}
}

func (r *relay) wake(w http.ResponseWriter, req *http.Request) {
	if err := r.sendWake(); err != nil {
		log.Printf("wake failed: %v", err)
		writeErr(w, 500, "could not send wake packet")
		return
	}
	now := time.Now()
	r.mu.Lock()
	r.lastWake = now
	r.wakeUntil = now.Add(wakeGrace)
	start := !r.wakeLoop
	r.wakeLoop = true
	r.mu.Unlock()
	if start {
		go r.keepWaking()
	}
	log.Printf("wake sent by %s", clientIP(req))
	writeJSON(w, 200, map[string]any{"ok": true})
}

var powerActions = map[string]bool{"shutdown": true, "restart": true, "sleep": true}

func (r *relay) power(w http.ResponseWriter, req *http.Request) {
	body, err := io.ReadAll(io.LimitReader(req.Body, 4<<10))
	if err != nil {
		writeErr(w, 400, "bad body")
		return
	}
	var in struct {
		Action string `json:"action"`
	}
	if json.Unmarshal(body, &in) != nil || !powerActions[in.Action] {
		writeErr(w, 400, "action must be shutdown, restart or sleep")
		return
	}
	code, out, err := r.callAgent(req.Context(), "POST", "/power", body)
	if err != nil {
		writeErr(w, 502, "PC is not answering")
		return
	}
	if agentRefused(w, code) {
		return
	}
	if code == 200 {
		r.mu.Lock()
		r.wakeUntil = time.Time{} // do not wake it again unless asked after this
		r.lastPower = time.Now()
		r.lastPowerAction = in.Action
		r.mu.Unlock()
		log.Printf("power %s by %s", in.Action, clientIP(req))
	}
	writeRaw(w, code, out)
}

func (r *relay) forward(method, path string) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		var body []byte
		if method != "DELETE" {
			b, err := io.ReadAll(io.LimitReader(req.Body, 4<<10))
			if err != nil {
				writeErr(w, 400, "bad body")
				return
			}
			body = b
		}
		code, out, err := r.callAgent(req.Context(), method, path, body)
		if err != nil {
			writeErr(w, 502, "PC is not answering")
			return
		}
		if agentRefused(w, code) {
			return
		}
		if method == "DELETE" && code == 200 {
			// This also aborts a shutdown that was still counting down.
			r.mu.Lock()
			r.lastPower = time.Time{}
			r.mu.Unlock()
		}
		log.Printf("%s %s by %s -> %d", method, path, clientIP(req), code)
		writeRaw(w, code, out)
	}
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
