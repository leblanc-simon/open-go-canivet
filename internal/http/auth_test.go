package http

import (
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/sleblanc/open-go-canivet/internal/auth"
	"github.com/sleblanc/open-go-canivet/internal/db"
	"github.com/sleblanc/open-go-canivet/internal/mailer"
	"github.com/sleblanc/open-go-canivet/internal/models"
	"github.com/sleblanc/open-go-canivet/web"
)

// newTestServer monte un Server complet sur une DB SQLite en mémoire, avec les
// templates et assets embarqués, et un mailer non configuré (silencieux).
func newTestServer(t *testing.T, cfgOverride func(*Config)) (*Server, *sql.DB) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	cfg := Config{
		BaseURL:      "http://test.local",
		Static:       web.Static,
		Template:     web.Templates,
		SessionTTL:   1 * time.Hour,
		AppIssuer:    "Test",
		CookieSecure: "off",
		LoginRPM:     0, // désactivé par défaut dans les tests sauf override
		LoginBurst:   0,
	}
	if cfgOverride != nil {
		cfgOverride(&cfg)
	}
	srv, err := NewServer(conn, cfg, mailer.New(mailer.Config{}))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	return srv, conn
}

// seedUser crée un user actif avec un MDP connu. Si totpSecret est non vide,
// active TOTP et marque MFA configurée.
func seedUser(t *testing.T, srv *Server, email, password string, totpSecret string) *models.User {
	t.Helper()
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	u, err := srv.users.Create(email, hash, models.RoleAdmin, false)
	if err != nil {
		t.Fatalf("user create: %v", err)
	}
	if totpSecret != "" {
		if err := srv.users.SetTOTP(u.ID, totpSecret, true); err != nil {
			t.Fatalf("SetTOTP: %v", err)
		}
		if err := srv.users.SetMFASetupDone(u.ID, true); err != nil {
			t.Fatalf("SetMFASetupDone: %v", err)
		}
		u, _ = srv.users.GetByID(u.ID)
	}
	return u
}

func loginPost(srv *Server, email, password string) *http.Response {
	form := url.Values{}
	form.Set("email", email)
	form.Set("password", password)
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.RemoteAddr = "10.0.0.1:42000"
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	return w.Result()
}

func TestLogin_BadPasswordReturnsGenericError(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	totpSecret := "JBSWY3DPEHPK3PXP"
	seedUser(t, srv, "judge@example.fr", "GoodPass123", totpSecret)

	resp := loginPost(srv, "judge@example.fr", "wrong-password")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d, want 200 (re-render login)", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), "Identifiants invalides") {
		t.Fatalf("expected generic error in body, got: %s", string(body))
	}
	// Pas de session posée.
	for _, c := range resp.Cookies() {
		if c.Name == sessionCookieName && c.Value != "" {
			t.Fatalf("session cookie set on failed login: %+v", c)
		}
	}
}

func TestLogin_UnknownUserReturnsGenericError(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	resp := loginPost(srv, "ghost@example.fr", "whatever")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d, want 200", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), "Identifiants invalides") {
		t.Fatalf("expected generic error, got: %s", string(body))
	}
}

func TestLogin_InactiveUserBlocked(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	u := seedUser(t, srv, "off@example.fr", "GoodPass123", "JBSWY3DPEHPK3PXP")
	if err := srv.users.UpdateRoleAndStatus(u.ID, models.RoleAdmin, false); err != nil {
		t.Fatalf("UpdateRoleAndStatus: %v", err)
	}
	resp := loginPost(srv, "off@example.fr", "GoodPass123")
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), "Identifiants invalides") {
		t.Fatalf("inactive user must get generic error, got: %s", string(body))
	}
}

func TestLogin_SuccessIssuesMFAChallenge(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	seedUser(t, srv, "ok@example.fr", "GoodPass123", "JBSWY3DPEHPK3PXP")
	resp := loginPost(srv, "ok@example.fr", "GoodPass123")
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("status=%d, want 303", resp.StatusCode)
	}
	loc := resp.Header.Get("Location")
	if !strings.HasPrefix(loc, "/login/2fa") {
		t.Fatalf("expected redirect to /login/2fa, got %q", loc)
	}
	var hasMFA bool
	for _, c := range resp.Cookies() {
		if c.Name == mfaChallengeCookie && c.Value != "" {
			hasMFA = true
		}
		if c.Name == sessionCookieName && c.Value != "" {
			t.Fatalf("session cookie must NOT be set before 2FA: %+v", c)
		}
	}
	if !hasMFA {
		t.Fatalf("expected mfa challenge cookie to be set")
	}
}

func TestLogin_MFASetupPendingFlow(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	// User sans TOTP activé → flow setup.
	seedUser(t, srv, "newbie@example.fr", "GoodPass123", "")

	resp := loginPost(srv, "newbie@example.fr", "GoodPass123")
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("status=%d", resp.StatusCode)
	}
	if resp.Header.Get("Location") != "/profile/mfa-setup" {
		t.Fatalf("expected redirect to /profile/mfa-setup, got %q", resp.Header.Get("Location"))
	}
	// Une session purpose=setup doit être posée.
	var hasSession bool
	for _, c := range resp.Cookies() {
		if c.Name == sessionCookieName && c.Value != "" {
			hasSession = true
		}
	}
	if !hasSession {
		t.Fatalf("expected setup session cookie")
	}
}

func TestTwoFA_TOTPValidOpensSession(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	secret := "JBSWY3DPEHPK3PXP" // base32, "Hello!" — accepté par pquerna/otp
	seedUser(t, srv, "ok@example.fr", "GoodPass123", secret)

	// Étape 1 : POST /login → cookie MFA challenge.
	resp := loginPost(srv, "ok@example.fr", "GoodPass123")
	mfaCookie := pickCookie(resp.Cookies(), mfaChallengeCookie)
	if mfaCookie == nil {
		t.Fatalf("no mfa cookie")
	}

	// Étape 2 : POST /login/2fa avec un code TOTP courant.
	code, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatalf("totp.GenerateCode: %v", err)
	}
	resp2 := submit2FA(srv, mfaCookie, "totp", code)
	if resp2.StatusCode != http.StatusSeeOther {
		body, _ := io.ReadAll(resp2.Body)
		t.Fatalf("status=%d body=%s", resp2.StatusCode, body)
	}
	// Une session auth doit être posée.
	if pickCookie(resp2.Cookies(), sessionCookieName) == nil {
		t.Fatalf("session cookie not set after 2FA success")
	}
}

func TestTwoFA_AttemptsExhaustedClearsChallenge(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	secret := "JBSWY3DPEHPK3PXP"
	seedUser(t, srv, "bf@example.fr", "GoodPass123", secret)

	resp := loginPost(srv, "bf@example.fr", "GoodPass123")
	mfaCookie := pickCookie(resp.Cookies(), mfaChallengeCookie)
	if mfaCookie == nil {
		t.Fatalf("no mfa cookie")
	}

	// 5 tentatives ratées : la 6e doit déclencher "exhausted".
	var last *http.Response
	for i := 0; i < 6; i++ {
		last = submit2FA(srv, mfaCookie, "totp", "000000")
	}
	if last.StatusCode != http.StatusSeeOther {
		t.Fatalf("status=%d, expected 303 redirect after exhaustion", last.StatusCode)
	}
	if !strings.Contains(last.Header.Get("Location"), "2fa_exhausted") {
		t.Fatalf("expected /login?err=2fa_exhausted, got %q", last.Header.Get("Location"))
	}
}

func TestSecurityHeadersPresent(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	req.RemoteAddr = "10.0.0.1:42000"
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	resp := w.Result()

	checks := map[string]string{
		"X-Frame-Options":         "DENY",
		"X-Content-Type-Options":  "nosniff",
		"Referrer-Policy":         "strict-origin-when-cross-origin",
		"Content-Security-Policy": "script-src 'self'",
	}
	for h, wantContains := range checks {
		got := resp.Header.Get(h)
		if !strings.Contains(got, wantContains) {
			t.Errorf("header %s = %q, expected to contain %q", h, got, wantContains)
		}
	}
	// HSTS NE DOIT PAS être présent en HTTP plain.
	if resp.Header.Get("Strict-Transport-Security") != "" {
		t.Errorf("HSTS must not be set on plain HTTP")
	}
}

func TestSecurityHeaders_HSTSOnTLSForwarded(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	req.Header.Set("X-Forwarded-Proto", "https")
	req.RemoteAddr = "10.0.0.1:42000"
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Result().Header.Get("Strict-Transport-Security") == "" {
		t.Errorf("HSTS must be set when X-Forwarded-Proto=https")
	}
}

func TestCookieSecure_Modes(t *testing.T) {
	cases := []struct {
		name           string
		mode           string
		xForwardProto  string
		wantSecure     bool
		wantHSTSHeader bool
	}{
		{"off-plain", "off", "", false, false},
		{"on-plain", "on", "", true, false},
		{"auto-plain", "auto", "", false, false},
		{"auto-forwarded-https", "auto", "https", true, true},
		{"off-forwarded-https", "off", "https", false, true}, // HSTS toujours sur https
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv, _ := newTestServer(t, func(c *Config) { c.CookieSecure = tc.mode })
			// Force un succès login → setSessionCookie posé.
			secret := "JBSWY3DPEHPK3PXP"
			seedUser(t, srv, "u@e.fr", "GoodPass123", secret)
			resp := loginPost(srv, "u@e.fr", "GoodPass123")
			mfaCookie := pickCookie(resp.Cookies(), mfaChallengeCookie)
			if mfaCookie == nil {
				t.Fatalf("no mfa cookie")
			}
			code, _ := totp.GenerateCode(secret, time.Now())

			form := url.Values{}
			form.Set("method", "totp")
			form.Set("code", code)
			req := httptest.NewRequest(http.MethodPost, "/login/2fa", strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.AddCookie(mfaCookie)
			req.RemoteAddr = "10.0.0.1:42000"
			if tc.xForwardProto != "" {
				req.Header.Set("X-Forwarded-Proto", tc.xForwardProto)
			}
			w := httptest.NewRecorder()
			srv.ServeHTTP(w, req)
			final := w.Result()
			sess := pickCookie(final.Cookies(), sessionCookieName)
			if sess == nil {
				body, _ := io.ReadAll(final.Body)
				t.Fatalf("no session cookie after 2FA; status=%d body=%s", final.StatusCode, body)
			}
			if sess.Secure != tc.wantSecure {
				t.Errorf("session.Secure=%v want %v", sess.Secure, tc.wantSecure)
			}
			hasHSTS := final.Header.Get("Strict-Transport-Security") != ""
			if hasHSTS != tc.wantHSTSHeader {
				t.Errorf("HSTS=%v want %v", hasHSTS, tc.wantHSTSHeader)
			}
		})
	}
}

func TestRateLimit_LoginPOST(t *testing.T) {
	srv, _ := newTestServer(t, func(c *Config) {
		c.LoginRPM = 60  // 1/s en régime permanent
		c.LoginBurst = 3 // 3 d'avance
	})
	// Pas besoin de seed user — la limite frappe avant la résolution.

	var statuses []int
	for i := 0; i < 8; i++ {
		resp := loginPost(srv, "x@y.fr", "wrong")
		statuses = append(statuses, resp.StatusCode)
		resp.Body.Close()
	}
	// Les 3 premiers passent (200 = re-render), les suivants tombent en 429.
	if statuses[0] == http.StatusTooManyRequests || statuses[1] == http.StatusTooManyRequests || statuses[2] == http.StatusTooManyRequests {
		t.Errorf("burst[0..2] doit passer, got %v", statuses[:3])
	}
	if statuses[7] != http.StatusTooManyRequests {
		t.Errorf("dernier doit être 429, got %d (full=%v)", statuses[7], statuses)
	}
}

func TestRateLimit_GETUnaffected(t *testing.T) {
	srv, _ := newTestServer(t, func(c *Config) {
		c.LoginRPM = 60
		c.LoginBurst = 1
	})
	// 10 GET /login doivent tous passer (rate-limit seulement POST).
	for i := 0; i < 10; i++ {
		req := httptest.NewRequest(http.MethodGet, "/login", nil)
		req.RemoteAddr = "10.0.0.1:42000"
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("GET /login #%d status=%d", i, w.Code)
		}
	}
}

func TestRateLimit_PerIPIsolation(t *testing.T) {
	srv, _ := newTestServer(t, func(c *Config) {
		c.LoginRPM = 60
		c.LoginBurst = 2
	})
	// IP A : épuise son quota.
	for i := 0; i < 5; i++ {
		req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader("email=x&password=y"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.RemoteAddr = "10.0.0.1:42000"
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
	}
	// IP B : doit encore avoir son burst entier.
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader("email=x&password=y"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.RemoteAddr = "10.0.0.2:42000"
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code == http.StatusTooManyRequests {
		t.Errorf("IP B should not be rate-limited (separate bucket): got %d", w.Code)
	}
}

func TestLogout_ClearsSession(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	secret := "JBSWY3DPEHPK3PXP"
	seedUser(t, srv, "out@e.fr", "GoodPass123", secret)
	resp := loginPost(srv, "out@e.fr", "GoodPass123")
	mfaCookie := pickCookie(resp.Cookies(), mfaChallengeCookie)
	code, _ := totp.GenerateCode(secret, time.Now())
	resp2 := submit2FA(srv, mfaCookie, "totp", code)
	sess := pickCookie(resp2.Cookies(), sessionCookieName)
	if sess == nil {
		t.Fatalf("no session after 2FA")
	}

	req := httptest.NewRequest(http.MethodPost, "/logout", nil)
	req.AddCookie(sess)
	req.RemoteAddr = "10.0.0.1:42000"
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	out := w.Result()
	if out.StatusCode != http.StatusSeeOther {
		t.Fatalf("logout status=%d", out.StatusCode)
	}
	// Plusieurs Set-Cookie peuvent être posés (loadSession glisse la session
	// avant que le handler logout l'efface). C'est le DERNIER qui prime côté
	// navigateur — on vérifie qu'au moins une Set-Cookie d'effacement existe.
	cleared := lastCookie(out.Cookies(), sessionCookieName)
	if cleared == nil || cleared.MaxAge >= 0 {
		t.Errorf("session cookie not cleared: %+v (all cookies: %+v)", cleared, out.Cookies())
	}
	// Côté serveur, la session doit être supprimée.
	if _, err := srv.sessions.Get(sess.Value); err == nil {
		t.Errorf("session still present server-side after logout")
	}
}

// helpers

func pickCookie(cs []*http.Cookie, name string) *http.Cookie {
	for _, c := range cs {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func lastCookie(cs []*http.Cookie, name string) *http.Cookie {
	var found *http.Cookie
	for _, c := range cs {
		if c.Name == name {
			found = c
		}
	}
	return found
}

func submit2FA(srv *Server, mfaCookie *http.Cookie, method, code string) *http.Response {
	form := url.Values{}
	form.Set("method", method)
	form.Set("code", code)
	req := httptest.NewRequest(http.MethodPost, "/login/2fa", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(mfaCookie)
	req.RemoteAddr = "10.0.0.1:42000"
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	return w.Result()
}
