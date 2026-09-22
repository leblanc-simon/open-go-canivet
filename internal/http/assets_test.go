package http

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
)

var (
	assetHrefRe = regexp.MustCompile(`href="(/static/css/app\.css\?v=[0-9a-f]{8})"`)
	assetSrcRe  = regexp.MustCompile(`src="(/static/js/report\.js\?v=[0-9a-f]{8})"`)
)

func TestAssets_URLVersionnee(t *testing.T) {
	srv, _ := newTestServer(t, nil)

	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d", w.Code)
	}
	m := assetHrefRe.FindStringSubmatch(w.Body.String())
	if m == nil {
		t.Fatalf("pas de feuille de style versionnée dans la page: %s", w.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, m[1], nil)
	w = httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("asset status=%d", w.Code)
	}
	if got := w.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Errorf("Cache-Control = %q", got)
	}
}

// Sans paramètre ?v=, l'asset ne doit pas être mis en cache indéfiniment.
func TestAssets_SansVersionPasDeCacheLong(t *testing.T) {
	srv, _ := newTestServer(t, nil)

	req := httptest.NewRequest(http.MethodGet, "/static/css/app.css", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d", w.Code)
	}
	if got := w.Header().Get("Cache-Control"); got != "" {
		t.Errorf("Cache-Control = %q, want vide", got)
	}
}

func TestAssets_ScriptsVersionnes(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	sess := adminSession(t, srv)
	seedEvent(t, srv, "ev1")

	req := httptest.NewRequest(http.MethodGet, "/events/ev1/report", nil)
	req.AddCookie(sess)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d", w.Code)
	}
	m := assetSrcRe.FindStringSubmatch(w.Body.String())
	if m == nil {
		t.Fatalf("pas de script versionné dans la page")
	}

	req = httptest.NewRequest(http.MethodGet, m[1], nil)
	w = httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("asset status=%d", w.Code)
	}
	if got := w.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Errorf("Cache-Control = %q", got)
	}
}
