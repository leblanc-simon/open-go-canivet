package xlsxparser

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"testing"

	"github.com/sleblanc/open-go-canivet/internal/db"
)

// Fixture réelle : export XLS de la plateforme d'inscription ("départ et affichage").
// Cf. specs/analyse.md §14 étape 2 — livrable attendu : "258 inscriptions".
// Le fichier contient des slots de dossards pré-alloués sans coureur nommé.
const fixtureXLS = "../../testdata/canicross-darleux.xls"

const (
	fixtureTotalRows = 258
	fixtureCanicourt = 68
	fixtureLongF     = 50
	fixtureLongH     = 49
	fixtureVTT       = 42
	fixtureCadet     = 14
	fixtureMarche    = 11
	fixturePedicycle = 10
	fixtureMinime    = 8
	fixtureBenjamin  = 6
)

func loadFixture(t *testing.T) []byte {
	t.Helper()
	abs, _ := filepath.Abs(fixtureXLS)
	data, err := os.ReadFile(fixtureXLS)
	if err != nil {
		if os.IsNotExist(err) {
			t.Skipf("fixture absente: %s", abs)
		}
		t.Fatalf("read fixture: %v", err)
	}
	return data
}

func TestParseXLS_RealFixture_Counts(t *testing.T) {
	parsed, err := Parse(loadFixture(t))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if got := len(parsed.Inscriptions); got != fixtureTotalRows {
		t.Errorf("inscriptions: got %d, want %d", got, fixtureTotalRows)
	}

	wantCourses := []string{
		"canicourt", "canicross_benjamin", "canicross_cadet",
		"canicross_long_f", "canicross_long_h", "canicross_minime",
		"canimarche", "canipedicycle", "canivtt",
	}
	gotCodes := make([]string, 0, len(parsed.Courses))
	for _, c := range parsed.Courses {
		gotCodes = append(gotCodes, c.Code)
	}
	sort.Strings(gotCodes)
	if !equalStrings(gotCodes, wantCourses) {
		t.Errorf("courses: got %v, want %v", gotCodes, wantCourses)
	}

	byCourse := map[string]int{}
	for _, in := range parsed.Inscriptions {
		byCourse[in.CourseCode]++
	}
	expect := map[string]int{
		"canicourt":          fixtureCanicourt,
		"canicross_long_f":   fixtureLongF,
		"canicross_long_h":   fixtureLongH,
		"canivtt":            fixtureVTT,
		"canicross_cadet":    fixtureCadet,
		"canimarche":         fixtureMarche,
		"canipedicycle":      fixturePedicycle,
		"canicross_minime":   fixtureMinime,
		"canicross_benjamin": fixtureBenjamin,
	}
	for code, want := range expect {
		if got := byCourse[code]; got != want {
			t.Errorf("course %q: got %d lignes, want %d", code, got, want)
		}
	}
	if got := byCourse[""]; got != 0 {
		t.Errorf("course vide: got %d lignes, want 0 (toutes les inscriptions doivent avoir une course)", got)
	}
}

func TestParseXLS_RealFixture_Invariants(t *testing.T) {
	parsed, err := Parse(loadFixture(t))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	slugRe := regexp.MustCompile(`^[a-z0-9_]+$`)
	for i, in := range parsed.Inscriptions {
		if in.Dossard <= 0 {
			t.Errorf("ligne %d: dossard non positif = %d", i, in.Dossard)
		}
		if in.CourseCode != "" && !slugRe.MatchString(in.CourseCode) {
			t.Errorf("ligne %d (dossard %d): course_code %q non slug", i, in.Dossard, in.CourseCode)
		}
		if in.ChienPuceNormalisee != "" && !puceValidRe.MatchString(in.ChienPuceNormalisee) {
			t.Errorf("ligne %d (dossard %d): puce normalisée invalide %q", i, in.Dossard, in.ChienPuceNormalisee)
		}
		if in.Regle < 0 || in.Regle > 1 {
			t.Errorf("ligne %d: regle hors {0,1} = %d", i, in.Regle)
		}
		if in.LicenceValidee < 0 || in.LicenceValidee > 1 {
			t.Errorf("ligne %d: licence_validee hors {0,1}", i)
		}
		if in.CertificatMedicalValide < 0 || in.CertificatMedicalValide > 1 {
			t.Errorf("ligne %d: certificat_medical_valide hors {0,1}", i)
		}
	}

	// Cohérence courses ↔ inscriptions.
	courseFromItems := map[string]bool{}
	for _, in := range parsed.Inscriptions {
		if in.CourseCode != "" {
			courseFromItems[in.CourseCode] = true
		}
	}
	for _, c := range parsed.Courses {
		if !courseFromItems[c.Code] {
			t.Errorf("course %q extraite mais absente des inscriptions", c.Code)
		}
	}
}

func TestParseXLS_RealFixture_PuceStats(t *testing.T) {
	parsed, err := Parse(loadFixture(t))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	var valid, invalid, empty int
	for _, in := range parsed.Inscriptions {
		switch {
		case in.ChienPuceNormalisee != "":
			valid++
		case in.ChienPuce != "":
			invalid++
		default:
			empty++
		}
	}
	t.Logf("puces: %d valides · %d invalides (à remonter par check #4) · %d vides", valid, invalid, empty)

	if valid+invalid+empty != len(parsed.Inscriptions) {
		t.Errorf("somme %d != total %d", valid+invalid+empty, len(parsed.Inscriptions))
	}
	if valid < 30 {
		t.Errorf("puces valides = %d, want ≥ 30 (régression)", valid)
	}
}

func TestParseXLS_RealFixture_KnownRows(t *testing.T) {
	parsed, err := Parse(loadFixture(t))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	byDossard := map[int]ParsedInscription{}
	for _, in := range parsed.Inscriptions {
		// Si un dossard est présent plusieurs fois (ex. re-attribution entre courses),
		// on conserve la première occurrence — les dossards "nommés" apparaissent
		// avant les slots vides dans la fixture.
		if _, ok := byDossard[in.Dossard]; !ok {
			byDossard[in.Dossard] = in
		}
	}

	// Dossard 43 — première ligne nommée du fichier, puce déjà au format canonique.
	if in, ok := byDossard[43]; !ok {
		t.Fatal("dossard 43 absent")
	} else {
		if in.Nom != "Guedouar" || in.Prenom != "Sylvaine" {
			t.Errorf("dossard 43 nom/prenom = %q/%q", in.Nom, in.Prenom)
		}
		if in.CourseCode != "canipedicycle" {
			t.Errorf("dossard 43 course = %q, want 'canipedicycle'", in.CourseCode)
		}
		if in.ChienPuceNormalisee != "250269610003772" {
			t.Errorf("dossard 43 puce_norm = %q", in.ChienPuceNormalisee)
		}
		if in.ChienDateNaissance != "2021-06-30" {
			t.Errorf("dossard 43 chien_dob = %q", in.ChienDateNaissance)
		}
		if in.Federation != "FFSLC" {
			t.Errorf("dossard 43 fédération = %q", in.Federation)
		}
		if in.Pays != "France" {
			t.Errorf("dossard 43 pays = %q (titre-case attendu)", in.Pays)
		}
	}

	// Dossard 46 — puce avec suffixe pays "CHE" : normalisation obligatoire.
	if in, ok := byDossard[46]; !ok {
		t.Fatal("dossard 46 absent")
	} else {
		if in.ChienPuce != "756098100771592 CHE" {
			t.Errorf("dossard 46 puce brute = %q (la valeur d'origine doit être conservée)", in.ChienPuce)
		}
		if in.ChienPuceNormalisee != "756098100771592" {
			t.Errorf("dossard 46 puce_norm = %q, want '756098100771592'", in.ChienPuceNormalisee)
		}
	}
}

func TestMerge_RealFixture_EndToEnd(t *testing.T) {
	data := loadFixture(t)

	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	if _, err := conn.Exec(`INSERT INTO events (id, public_token, name, event_date) VALUES ('ev', 'tok', 'Arleux', '2026-04-19')`); err != nil {
		t.Fatalf("seed event: %v", err)
	}

	parsed, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	res, err := Merge(conn, "ev", parsed)
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	if res.Inserted != fixtureTotalRows || res.Updated != 0 || res.SoftDeleted != 0 {
		t.Errorf("merge v1 = %+v", res)
	}
	if res.CoursesAdded != 9 {
		t.Errorf("courses added = %d, want 9", res.CoursesAdded)
	}

	// L'utilisateur saisit un horaire.
	if _, err := conn.Exec(`UPDATE race_schedules SET start_time='09:00' WHERE event_id='ev' AND race_code='canicourt'`); err != nil {
		t.Fatalf("set start_time: %v", err)
	}

	// Ré-import idempotent : aucun soft-delete, tout en update, horaire préservé.
	res2, err := Merge(conn, "ev", parsed)
	if err != nil {
		t.Fatalf("Merge v2: %v", err)
	}
	if res2.Inserted != 0 || res2.Updated != fixtureTotalRows || res2.SoftDeleted != 0 || res2.CoursesAdded != 0 {
		t.Errorf("merge v2 = %+v", res2)
	}

	var start *string
	if err := conn.QueryRow(`SELECT start_time FROM race_schedules WHERE event_id='ev' AND race_code='canicourt'`).Scan(&start); err != nil {
		t.Fatal(err)
	}
	if start == nil || *start != "09:00" {
		t.Errorf("start_time après ré-import = %v, want '09:00'", start)
	}

	var active int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM inscriptions WHERE event_id='ev' AND is_removed=0`).Scan(&active); err != nil {
		t.Fatal(err)
	}
	if active != fixtureTotalRows {
		t.Errorf("inscriptions actives = %d, want %d", active, fixtureTotalRows)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
