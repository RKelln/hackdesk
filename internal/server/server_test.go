package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func rig(t *testing.T) (*httptest.Server, *http.Client) {
	t.Helper()
	st := open(t, t.TempDir(), 0)
	srv := New(st, Options{Page: "<html>login</html>", Payload: []byte(`{"roster":[{"name":"Ann Fakelee"}]}`), Passphrase: "correct-horse", Hosts: []string{"example.test"}, Dev: true, FailDelay: time.Millisecond})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, ts.Client()
}

func do(t *testing.T, c *http.Client, method, url, host, origin, ctype, body, cookie string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	req.Host = host
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	if cookie != "" {
		req.Header.Set("Cookie", "hd="+cookie)
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var sb strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buf)
		sb.Write(buf[:n])
		if err != nil {
			break
		}
	}
	return resp, sb.String()
}

func login(t *testing.T, ts *httptest.Server, c *http.Client) string {
	t.Helper()
	resp, _ := do(t, c, "POST", ts.URL+"/api/login", "example.test", "http://example.test", "application/json", `{"passphrase":" correct-horse "}`, "")
	if resp.StatusCode != 200 {
		t.Fatalf("login %d", resp.StatusCode)
	}
	for _, ck := range resp.Cookies() {
		if ck.Name == "hd" {
			if !ck.HttpOnly || ck.SameSite != http.SameSiteStrictMode {
				t.Fatalf("cookie %+v", ck)
			}
			return ck.Value
		}
	}
	t.Fatal("no cookie")
	return ""
}

func TestNothingWorksWithoutASession(t *testing.T) {
	ts, c := rig(t)
	for _, p := range []string{"/api/board", "/api/state"} {
		if r, body := do(t, c, "GET", ts.URL+p, "example.test", "", "", "", ""); r.StatusCode != 401 || strings.Contains(body, "Fakelee") {
			t.Errorf("%s: %d %q", p, r.StatusCode, body)
		}
	}
	if r, _ := do(t, c, "POST", ts.URL+"/api/events", "example.test", "http://example.test", "application/json", `{"events":[]}`, ""); r.StatusCode != 401 {
		t.Errorf("events without a session: %d", r.StatusCode)
	}
	if r, body := do(t, c, "GET", ts.URL+"/", "example.test", "", "", "", ""); r.StatusCode != 200 || strings.Contains(body, "Fakelee") {
		t.Errorf("the sign-in page must hold no roster: %d %q", r.StatusCode, body)
	}
	if r, _ := do(t, c, "GET", ts.URL+"/state.jsonl", "example.test", "", "", "", ""); r.StatusCode != 404 {
		t.Errorf("only the page is served: %d", r.StatusCode)
	}
}

func TestLoginAndTheWholeRoundTrip(t *testing.T) {
	ts, c := rig(t)
	if r, _ := do(t, c, "POST", ts.URL+"/api/login", "example.test", "http://example.test", "application/json", `{"passphrase":"nope"}`, ""); r.StatusCode != 401 {
		t.Fatalf("wrong passphrase: %d", r.StatusCode)
	}
	tok := login(t, ts, c)
	if r, body := do(t, c, "GET", ts.URL+"/api/board", "example.test", "", "", "", tok); r.StatusCode != 200 || !strings.Contains(body, "Fakelee") {
		t.Fatalf("board: %d %q", r.StatusCode, body)
	}
	r, body := do(t, c, "POST", ts.URL+"/api/events", "example.test", "http://example.test", "application/json", `{"events":[{"type":"arrive","id":"p1"}]}`, tok)
	if r.StatusCode != 200 || !strings.Contains(body, `"p1":true`) {
		t.Fatalf("events: %d %q", r.StatusCode, body)
	}
	if _, body := do(t, c, "GET", ts.URL+"/api/state", "example.test", "", "", "", tok); !strings.Contains(body, `"seq":1`) {
		t.Fatalf("state %q", body)
	}
	do(t, c, "POST", ts.URL+"/api/logout", "example.test", "http://example.test", "application/json", `{}`, tok)
	if r, _ := do(t, c, "GET", ts.URL+"/api/state", "example.test", "", "", "", tok); r.StatusCode != 401 {
		t.Fatal("logout did not end the session")
	}
}

func TestHostOriginAndContentTypeAreChecked(t *testing.T) {
	ts, c := rig(t)
	tok := login(t, ts, c)
	good := `{"events":[]}`
	cases := []struct {
		name, host, origin, ctype string
		want                      int
	}{
		{"wrong host", "evil.test", "http://evil.test", "application/json", 421},
		{"no origin", "example.test", "", "application/json", 403},
		{"other origin", "example.test", "http://evil.test", "application/json", 403},
		{"not json", "example.test", "http://example.test", "text/plain", 415},
		{"ok", "example.test", "http://example.test", "application/json", 200},
	}
	for _, k := range cases {
		if r, _ := do(t, c, "POST", ts.URL+"/api/events", k.host, k.origin, k.ctype, good, tok); r.StatusCode != k.want {
			t.Errorf("%s: %d want %d", k.name, r.StatusCode, k.want)
		}
	}
	if r, _ := do(t, c, "GET", ts.URL+"/", "evil.test", "", "", "", ""); r.StatusCode != 421 {
		t.Errorf("a page for the wrong host: %d", r.StatusCode)
	}
}

func TestHostileRequestsGetOneAnswer(t *testing.T) {
	ts, c := rig(t)
	tok := login(t, ts, c)
	post := func(body string) (int, string) {
		r, b := do(t, c, "POST", ts.URL+"/api/events", "example.test", "http://example.test", "application/json", body, tok)
		return r.StatusCode, b
	}
	post(`{"events":[{"type":"arrive","id":"p1"}]}`)
	// an unknown person and a malformed event are answered alike, so ids cannot be probed
	c1, b1 := post(`{"events":[{"type":"arrive","id":"ghost"}]}`)
	c2, b2 := post(`{"events":[{"type":"nonsense"}]}`)
	if c1 != 200 || c2 != 200 || b1 != b2 || !strings.Contains(b1, `"rejected":1`) {
		t.Fatalf("%d %q / %d %q", c1, b1, c2, b2)
	}
	if c, _ := post(`{"events":[{"type":"arrive","id":"p1"}]}`); c != 200 {
		t.Fatalf("already-here answered %d", c)
	}
	for _, body := range []string{`not json`, `{"events":[{"type":"arrive","id":"p1","extra":1}]}`, `{"events":"x"}`, `[]`, strings.Repeat("a", 70*1024)} {
		if c, _ := post(body); c != 400 {
			t.Errorf("%.30q: %d", body, c)
		}
	}
	if r, _ := do(t, c, "GET", ts.URL+"/api/events", "example.test", "", "", "", tok); r.StatusCode != 405 {
		t.Errorf("GET on events: %d", r.StatusCode)
	}
}

func TestAFloodOfWrongPassphrasesCannotLockOutTheRightOne(t *testing.T) {
	st := open(t, t.TempDir(), 0)
	srv := New(st, Options{Page: "x", Passphrase: "correct-horse", Hosts: []string{"example.test"}, Dev: true, FailDelay: 300 * time.Millisecond})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	done := make(chan int, 40)
	for i := 0; i < 40; i++ {
		go func() {
			r, _ := do(t, ts.Client(), "POST", ts.URL+"/api/login", "example.test", "http://example.test", "application/json", `{"passphrase":"wrong-wrong-1"}`, "")
			done <- r.StatusCode
		}()
	}
	time.Sleep(50 * time.Millisecond)
	r, _ := do(t, ts.Client(), "POST", ts.URL+"/api/login", "example.test", "http://example.test", "application/json", `{"passphrase":"correct-horse"}`, "")
	if r.StatusCode != 200 {
		t.Fatalf("the right passphrase got %d during a flood", r.StatusCode)
	}
	limited := 0
	for i := 0; i < 40; i++ {
		if <-done == 429 {
			limited++
		}
	}
	if limited == 0 {
		t.Fatal("the flood was not limited")
	}
}

func TestSessionsExpire(t *testing.T) {
	st := open(t, t.TempDir(), 0)
	srv := New(st, Options{Page: "x", Passphrase: "pw-pw-pw-pw", Hosts: []string{"example.test"}, Dev: true, SessionLife: time.Millisecond, FailDelay: time.Millisecond})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	r, _ := do(t, ts.Client(), "POST", ts.URL+"/api/login", "example.test", "http://example.test", "application/json", `{"passphrase":"pw-pw-pw-pw"}`, "")
	tok := r.Cookies()[0].Value
	time.Sleep(20 * time.Millisecond)
	if r, _ := do(t, ts.Client(), "GET", ts.URL+"/api/state", "example.test", "", "", "", tok); r.StatusCode != 401 {
		t.Fatalf("an old session still works: %d", r.StatusCode)
	}
}

func TestProductionCookieNeedsTLSProxyPrefix(t *testing.T) {
	st := open(t, t.TempDir(), 0)
	srv := New(st, Options{Page: "x", Passphrase: "pw-pw-pw-pw", Hosts: []string{"example.test"}, FailDelay: time.Millisecond})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	r, _ := do(t, ts.Client(), "POST", ts.URL+"/api/login", "example.test", "http://example.test", "application/json", `{"passphrase":"pw-pw-pw-pw"}`, "")
	ck := r.Cookies()
	if len(ck) != 0 { // the client drops a Secure cookie on plain http; the header is what we check
		_ = ck
	}
	if h := r.Header.Get("Set-Cookie"); !strings.HasPrefix(h, "__Host-hd=") || !strings.Contains(h, "Secure") || !strings.Contains(h, "Path=/") || strings.Contains(h, "Domain") {
		t.Fatalf("cookie header %q", h)
	}
}
