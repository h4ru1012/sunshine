// sunshine-agent runs on the Windows PC (or a Synology NAS) and carries out power commands sent by sunshine-relay.
// It only accepts requests from the addresses listed in its config and with the right token.
//
// Config: C:\ProgramData\Sunshine\agent.json (written by deploy/pc/install-agent.ps1), or -config <path>
// (the NAS package in deploy/nas).
package main

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var version = "dev"

type config struct {
	Listen string   `json:"listen"`
	Token  string   `json:"token"`
	Allow  []string `json:"allow"` // source IPs allowed to talk to the agent
}

type schedule struct {
	Action string    `json:"action"`
	At     time.Time `json:"at"`
	SetAt  time.Time `json:"set_at"`
}

type agent struct {
	cfg   config
	allow map[string]bool
	sys   system
	state string // file that remembers the schedule over an agent restart ("" = don't)

	op    sync.Mutex // one power/schedule command at a time
	mu    sync.Mutex
	sched *schedule
}

// system is the OS side, swapped out in tests.
type system interface {
	Shutdown(delay time.Duration, restart bool) error
	Abort() error
	Sleep() error
	Uptime() time.Duration
}

// resumer is a system whose countdown lives in this process and is lost when the agent restarts.
type resumer interface {
	Resume(delay time.Duration, restart bool) error
}

// noter is a system with extra fields for /status.
type noter interface{ Notes() map[string]any }

func main() {
	defPath := filepath.Join(os.Getenv("ProgramData"), "Sunshine", "agent.json")
	cfgPath := flag.String("config", defPath, "config file")
	logPath := flag.String("log", "", "log file (default: stderr)")
	showVer := flag.Bool("version", false, "print version")
	flag.Parse()
	if *showVer {
		fmt.Println(version)
		return
	}
	if *logPath != "" {
		f, err := os.OpenFile(*logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err == nil {
			log.SetOutput(f)
		} else {
			log.Printf("log file: %v", err)
		}
	}
	cfg, err := loadConfig(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	a := newAgent(cfg, newSystem())
	a.state = filepath.Join(filepath.Dir(*cfgPath), "schedule.json")
	a.restoreSchedule()
	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           a.handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	log.Printf("sunshine-agent %s listening on %s, allow %v", version, cfg.Listen, cfg.Allow)
	log.Fatal(srv.ListenAndServe())
}

func loadConfig(path string) (config, error) {
	var c config
	b, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	if c.Listen == "" {
		c.Listen = ":8766"
	}
	if len(c.Token) < 32 {
		return c, errors.New("token must be at least 32 characters")
	}
	if len(c.Allow) == 0 {
		return c, errors.New("allow list is empty")
	}
	return c, nil
}

func newAgent(cfg config, sys system) *agent {
	a := &agent{cfg: cfg, sys: sys, allow: map[string]bool{}}
	for _, ip := range cfg.Allow {
		a.allow[strings.TrimSpace(ip)] = true
	}
	return a
}

func (a *agent) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /status", a.status)
	mux.HandleFunc("POST /power", a.power)
	mux.HandleFunc("POST /schedule", a.setSchedule)
	mux.HandleFunc("DELETE /schedule", a.cancelSchedule)
	return a.guard(mux)
}

func (a *agent) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		if !a.allow[host] {
			log.Printf("refused %s %s %s (not in allow list)", host, r.Method, r.URL.Path)
			writeErr(w, 403, "forbidden")
			return
		}
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if subtle.ConstantTimeCompare([]byte(tok), []byte(a.cfg.Token)) != 1 {
			log.Printf("bad token from %s", host)
			writeErr(w, 401, "unauthorized")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// setSched replaces the remembered schedule (nil = none), in memory and on disk.
func (a *agent) setSched(s *schedule) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.sched = s
	if a.state == "" {
		return
	}
	var err error
	if s == nil {
		if err = os.Remove(a.state); errors.Is(err, os.ErrNotExist) {
			err = nil
		}
	} else {
		b, _ := json.Marshal(s)
		err = os.WriteFile(a.state, b, 0o600)
	}
	if err != nil {
		log.Printf("schedule file: %v", err)
	}
}

// restoreSchedule picks the schedule up again after an agent restart. Windows drops its own
// countdown on reboot, so one made before this boot is gone.
func (a *agent) restoreSchedule() {
	b, err := os.ReadFile(a.state)
	if err != nil {
		return
	}
	var s schedule
	boot := time.Now().Add(-a.sys.Uptime())
	if json.Unmarshal(b, &s) != nil || !s.At.After(time.Now()) || s.SetAt.Before(boot) {
		a.setSched(nil)
		return
	}
	if r, ok := a.sys.(resumer); ok {
		if err := r.Resume(time.Until(s.At), s.Action == "restart"); err != nil {
			log.Printf("schedule lost: %v", err)
			a.setSched(nil)
			return
		}
	}
	a.mu.Lock()
	a.sched = &s
	a.mu.Unlock()
	log.Printf("still scheduled: %s", s.Action)
}

// abortPending drops any countdown Windows has, ours or not: a second one would be refused.
func (a *agent) abortPending() {
	_ = a.sys.Abort() // fails when there is none
	a.setSched(nil)
}

func (a *agent) currentSchedule() *schedule {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.sched != nil && time.Now().After(a.sched.At.Add(time.Minute)) {
		a.sched = nil // long past; we would not be running if it had fired
	}
	if a.sched == nil {
		return nil
	}
	s := *a.sched
	return &s
}

func (a *agent) status(w http.ResponseWriter, _ *http.Request) {
	host, _ := os.Hostname()
	up := a.sys.Uptime()
	out := map[string]any{
		"ok":             true,
		"version":        version,
		"hostname":       host,
		"uptime_seconds": int64(up.Seconds()),
		"boot_time":      time.Now().Add(-up).UTC().Format(time.RFC3339),
	}
	if s := a.currentSchedule(); s != nil {
		out["schedule"] = map[string]any{
			"action":            s.Action,
			"at":                s.At.UTC().Format(time.RFC3339),
			"remaining_seconds": int64(time.Until(s.At).Seconds()),
		}
	}
	if n, ok := a.sys.(noter); ok {
		for k, v := range n.Notes() {
			out[k] = v
		}
	}
	writeJSON(w, 200, out)
}

func readBody(r *http.Request, v any) error {
	b, err := io.ReadAll(io.LimitReader(r.Body, 4<<10))
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func (a *agent) power(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Action string `json:"action"`
	}
	if err := readBody(r, &in); err != nil {
		writeErr(w, 400, "bad body")
		return
	}
	var run func() error
	switch in.Action {
	case "shutdown":
		run = func() error { return a.sys.Shutdown(5*time.Second, false) }
	case "restart":
		run = func() error { return a.sys.Shutdown(5*time.Second, true) }
	case "sleep":
		// Delay so the HTTP answer gets out before the machine goes down.
		run = func() error { time.Sleep(2 * time.Second); return a.sys.Sleep() }
	default:
		writeErr(w, 400, "action must be shutdown, restart or sleep")
		return
	}
	a.op.Lock()
	defer a.op.Unlock()
	a.abortPending()
	log.Printf("power %s", in.Action)
	if in.Action == "sleep" {
		go func() {
			if err := run(); err != nil {
				log.Printf("sleep failed: %v", err)
			}
		}()
	} else if err := run(); err != nil {
		log.Printf("%s failed: %v", in.Action, err)
		writeErr(w, 500, in.Action+" failed: "+err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "action": in.Action})
}

const maxScheduleMinutes = 24 * 60

func (a *agent) setSchedule(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Minutes int    `json:"minutes"`
		Action  string `json:"action"`
	}
	if err := readBody(r, &in); err != nil {
		writeErr(w, 400, "bad body")
		return
	}
	if in.Action == "" {
		in.Action = "shutdown"
	}
	if in.Action != "shutdown" && in.Action != "restart" {
		writeErr(w, 400, "scheduled action must be shutdown or restart")
		return
	}
	if in.Minutes < 1 || in.Minutes > maxScheduleMinutes {
		writeErr(w, 400, fmt.Sprintf("minutes must be 1..%d", maxScheduleMinutes))
		return
	}
	a.op.Lock()
	defer a.op.Unlock()
	a.abortPending()
	d := time.Duration(in.Minutes) * time.Minute
	if err := a.sys.Shutdown(d, in.Action == "restart"); err != nil {
		writeErr(w, 500, "schedule failed: "+err.Error())
		return
	}
	now := time.Now()
	s := &schedule{Action: in.Action, At: now.Add(d), SetAt: now}
	a.setSched(s)
	log.Printf("scheduled %s in %d min", in.Action, in.Minutes)
	writeJSON(w, 200, map[string]any{"ok": true, "action": s.Action, "at": s.At.UTC().Format(time.RFC3339)})
}

func (a *agent) cancelSchedule(w http.ResponseWriter, _ *http.Request) {
	a.op.Lock()
	defer a.op.Unlock()
	had := a.currentSchedule() != nil
	err := a.sys.Abort()
	a.setSched(nil)
	if err != nil && had {
		log.Printf("abort: %v", err)
	}
	log.Printf("schedule cancelled (had=%v)", had)
	writeJSON(w, 200, map[string]any{"ok": true, "cancelled": had})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	b, _ := json.Marshal(v)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	w.Write(b)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"ok": false, "error": msg})
}
