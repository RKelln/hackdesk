package server

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Options configure the HTTP front.
type Options struct {
	Page        string        // the staff sign-in page (board.BuildServer), at /staff (and at / when there is no Directory)
	MePage      string        // the page where a person finds their own team, at /
	Directory   *Directory    // nil turns self-service off
	LookupDelay time.Duration // wait before every self-service answer; default 150ms
	Payload     []byte        // roster, teams, settings: sent only to a signed-in session
	Passphrase  string        // the one shared staff passphrase
	Hosts       []string      // Host header names accepted (without port); empty means localhost only
	Dev         bool          // plain-HTTP cookie for local testing (no __Host- prefix, no Secure)
	SessionLife time.Duration // default 12h
	FailDelay   time.Duration // wait after a wrong passphrase; default 1s
}

// Server is the HTTP handler.
type Server struct {
	st       *Store
	o        Options
	pass     [32]byte
	mu       sync.Mutex
	sessions map[string]time.Time
	failSec  time.Time
	failN    int
	lookSec  time.Time
	lookN    int
}

// New makes the handler.
func New(st *Store, o Options) *Server {
	if o.SessionLife == 0 {
		o.SessionLife = 12 * time.Hour
	}
	if o.LookupDelay == 0 {
		o.LookupDelay = 150 * time.Millisecond
	}
	if o.FailDelay == 0 {
		o.FailDelay = time.Second
	}
	if len(o.Hosts) == 0 {
		o.Hosts = []string{"localhost", "127.0.0.1", "[::1]"}
	}
	return &Server{st: st, o: o, pass: sha256.Sum256([]byte(o.Passphrase)), sessions: map[string]time.Time{}}
}

func (s *Server) cookieName() string {
	if s.o.Dev {
		return "hd"
	}
	return "__Host-hd"
}

// Handler returns the routes behind the host check and the security headers.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.page)
	mux.HandleFunc("/staff", s.staffPage)
	mux.HandleFunc("/api/me", s.me)
	mux.HandleFunc("/api/login", s.login)
	mux.HandleFunc("/api/logout", s.guard(s.logout))
	mux.HandleFunc("/api/board", s.guard(s.board))
	mux.HandleFunc("/api/state", s.guard(s.state))
	mux.HandleFunc("/api/events", s.guard(s.events))
	return s.outer(mux)
}

func hostOnly(h string) string {
	if strings.HasPrefix(h, "[") { // [::1]:8080
		if i := strings.Index(h, "]"); i > 0 {
			return h[:i+1]
		}
	}
	if host, _, err := net.SplitHostPort(h); err == nil {
		return host
	}
	return h
}

func (s *Server) outer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ok := false
		for _, h := range s.o.Hosts {
			if strings.EqualFold(hostOnly(r.Host), h) {
				ok = true
			}
		}
		if !ok { // DNS rebinding and wrong-name requests
			http.Error(w, "unknown host", http.StatusMisdirectedRequest)
			return
		}
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		h.Set("Content-Security-Policy", "frame-ancestors 'none'")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		if r.Method == http.MethodPost {
			o := r.Header.Get("Origin")
			u, err := url.Parse(o)
			if o == "" || err != nil || !strings.EqualFold(u.Host, r.Host) {
				http.Error(w, "bad origin", http.StatusForbidden)
				return
			}
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
				http.Error(w, "json only", http.StatusUnsupportedMediaType)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) html(w http.ResponseWriter, page string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(page))
}

// page is "/": the page for participants, or the staff page when self-service is off.
func (s *Server) page(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" || r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	if s.o.Directory != nil && s.o.MePage != "" {
		s.html(w, s.o.MePage)
		return
	}
	s.html(w, s.o.Page)
}

// staffPage is "/staff": the sign-in and board for staff.
func (s *Server) staffPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	s.html(w, s.o.Page)
}

func newToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "post only", http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		Passphrase string `json:"passphrase"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	got := sha256.Sum256([]byte(strings.TrimSpace(in.Passphrase)))
	if subtle.ConstantTimeCompare(got[:], s.pass[:]) != 1 {
		// The right passphrase is checked first and never waits, so no flood of wrong ones can lock the
		// desks out. Wrong ones are limited server-wide and each waits before the answer.
		if !s.failAllowed() {
			http.Error(w, "too many wrong tries, wait a moment", http.StatusTooManyRequests)
			return
		}
		time.Sleep(s.o.FailDelay)
		http.Error(w, "wrong passphrase", http.StatusUnauthorized)
		return
	}
	tok := newToken()
	s.mu.Lock()
	now := time.Now()
	for k, exp := range s.sessions {
		if now.After(exp) {
			delete(s.sessions, k)
		}
	}
	if len(s.sessions) >= 500 {
		s.mu.Unlock()
		http.Error(w, "too many sessions", http.StatusServiceUnavailable)
		return
	}
	s.sessions[tok] = now.Add(s.o.SessionLife)
	s.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: s.cookieName(), Value: tok, Path: "/", HttpOnly: true, Secure: !s.o.Dev, SameSite: http.SameSiteStrictMode, MaxAge: int(s.o.SessionLife.Seconds())})
	writeJSON(w, map[string]bool{"ok": true})
}

// failAllowed lets at most 10 wrong passphrases through per second for the whole server (about 36,000
// an hour at most), whoever sends them.
func (s *Server) failAllowed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().Truncate(time.Second)
	if !now.Equal(s.failSec) {
		s.failSec, s.failN = now, 0
	}
	s.failN++
	return s.failN <= 10
}

func (s *Server) valid(r *http.Request) (string, bool) {
	c, err := r.Cookie(s.cookieName())
	if err != nil {
		return "", false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	exp, ok := s.sessions[c.Value]
	if !ok || time.Now().After(exp) {
		delete(s.sessions, c.Value)
		return "", false
	}
	return c.Value, true
}

func (s *Server) guard(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := s.valid(r); !ok {
			http.Error(w, "sign in first", http.StatusUnauthorized)
			return
		}
		h(w, r)
	}
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "post only", http.StatusMethodNotAllowed)
		return
	}
	if tok, ok := s.valid(r); ok {
		s.mu.Lock()
		delete(s.sessions, tok)
		s.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: s.cookieName(), Value: "", Path: "/", HttpOnly: true, Secure: !s.o.Dev, SameSite: http.SameSiteStrictMode, MaxAge: -1})
	writeJSON(w, map[string]bool{"ok": true})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) board(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "get only", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(s.o.Payload)
}

func (s *Server) state(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "get only", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, s.st.Snapshot())
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "post only", http.StatusMethodNotAllowed)
		return
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	var in struct {
		Events []Event `json:"events"`
	}
	if err := dec.Decode(&in); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	st, rejected, err := s.st.Apply(in.Events)
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	// Events that did not fit are skipped the same way whatever was wrong with them, so ids cannot be probed.
	writeJSON(w, struct {
		State
		Rejected int `json:"rejected"`
	}{st, rejected})
}
