package xlsxparser

import (
	"database/sql"
	"testing"

	"github.com/sleblanc/open-go-canivet/internal/db"
)

func newEventDB(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if _, err := conn.Exec(`INSERT INTO events (id, public_token, name, event_date) VALUES ('ev', 'tok', 'Bully', '2026-09-27')`); err != nil {
		t.Fatalf("seed event: %v", err)
	}
	return conn
}

func fileWithoutDossards() *ParsedFile {
	items := []ParsedInscription{
		{Nom: "Dupont", Prenom: "Marie", Licence: "C001234", CourseCode: "canicourt", ChienPuceNormalisee: "756098100771592"},
		{Nom: "Dupont", Prenom: "Marie", Licence: "C001234", CourseCode: "canivtt", ChienPuceNormalisee: "756098100771592"},
		{Nom: "Martin", Prenom: "Jean", CourseCode: "canicourt", ChienNom: "Medor"},
	}
	return &ParsedFile{Inscriptions: items, Courses: buildCourses(items)}
}

func TestAssignTempDossards_StableAcrossImports(t *testing.T) {
	conn := newEventDB(t)

	first := fileWithoutDossards()
	res, err := AssignTempDossards(conn, "ev", first)
	if err != nil {
		t.Fatalf("assign: %v", err)
	}
	if res.Assigned != 3 || res.Reused != 0 {
		t.Fatalf("premier import: assigned=%d reused=%d", res.Assigned, res.Reused)
	}
	for _, in := range first.Inscriptions {
		if in.Dossard < DefaultTempDossardStart {
			t.Errorf("dossard %d hors plage provisoire", in.Dossard)
		}
		if !in.DossardTemporaire {
			t.Errorf("%s non marqué provisoire", in.Nom)
		}
	}
	// Une même personne sur deux courses reçoit deux numéros distincts.
	if first.Inscriptions[0].Dossard == first.Inscriptions[1].Dossard {
		t.Error("deux courses de la même personne partagent un dossard")
	}

	// Ré-import du même contenu, dans un ordre différent : mêmes numéros.
	second := fileWithoutDossards()
	second.Inscriptions[0], second.Inscriptions[2] = second.Inscriptions[2], second.Inscriptions[0]
	res2, err := AssignTempDossards(conn, "ev", second)
	if err != nil {
		t.Fatalf("assign 2: %v", err)
	}
	if res2.Assigned != 0 || res2.Reused != 3 {
		t.Fatalf("second import: assigned=%d reused=%d", res2.Assigned, res2.Reused)
	}
	want := map[string]int{}
	for _, in := range first.Inscriptions {
		want[in.Nom+"|"+in.CourseCode] = in.Dossard
	}
	for _, in := range second.Inscriptions {
		if got := want[in.Nom+"|"+in.CourseCode]; got != in.Dossard {
			t.Errorf("%s/%s: dossard %d au lieu de %d", in.Nom, in.CourseCode, in.Dossard, got)
		}
	}
}

func TestAssignTempDossards_NouveauParticipant(t *testing.T) {
	conn := newEventDB(t)

	first := fileWithoutDossards()
	if _, err := AssignTempDossards(conn, "ev", first); err != nil {
		t.Fatalf("assign: %v", err)
	}
	used := map[int]bool{}
	for _, in := range first.Inscriptions {
		used[in.Dossard] = true
	}

	second := fileWithoutDossards()
	second.Inscriptions = append(second.Inscriptions, ParsedInscription{
		Nom: "Leroy", Prenom: "Alice", CourseCode: "canivtt", ChienNom: "Nala",
	})
	res, err := AssignTempDossards(conn, "ev", second)
	if err != nil {
		t.Fatalf("assign 2: %v", err)
	}
	if res.Assigned != 1 || res.Reused != 3 {
		t.Fatalf("assigned=%d reused=%d", res.Assigned, res.Reused)
	}
	newDossard := second.Inscriptions[3].Dossard
	if used[newDossard] {
		t.Errorf("dossard %d réattribué à un autre participant", newDossard)
	}
}

// Les vrais dossards priment : une ligne qui en porte un garde le sien, et la
// numérotation provisoire démarre au-dessus de ceux déjà en base.
func TestAssignTempDossards_CoexistenceAvecVraisDossards(t *testing.T) {
	conn := newEventDB(t)

	mixed := &ParsedFile{Inscriptions: []ParsedInscription{
		{Dossard: 9500, Nom: "Réel", Prenom: "Un", CourseCode: "canicourt"},
		{Nom: "Sans", Prenom: "Numéro", CourseCode: "canicourt"},
	}}
	mixed.Courses = buildCourses(mixed.Inscriptions)
	if _, err := Merge(conn, "ev", &ParsedFile{
		Inscriptions: mixed.Inscriptions[:1],
		Courses:      buildCourses(mixed.Inscriptions[:1]),
	}); err != nil {
		t.Fatalf("merge préalable: %v", err)
	}

	if _, err := AssignTempDossards(conn, "ev", mixed); err != nil {
		t.Fatalf("assign: %v", err)
	}
	if mixed.Inscriptions[0].Dossard != 9500 || mixed.Inscriptions[0].DossardTemporaire {
		t.Errorf("dossard réel modifié: %+v", mixed.Inscriptions[0])
	}
	if got := mixed.Inscriptions[1].Dossard; got <= 9500 {
		t.Errorf("dossard provisoire = %d, attendu > 9500", got)
	}
}

func TestAssignTempDossards_RespecteRegleMetier(t *testing.T) {
	conn := newEventDB(t)
	if _, err := conn.Exec(`UPDATE business_rules SET value = '500' WHERE key = 'temp_dossard_start'`); err != nil {
		t.Fatalf("set rule: %v", err)
	}

	f := fileWithoutDossards()
	if _, err := AssignTempDossards(conn, "ev", f); err != nil {
		t.Fatalf("assign: %v", err)
	}
	if got := f.Inscriptions[0].Dossard; got != 500 {
		t.Errorf("premier dossard = %d, want 500", got)
	}
}

func TestPurgeTempDossards(t *testing.T) {
	conn := newEventDB(t)

	first := fileWithoutDossards()
	if _, err := AssignTempDossards(conn, "ev", first); err != nil {
		t.Fatalf("assign: %v", err)
	}
	if err := PurgeTempDossards(conn, "ev"); err != nil {
		t.Fatalf("purge: %v", err)
	}
	var n int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM temp_dossards WHERE event_id = 'ev'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("%d attributions restantes", n)
	}
}

// Le merge doit conserver le drapeau provisoire pour que l'écran d'import et
// la liste des inscriptions puissent le signaler.
func TestMerge_ConserveDossardTemporaire(t *testing.T) {
	conn := newEventDB(t)

	f := fileWithoutDossards()
	if _, err := AssignTempDossards(conn, "ev", f); err != nil {
		t.Fatalf("assign: %v", err)
	}
	if _, err := Merge(conn, "ev", f); err != nil {
		t.Fatalf("merge: %v", err)
	}
	var n int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM inscriptions WHERE event_id = 'ev' AND dossard_temporaire = 1`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Errorf("%d inscriptions marquées provisoires, want 3", n)
	}
}
