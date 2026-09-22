package http

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func seedRace(t *testing.T, srv *Server, eventID, code, label, startTime string, position int) {
	t.Helper()
	var start any
	if startTime != "" {
		start = startTime
	}
	if _, err := srv.db.Exec(
		`INSERT INTO race_schedules (event_id, race_code, race_label, race_label_full, start_time, position)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		eventID, code, label, label, start, position,
	); err != nil {
		t.Fatalf("seed race: %v", err)
	}
}

func raceStartTime(t *testing.T, srv *Server, eventID, code string) string {
	t.Helper()
	var start sql.NullString
	if err := srv.db.QueryRow(
		`SELECT start_time FROM race_schedules WHERE event_id = ? AND race_code = ?`,
		eventID, code,
	).Scan(&start); err != nil {
		t.Fatalf("lecture horaire %s: %v", code, err)
	}
	return start.String
}

func postSchedule(t *testing.T, srv *Server, sess *http.Cookie, eventID string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/events/"+eventID+"/races", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.RemoteAddr = "10.0.0.1:42000"
	req.AddCookie(sess)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	return w
}

func TestSchedule_BulkUpdate(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	sess := adminSession(t, srv)
	seedEvent(t, srv, "ev1")
	seedRace(t, srv, "ev1", "canicross-court", "Canicross court", "", 1)
	seedRace(t, srv, "ev1", "canivtt", "Cani VTT", "09:00", 2)
	seedRace(t, srv, "ev1", "canimarche", "Canimarche", "10:00", 3)

	form := url.Values{
		"race_code":  {"canicross-court", "canivtt", "canimarche"},
		"start_time": {"08:30", "09:15", ""},
	}
	w := postSchedule(t, srv, sess, "ev1", form)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if loc := w.Header().Get("Location"); !strings.Contains(loc, "flash=") {
		t.Errorf("redirection sans flash: %s", loc)
	}
	if got := raceStartTime(t, srv, "ev1", "canicross-court"); got != "08:30" {
		t.Errorf("canicross-court = %q, want 08:30", got)
	}
	if got := raceStartTime(t, srv, "ev1", "canivtt"); got != "09:15" {
		t.Errorf("canivtt = %q, want 09:15", got)
	}
	if got := raceStartTime(t, srv, "ev1", "canimarche"); got != "" {
		t.Errorf("canimarche = %q, want vide", got)
	}
}

func TestSchedule_BulkUpdateOnlyUneCourse(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	sess := adminSession(t, srv)
	seedEvent(t, srv, "ev1")
	seedRace(t, srv, "ev1", "canicross-court", "Canicross court", "08:00", 1)
	seedRace(t, srv, "ev1", "canivtt", "Cani VTT", "09:00", 2)

	form := url.Values{
		"race_code":  {"canicross-court", "canivtt"},
		"start_time": {"08:30", "09:30"},
		"only":       {"canivtt"},
	}
	if w := postSchedule(t, srv, sess, "ev1", form); w.Code != http.StatusSeeOther {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if got := raceStartTime(t, srv, "ev1", "canicross-court"); got != "08:00" {
		t.Errorf("canicross-court modifié à %q alors que only=canivtt", got)
	}
	if got := raceStartTime(t, srv, "ev1", "canivtt"); got != "09:30" {
		t.Errorf("canivtt = %q, want 09:30", got)
	}
}

// Une seule valeur invalide doit tout rejeter, sans écriture partielle.
func TestSchedule_BulkUpdateHoraireInvalide(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	sess := adminSession(t, srv)
	seedEvent(t, srv, "ev1")
	seedRace(t, srv, "ev1", "canicross-court", "Canicross court", "08:00", 1)
	seedRace(t, srv, "ev1", "canivtt", "Cani VTT", "09:00", 2)

	form := url.Values{
		"race_code":  {"canicross-court", "canivtt"},
		"start_time": {"08:30", "25:99"},
	}
	w := postSchedule(t, srv, sess, "ev1", form)
	if loc := w.Header().Get("Location"); !strings.Contains(loc, "error=") {
		t.Fatalf("pas de redirection d'erreur: %s", loc)
	}
	if got := raceStartTime(t, srv, "ev1", "canicross-court"); got != "08:00" {
		t.Errorf("écriture partielle: canicross-court = %q", got)
	}
}

func TestSchedule_BulkUpdateRequiertAuth(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	seedEvent(t, srv, "ev1")
	seedRace(t, srv, "ev1", "canivtt", "Cani VTT", "09:00", 1)

	form := url.Values{"race_code": {"canivtt"}, "start_time": {"07:00"}}
	req := httptest.NewRequest(http.MethodPost, "/events/ev1/races", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.RemoteAddr = "10.0.0.1:42000"
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if got := raceStartTime(t, srv, "ev1", "canivtt"); got != "09:00" {
		t.Fatalf("horaire modifié sans session: %q", got)
	}
}
