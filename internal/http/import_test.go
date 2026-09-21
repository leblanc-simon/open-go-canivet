package http

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/xuri/excelize/v2"

	"github.com/sleblanc/open-go-canivet/internal/xlsxparser"
)

// headerSlimHTTP reproduit l'export allégé : la date de naissance humaine et
// les coordonnées postales manquent, tout glisse après la colonne F.
var headerSlimHTTP = []string{
	"Dossard", "Puce", "Nom de famille", "Prénom", "Genre", "Course",
	"Catégorie", "Catégorie handisport",
	"#1 Chien - nom", "#1 Chien - race", "#1 Chien - puce",
	"#1 Chien - Date de naissance", "#1 Chien - Sexe",
	"Club", "Région", "Réglé", "Montant",
	"Licence validée", "Certificat médical validé", "Vaccins validés",
	"Fédération", "Licence",
	"Email", "Accompagnateur", "Date d'inscription",
}

func slimXLSX(t *testing.T, rows [][]any) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()

	sheet := "Inscriptions"
	idx, err := f.NewSheet(sheet)
	if err != nil {
		t.Fatal(err)
	}
	f.SetActiveSheet(idx)
	_ = f.DeleteSheet("Sheet1")

	for i, v := range headerSlimHTTP {
		cell, _ := excelize.CoordinatesToCellName(i+1, 2)
		_ = f.SetCellValue(sheet, cell, v)
	}
	for i, row := range rows {
		for j, v := range row {
			cell, _ := excelize.CoordinatesToCellName(j+1, 3+i)
			_ = f.SetCellValue(sheet, cell, v)
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func slimHTTPRow(dossard any, nom, prenom, course, licence string) []any {
	return []any{
		dossard, "", nom, prenom, "Femme", course,
		"CFS", "",
		"Rex", "Labrador", "756098100771592",
		"03/06/2015", "Mâle",
		"Canivet CC", "59", "X", 25.0,
		"X", "X", "X",
		"FFSLC", licence,
		"contact@example.fr", "", "2026-04-10T14:30:00Z",
	}
}

// adminSession ouvre une session admin complète (MDP + TOTP).
func adminSession(t *testing.T, srv *Server) *http.Cookie {
	t.Helper()
	secret := "JBSWY3DPEHPK3PXP"
	seedUser(t, srv, "admin@example.fr", "GoodPass123", secret)
	resp := loginPost(srv, "admin@example.fr", "GoodPass123")
	mfaCookie := pickCookie(resp.Cookies(), mfaChallengeCookie)
	code, _ := totp.GenerateCode(secret, time.Now())
	resp2 := submit2FA(srv, mfaCookie, "totp", code)
	sess := pickCookie(resp2.Cookies(), sessionCookieName)
	if sess == nil {
		t.Fatal("pas de session après 2FA")
	}
	return sess
}

func uploadRequest(t *testing.T, path string, data []byte, fields map[string]string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "inscriptions.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	mw.Close()

	req := httptest.NewRequest(http.MethodPost, path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.RemoteAddr = "10.0.0.1:42000"
	return req
}

func seedEvent(t *testing.T, srv *Server, id string) {
	t.Helper()
	if _, err := srv.db.Exec(
		`INSERT INTO events (id, public_token, name, event_date) VALUES (?, ?, 'Bully', '2026-09-27')`,
		id, "tok-"+id,
	); err != nil {
		t.Fatalf("seed event: %v", err)
	}
}

func TestImportInspect_SlimHeader(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	sess := adminSession(t, srv)
	seedEvent(t, srv, "ev1")

	data := slimXLSX(t, [][]any{
		slimHTTPRow("", "Dupont", "Marie", "Canicross court: Canicourt", "C001234"),
		slimHTTPRow(12, "Martin", "Jean", "CaniVTT: Cani VTT", "C005678"),
	})

	req := uploadRequest(t, "/events/ev1/import/inspect", data, nil)
	req.AddCookie(sess)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var ins xlsxparser.Inspection
	if err := json.Unmarshal(w.Body.Bytes(), &ins); err != nil {
		t.Fatalf("json: %v — %s", err, w.Body.String())
	}
	if ins.MappingSource != xlsxparser.SourceHeader {
		t.Errorf("source = %q", ins.MappingSource)
	}
	if ins.DataRows != 2 || ins.WithoutDossard != 1 {
		t.Errorf("lignes=%d sans dossard=%d", ins.DataRows, ins.WithoutDossard)
	}
	if got := ins.Mapping["chien_puce"]; got != 10 {
		t.Errorf("chien_puce mappé en %d, want 10", got)
	}
	if _, present := ins.Mapping["date_naissance"]; present {
		t.Error("date_naissance ne devrait pas être mappée (colonne absente)")
	}
	if len(ins.Fields) == 0 || len(ins.Preview) != 2 {
		t.Errorf("fields=%d preview=%d", len(ins.Fields), len(ins.Preview))
	}
}

func TestImportInspect_RequiertAuth(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	seedEvent(t, srv, "ev1")

	req := uploadRequest(t, "/events/ev1/import/inspect", slimXLSX(t, nil), nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code == http.StatusOK {
		t.Fatalf("inspect accessible sans session (status=%d)", w.Code)
	}
}

func TestImport_SansDossardRefuseParDefaut(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	sess := adminSession(t, srv)
	seedEvent(t, srv, "ev1")

	data := slimXLSX(t, [][]any{
		slimHTTPRow("", "Dupont", "Marie", "Canicross court: Canicourt", "C001234"),
	})
	req := uploadRequest(t, "/api/events/ev1/import", data, nil)
	req.AddCookie(sess)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var payload map[string]string
	_ = json.Unmarshal(w.Body.Bytes(), &payload)
	if payload["error"] == "" {
		t.Errorf("pas de message d'erreur: %s", w.Body.String())
	}
}

func TestImport_DossardsProvisoiresStables(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	sess := adminSession(t, srv)
	seedEvent(t, srv, "ev1")

	rows := [][]any{
		slimHTTPRow("", "Dupont", "Marie", "Canicross court: Canicourt", "C001234"),
		slimHTTPRow("", "Martin", "Jean", "CaniVTT: Cani VTT", "C005678"),
	}
	data := slimXLSX(t, rows)

	doImport := func() ImportResult {
		t.Helper()
		req := uploadRequest(t, "/api/events/ev1/import", data, map[string]string{"temp_dossards": "1"})
		req.AddCookie(sess)
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		var res ImportResult
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
			t.Fatalf("json: %v — %s", err, w.Body.String())
		}
		return res
	}

	first := doImport()
	if first.Total != 2 || first.Inserted != 2 {
		t.Fatalf("premier import: %+v", first)
	}
	if first.TempAssigned != 2 || first.TempReused != 0 {
		t.Fatalf("attribution: assigned=%d reused=%d", first.TempAssigned, first.TempReused)
	}

	items, err := srv.inscriptions.ListByEvent("ev1", false)
	if err != nil {
		t.Fatal(err)
	}
	before := map[string]int{}
	for _, in := range items {
		if in.DossardTemporaire != 1 {
			t.Errorf("%s non marqué provisoire", in.Nom)
		}
		before[in.Nom] = in.Dossard
	}

	// Ré-import : aucune insertion, aucun soft-delete, mêmes numéros.
	second := doImport()
	if second.Inserted != 0 || second.Updated != 2 || second.SoftDeleted != 0 {
		t.Fatalf("second import: %+v", second)
	}
	if second.TempAssigned != 0 || second.TempReused != 2 {
		t.Fatalf("réattribution: assigned=%d reused=%d", second.TempAssigned, second.TempReused)
	}
	items2, err := srv.inscriptions.ListByEvent("ev1", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range items2 {
		if before[in.Nom] != in.Dossard {
			t.Errorf("%s: dossard %d → %d", in.Nom, before[in.Nom], in.Dossard)
		}
	}
}

func TestImport_MappingManuel(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	sess := adminSession(t, srv)
	seedEvent(t, srv, "ev1")

	data := slimXLSX(t, [][]any{
		slimHTTPRow(5, "Dupont", "Marie", "Canicross court: Canicourt", "C001234"),
	})
	// Le mapping force l'ignorance du club et affecte la colonne Région au club.
	mapping := `{"dossard":0,"nom":2,"prenom":3,"course":5,"club":14,"chien_puce":10}`
	req := uploadRequest(t, "/api/events/ev1/import", data, map[string]string{"mapping": mapping})
	req.AddCookie(sess)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var res ImportResult
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.MappingSource != xlsxparser.SourceManual {
		t.Errorf("source = %q", res.MappingSource)
	}

	in, err := srv.inscriptions.GetByDossard("ev1", 5)
	if err != nil {
		t.Fatal(err)
	}
	if in.Club != "59" {
		t.Errorf("club = %q, want \"59\" (colonne Région forcée)", in.Club)
	}
	if in.Federation != "" || in.Email != "" {
		t.Errorf("champs non mappés renseignés: fédé=%q email=%q", in.Federation, in.Email)
	}
	if in.ChienPuceNormalisee != "756098100771592" {
		t.Errorf("puce = %q", in.ChienPuceNormalisee)
	}
}

func TestImport_MappingIncompletRejete(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	sess := adminSession(t, srv)
	seedEvent(t, srv, "ev1")

	data := slimXLSX(t, [][]any{slimHTTPRow(5, "Dupont", "Marie", "Canicross court: Canicourt", "C001234")})
	req := uploadRequest(t, "/api/events/ev1/import", data, map[string]string{"mapping": `{"nom":2}`})
	req.AddCookie(sess)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestTempDossardsReset(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	sess := adminSession(t, srv)
	seedEvent(t, srv, "ev1")

	data := slimXLSX(t, [][]any{slimHTTPRow("", "Dupont", "Marie", "Canicross court: Canicourt", "C001234")})
	req := uploadRequest(t, "/api/events/ev1/import", data, map[string]string{"temp_dossards": "1"})
	req.AddCookie(sess)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("import: status=%d body=%s", w.Code, w.Body.String())
	}

	req2 := httptest.NewRequest(http.MethodPost, "/events/ev1/temp-dossards/reset", nil)
	req2.AddCookie(sess)
	req2.RemoteAddr = "10.0.0.1:42000"
	w2 := httptest.NewRecorder()
	srv.ServeHTTP(w2, req2)
	if w2.Code != http.StatusSeeOther {
		t.Fatalf("reset: status=%d", w2.Code)
	}

	var n int
	if err := srv.db.QueryRow(`SELECT COUNT(*) FROM temp_dossards WHERE event_id = 'ev1'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("%d attributions restantes", n)
	}
}

func TestEventImportPage_Rendu(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	sess := adminSession(t, srv)
	seedEvent(t, srv, "ev1")

	data := slimXLSX(t, [][]any{slimHTTPRow("", "Dupont", "Marie", "Canicross court: Canicourt", "C001234")})
	imp := uploadRequest(t, "/api/events/ev1/import", data, map[string]string{"temp_dossards": "1"})
	imp.AddCookie(sess)
	srv.ServeHTTP(httptest.NewRecorder(), imp)

	req := httptest.NewRequest(http.MethodGet, "/events/ev1", nil)
	req.AddCookie(sess)
	req.RemoteAddr = "10.0.0.1:42000"
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status=%d", w.Code)
	}
	body := w.Body.String()
	for _, want := range []string{
		"import-mapping-zone",
		"temp_dossards",
		"/events/ev1/import/inspect",
		"/static/js/event_import.js",
		"Dossards provisoires",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page d'import sans %q", want)
		}
	}
}

// Parcours complet : import sans dossards, cases cochées sur le rapport, puis
// ré-import du fichier définitif avec rattachement — les états doivent suivre.
func TestImport_RattachementConserveLesEtats(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	sess := adminSession(t, srv)
	seedEvent(t, srv, "ev1")

	provisoire := slimXLSX(t, [][]any{
		slimHTTPRow("", "Dupont", "Marie", "Canicross court: Canicourt", "C001234"),
		slimHTTPRow("", "Martin", "Jean", "CaniVTT: Cani VTT", "C005678"),
	})
	req := uploadRequest(t, "/api/events/ev1/import", provisoire, map[string]string{"temp_dossards": "1"})
	req.AddCookie(sess)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("import provisoire: %d %s", w.Code, w.Body.String())
	}

	items, err := srv.inscriptions.ListByEvent("ev1", false)
	if err != nil {
		t.Fatal(err)
	}
	provByNom := map[string]int{}
	for _, in := range items {
		provByNom[in.Nom] = in.Dossard
	}
	if _, err := srv.db.Exec(`INSERT INTO report_item_states (event_id, check_type, item_key, checked, comment)
		VALUES ('ev1', 'old_dogs', ?, 1, 'carnet vérifié')`, fmt.Sprint(provByNom["Dupont"])); err != nil {
		t.Fatal(err)
	}

	// Le fichier définitif : mêmes participants, vrais dossards.
	definitif := slimXLSX(t, [][]any{
		slimHTTPRow(41, "Dupont", "Marie", "Canicross court: Canicourt", "C001234"),
		slimHTTPRow(42, "Martin", "Jean", "CaniVTT: Cani VTT", "C005678"),
	})

	planReq := uploadRequest(t, "/api/events/ev1/import/renumber-plan", definitif, nil)
	planReq.AddCookie(sess)
	pw := httptest.NewRecorder()
	srv.ServeHTTP(pw, planReq)
	if pw.Code != http.StatusOK {
		t.Fatalf("plan: %d %s", pw.Code, pw.Body.String())
	}
	var plan xlsxparser.RenumberPlan
	if err := json.Unmarshal(pw.Body.Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	if len(plan.Pairs) != 2 || plan.Provisory != 2 {
		t.Fatalf("plan = %+v", plan)
	}
	if len(plan.Unmatched) != 0 || len(plan.Conflicts) != 0 || len(plan.Orphans) != 0 {
		t.Errorf("plan avec cas non résolus : %+v", plan)
	}

	pairs, err := json.Marshal(plan.Pairs)
	if err != nil {
		t.Fatal(err)
	}
	impReq := uploadRequest(t, "/api/events/ev1/import", definitif, map[string]string{
		"renumber_pairs": string(pairs),
	})
	impReq.AddCookie(sess)
	iw := httptest.NewRecorder()
	srv.ServeHTTP(iw, impReq)
	if iw.Code != http.StatusOK {
		t.Fatalf("import définitif: %d %s", iw.Code, iw.Body.String())
	}
	var res ImportResult
	if err := json.Unmarshal(iw.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.Renumbered != 2 {
		t.Errorf("renumérotées = %d, want 2", res.Renumbered)
	}
	if res.Inserted != 0 || res.Updated != 2 || res.SoftDeleted != 0 {
		t.Errorf("merge : +%d ~%d soft-%d (attendu 0/2/0)", res.Inserted, res.Updated, res.SoftDeleted)
	}
	if res.StatesMoved != 1 {
		t.Errorf("états déplacés = %d, want 1", res.StatesMoved)
	}

	// L'état suit le nouveau numéro, et l'inscription n'est plus provisoire.
	var comment string
	if err := srv.db.QueryRow(`SELECT COALESCE(comment,'') FROM report_item_states
		WHERE event_id='ev1' AND check_type='old_dogs' AND item_key='41'`).Scan(&comment); err != nil {
		t.Fatalf("état introuvable sous le nouveau dossard : %v", err)
	}
	if comment != "carnet vérifié" {
		t.Errorf("commentaire = %q", comment)
	}
	final, err := srv.inscriptions.GetByDossard("ev1", 41)
	if err != nil {
		t.Fatal(err)
	}
	if final.Nom != "Dupont" || final.DossardTemporaire != 0 {
		t.Errorf("inscription 41 = %+v", final)
	}
	var temp int
	if err := srv.db.QueryRow(`SELECT COUNT(*) FROM inscriptions WHERE event_id='ev1' AND dossard_temporaire=1`).Scan(&temp); err != nil {
		t.Fatal(err)
	}
	if temp != 0 {
		t.Errorf("%d inscriptions encore provisoires", temp)
	}
}

// Sans rattachement, le même ré-import crée des doublons et soft-supprime les
// provisoires : c'est le comportement que l'écran de confirmation évite.
func TestImport_SansRattachementLesProvisoiresPartent(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	sess := adminSession(t, srv)
	seedEvent(t, srv, "ev1")

	provisoire := slimXLSX(t, [][]any{slimHTTPRow("", "Dupont", "Marie", "Canicross court: Canicourt", "C001234")})
	req := uploadRequest(t, "/api/events/ev1/import", provisoire, map[string]string{"temp_dossards": "1"})
	req.AddCookie(sess)
	srv.ServeHTTP(httptest.NewRecorder(), req)

	definitif := slimXLSX(t, [][]any{slimHTTPRow(41, "Dupont", "Marie", "Canicross court: Canicourt", "C001234")})
	req2 := uploadRequest(t, "/api/events/ev1/import", definitif, nil)
	req2.AddCookie(sess)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req2)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d %s", w.Code, w.Body.String())
	}
	var res ImportResult
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.Inserted != 1 || res.SoftDeleted != 1 || res.Renumbered != 0 {
		t.Errorf("attendu +1 / soft-1 / renum 0, obtenu +%d soft-%d renum %d",
			res.Inserted, res.SoftDeleted, res.Renumbered)
	}
}
