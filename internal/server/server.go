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
	Page        string        // the sign-in page (board.BuildServer)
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
	tries    chan struct{} // at most a few sign-in attempts at once
}

// New makes the handler.
func New(st *Store, o Options) *Server {
	if o.SessionLife == 0 {
		o.SessionLife = 12 * time.Hour
	}
	if o.FailDelay == 0 {
		o.FailDelay = time.Second
	}
	if len(o.Hosts) == 0 {
		o.Hosts = []string{"localhost", "127.0.0.1", "[::1]"}
	}
	return &Server{st: st, o: o, pass: sha256.Sum256([]byte(o.Passphrase)), sessions: map[string]time.Time{}, tries: make(chan struct{}, 8)}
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

func (s *Server) page(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" || r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(s.o.Page))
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
	select {
	case s.tries <- struct{}{}:
		defer func() { <-s.tries }()
	default:
		http.Error(w, "busy, try again", http.StatusTooManyRequests)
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
		time.Sleep(s.o.FailDelay) // a flat wait per attempt; a right passphrase is never locked out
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
	s.sessions[tok] = now.Add(s.o.SessionLife)
	s.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: s.cookieName(), Value: tok, Path: "/", HttpOnly: true, Secure: !s.o.Dev, SameSite: http.SameSiteStrictMode, MaxAge: int(s.o.SessionLife.Seconds())})
	writeJSON(w, map[string]bool{"ok": true})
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
	st, err := s.st.Apply(in.Events)
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest) // the same words for every kind of bad event
		return
	}
	writeJSON(w, st)
}
