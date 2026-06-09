package checks

import (
	"testing"
	"time"

	"github.com/sleblanc/open-go-canivet/internal/models"
)

// buildContext construit un Context in-memory pour tester un check isolément.
func buildContext(t *testing.T, inscriptions []models.Inscription, races []models.RaceSchedule, opts ...func(*Context)) *Context {
	t.Helper()
	evDate, _ := time.Parse("2006-01-02", "2026-04-19")
	ctx := &Context{
		Event:        &models.Event{ID: "ev", Name: "Test", EventDate: "2026-04-19"},
		EventDate:    evDate,
		Inscriptions: inscriptions,
		Races:        races,
		RaceByCode:   map[string]models.RaceSchedule{},
		Rules: BusinessRules{
			DogMinAgeYears:    10,
			DogMinAgeMonths:   18,
			DogRestMinutes:    30,
			PersonRestMinutes: 60,
			PuceFormatRegex:   `^\d{15}$`,
			FFSLCLoisirPrefix: "L",
		},
		RawRules: map[string]string{},
	}
	for _, r := range races {
		ctx.RaceByCode[r.RaceCode] = r
	}
	for _, opt := range opts {
		opt(ctx)
	}
	return ctx
}

func strPtr(s string) *string { return &s }

func TestCheckOldDogs(t *testing.T) {
	ctx := buildContext(t, []models.Inscription{
		{Dossard: 1, Nom: "A", Prenom: "a", ChienNom: "Rex", ChienDateNaissance: "2015-06-03"},   // 10a 10m → seuil
		{Dossard: 2, Nom: "B", Prenom: "b", ChienNom: "Bella", ChienDateNaissance: "2020-01-01"}, // jeune
		{Dossard: 3, Nom: "C", Prenom: "c", ChienNom: "Old", ChienDateNaissance: "2012-01-01"},   // 14a
		{Dossard: 4, Nom: "D", Prenom: "d", ChienNom: "Snoopy"},                                  // pas de date
	}, nil)
	sections := CheckOldDogs{}.Run(ctx)
	if len(sections) != 1 {
		t.Fatalf("got %d sections", len(sections))
	}
	if got := len(sections[0].Rows); got != 2 {
		t.Fatalf("want 2 old dogs, got %d", got)
	}
	if sections[0].Rows[0].ItemKey != "1" || sections[0].Rows[1].ItemKey != "3" {
		t.Errorf("unexpected dossards: %v / %v", sections[0].Rows[0].ItemKey, sections[0].Rows[1].ItemKey)
	}
	// Âge affiché pour Rex.
	if cells := sections[0].Rows[0].Cells; cells[3] != "10 ans 10 mois" {
		t.Errorf("age label = %q", cells[3])
	}
}

func TestCheckYoungDogs(t *testing.T) {
	// EventDate fixé à 2026-04-19 dans buildContext, seuil 18 mois.
	ctx := buildContext(t, []models.Inscription{
		// Né 2025-08-15 → 8 mois → signalé
		{Dossard: 1, Nom: "A", Prenom: "a", ChienNom: "Pup", ChienDateNaissance: "2025-08-15"},
		// Né 2024-10-19 → 18 mois pile → non signalé
		{Dossard: 2, Nom: "B", Prenom: "b", ChienNom: "Just", ChienDateNaissance: "2024-10-19"},
		// Né 2024-04-19 → 24 mois → non signalé
		{Dossard: 3, Nom: "C", Prenom: "c", ChienNom: "Adult", ChienDateNaissance: "2024-04-19"},
		// Pas de date → ignoré silencieusement
		{Dossard: 4, Nom: "D", Prenom: "d", ChienNom: "Unknown"},
		// Né 2026-01-19 → 3 mois → signalé
		{Dossard: 5, Nom: "E", Prenom: "e", ChienNom: "Tiny", ChienDateNaissance: "2026-01-19"},
	}, nil)
	sections := CheckYoungDogs{}.Run(ctx)
	if len(sections) != 1 {
		t.Fatalf("got %d sections", len(sections))
	}
	if got := len(sections[0].Rows); got != 2 {
		t.Fatalf("want 2 young dogs, got %d", got)
	}
	if sections[0].Rows[0].ItemKey != "1" || sections[0].Rows[1].ItemKey != "5" {
		t.Errorf("unexpected dossards: %v / %v", sections[0].Rows[0].ItemKey, sections[0].Rows[1].ItemKey)
	}
}

func TestCheckCategorizedBreeds(t *testing.T) {
	ctx := buildContext(t, []models.Inscription{
		{Dossard: 1, Nom: "A", Prenom: "a", ChienNom: "A", ChienRace: "American Staffordshire Terrier"},
		{Dossard: 2, Nom: "B", Prenom: "b", ChienNom: "B", ChienRace: "Labrador"},
		{Dossard: 3, Nom: "C", Prenom: "c", ChienNom: "C", ChienRace: "Rottweiler pur"},
	}, nil)
	ctx.Breeds = []CategorizedBreed{
		{Pattern: "staffordshire terrier", Category: "1_ou_2", CategorizationText: "Cat. 2 si LOF / Cat. 1 si non LOF"},
		{Pattern: "american staffordshire", Category: "1_ou_2", CategorizationText: "Cat. 2 si LOF / Cat. 1 si non LOF"},
		{Pattern: "rottweiler", Category: "2", CategorizationText: "Cat. 2"},
	}
	sections := CheckCategorizedBreeds{}.Run(ctx)
	if got := len(sections[0].Rows); got != 2 {
		t.Fatalf("want 2 rows, got %d", got)
	}
	// Dossard 1 matche 2 patterns, mais la catégorisation est identique → dédupliquée.
	if sections[0].Rows[0].Cells[3] != "Cat. 2 si LOF / Cat. 1 si non LOF" {
		t.Errorf("unexpected text dossard 1: %q", sections[0].Rows[0].Cells[3])
	}
}

func TestCheckMixedBreeds(t *testing.T) {
	ctx := buildContext(t, []models.Inscription{
		// Signalés (race seule)
		{Dossard: 10, Nom: "A", Prenom: "a", ChienRace: "Croisé"},
		{Dossard: 11, Nom: "B", Prenom: "b", ChienRace: "croisé"},
		{Dossard: 12, Nom: "C", Prenom: "c", ChienRace: "croise"},
		{Dossard: 13, Nom: "D", Prenom: "d", ChienRace: "X"},
		{Dossard: 14, Nom: "E", Prenom: "e", ChienRace: "x"},
		{Dossard: 15, Nom: "F", Prenom: "f", ChienRace: "  Croisé  "}, // trim
		// Non signalés (race composée ou autre)
		{Dossard: 20, Nom: "G", Prenom: "g", ChienRace: "Labrador croisé malinois"},
		{Dossard: 21, Nom: "H", Prenom: "h", ChienRace: "Croise berger"},
		{Dossard: 22, Nom: "I", Prenom: "i", ChienRace: "X Husky"},
		{Dossard: 23, Nom: "J", Prenom: "j", ChienRace: "Berger croisé"},
		{Dossard: 24, Nom: "K", Prenom: "k", ChienRace: "Labrador pur"},
		{Dossard: 25, Nom: "L", Prenom: "l", ChienRace: "Mixed breed"},
		{Dossard: 26, Nom: "M", Prenom: "m", ChienRace: "Cross pattes"},
		{Dossard: 27, Nom: "N", Prenom: "n", ChienRace: ""},
	}, nil)
	sections := CheckMixedBreeds{}.Run(ctx)
	if got := len(sections[0].Rows); got != 6 {
		t.Fatalf("want 6 rows (croisé/croise/X seul uniquement), got %d", got)
	}
	// Vérifie qu'aucune ligne « non signalée » n'est passée.
	got := map[string]bool{}
	for _, r := range sections[0].Rows {
		got[r.ItemKey] = true
	}
	for _, doss := range []string{"20", "21", "22", "23", "24", "25", "26", "27"} {
		if got[doss] {
			t.Errorf("dossard %s ne devrait pas être signalé", doss)
		}
	}
}

func TestCheckDoubleLongCourse(t *testing.T) {
	races := []models.RaceSchedule{
		{RaceCode: "long_h", RaceLabel: "Long H", IsLongCourse: true},
		{RaceCode: "long_f", RaceLabel: "Long F", IsLongCourse: true},
		{RaceCode: "court", RaceLabel: "Court", IsLongCourse: false},
	}
	ctx := buildContext(t, []models.Inscription{
		// Doublon : même puce sur 2 courses longues
		{Dossard: 1, Nom: "A", Prenom: "a", ChienNom: "Rex", ChienPuceNormalisee: "111111111111111", CourseCode: "long_h"},
		{Dossard: 2, Nom: "B", Prenom: "b", ChienNom: "Rex", ChienPuceNormalisee: "111111111111111", CourseCode: "long_f"},
		// Pas de doublon : longue + courte
		{Dossard: 3, Nom: "C", Prenom: "c", ChienNom: "Bella", ChienPuceNormalisee: "222222222222222", CourseCode: "long_h"},
		{Dossard: 4, Nom: "D", Prenom: "d", ChienNom: "Bella", ChienPuceNormalisee: "222222222222222", CourseCode: "court"},
		// Solo sur longue
		{Dossard: 5, Nom: "E", Prenom: "e", ChienNom: "Solo", ChienPuceNormalisee: "333333333333333", CourseCode: "long_h"},
		// Puce non normalisée → ignoré même si 2 longues
		{Dossard: 6, Nom: "F", Prenom: "f", ChienNom: "X1", ChienPuceNormalisee: "", CourseCode: "long_h"},
		{Dossard: 7, Nom: "G", Prenom: "g", ChienNom: "X1", ChienPuceNormalisee: "", CourseCode: "long_f"},
	}, races)
	sections := CheckDoubleLongCourse{}.Run(ctx)
	if got := len(sections[0].Rows); got != 1 {
		t.Fatalf("want 1 row, got %d", got)
	}
	if sections[0].Rows[0].ItemKey != "111111111111111" {
		t.Errorf("unexpected key %q", sections[0].Rows[0].ItemKey)
	}
}

func TestCheckCadetWatch(t *testing.T) {
	races := []models.RaceSchedule{
		{RaceCode: "long_h", RaceLabel: "Long H", CadetWatch: true},
		{RaceCode: "court", RaceLabel: "Court", CadetWatch: false},
	}
	ctx := buildContext(t, []models.Inscription{
		// Cadet sur course surveillée → listé
		{Dossard: 1, Nom: "A", Prenom: "a", Categorie: "CFC", CourseCode: "long_h", ChienNom: "Rex"},
		{Dossard: 2, Nom: "B", Prenom: "b", Categorie: "CHC", CourseCode: "long_h", ChienNom: "Bella"},
		// Cadet hors course surveillée → non listé
		{Dossard: 3, Nom: "C", Prenom: "c", Categorie: "CFC", CourseCode: "court"},
		// Senior sur course surveillée → non listé
		{Dossard: 4, Nom: "D", Prenom: "d", Categorie: "CFS", CourseCode: "long_h"},
	}, races, func(ctx *Context) {
		ctx.Youth = []models.YouthCategory{
			{Code: "CFC", Type: "cadet", Gender: "F"},
			{Code: "CHC", Type: "cadet", Gender: "H"},
			{Code: "CFS", Type: "senior", Gender: "F"},
		}
	})
	sections := CheckCadetWatch{}.Run(ctx)
	if got := len(sections[0].Rows); got != 2 {
		t.Fatalf("want 2 rows, got %d", got)
	}
}

func TestCheckPuceFormat(t *testing.T) {
	ctx := buildContext(t, []models.Inscription{
		{Dossard: 1, ChienPuce: "756098100771592", Nom: "A", Prenom: "a"},     // OK
		{Dossard: 2, ChienPuce: "756098100771592 CHE", Nom: "B", Prenom: "b"}, // warn
		{Dossard: 3, ChienPuce: "967 000 010 557 210", Nom: "C", Prenom: "c"}, // warn
		{Dossard: 4, ChienPuce: "S47000000547730", Nom: "D", Prenom: "d"},     // error (14 digits)
		{Dossard: 5, ChienPuce: "", Nom: "E", Prenom: "e"},                    // ignoré
	}, nil)
	sections := CheckPuceFormat{}.Run(ctx)
	if got := len(sections[0].Rows); got != 3 {
		t.Fatalf("want 3 rows (2 warn + 1 error), got %d", got)
	}
	// L'erreur doit être listée en premier (tri par sévérité).
	if sections[0].Rows[0].Severity != SeverityError {
		t.Errorf("first row sev = %q", sections[0].Rows[0].Severity)
	}
}

func TestCheckSharedDogs(t *testing.T) {
	ctx := buildContext(t, []models.Inscription{
		{Dossard: 1, Nom: "A", Prenom: "a", ChienPuceNormalisee: "111111111111111", ChienNom: "Rex", CourseCode: "r1"},
		{Dossard: 2, Nom: "B", Prenom: "b", ChienPuceNormalisee: "111111111111111", ChienNom: "Rex", CourseCode: "r2"},
		{Dossard: 3, Nom: "C", Prenom: "c", ChienPuceNormalisee: "222222222222222", ChienNom: "Boy", CourseCode: "r1"},
	}, []models.RaceSchedule{
		{EventID: "ev", RaceCode: "r1", RaceLabel: "Race 1", StartTime: strPtr("09:00")},
		{EventID: "ev", RaceCode: "r2", RaceLabel: "Race 2", StartTime: strPtr("09:15")},
	})
	sections := CheckSharedDogs{}.Run(ctx)
	if got := len(sections[0].Rows); got != 1 {
		t.Fatalf("want 1 shared dog, got %d", got)
	}
	// 15 minutes d'écart, seuil = 30 → repos KO.
	if cells := sections[0].Rows[0].Cells; cells[5] != "❌" {
		t.Errorf("repos = %q", cells[5])
	}
}

func TestCheckMultiRacePerson_Conflict(t *testing.T) {
	ctx := buildContext(t, []models.Inscription{
		{Dossard: 1, Nom: "Dupont", Prenom: "Marie", CourseCode: "r1"},
		{Dossard: 2, Nom: "Dupont", Prenom: "Marie", CourseCode: "r2"},
	}, []models.RaceSchedule{
		{EventID: "ev", RaceCode: "r1", RaceLabel: "R1", StartTime: strPtr("09:00")},
		{EventID: "ev", RaceCode: "r2", RaceLabel: "R2", StartTime: strPtr("09:00")},
	})
	sections := CheckMultiRacePerson{}.Run(ctx)
	parent := sections[0]
	if len(parent.Subsections) != 3 {
		t.Fatalf("want 3 subsections, got %d", len(parent.Subsections))
	}
	if got := len(parent.Subsections[0].Rows); got != 1 {
		t.Errorf("conflit: want 1 row, got %d", got)
	}
	if parent.Severity != SeverityError {
		t.Errorf("parent severity = %q, want error", parent.Severity)
	}
}

func TestCheckMultiRacePerson_Insufficient(t *testing.T) {
	ctx := buildContext(t, []models.Inscription{
		{Dossard: 1, Nom: "Martin", Prenom: "Jean", CourseCode: "r1"},
		{Dossard: 2, Nom: "Martin", Prenom: "Jean", CourseCode: "r2"},
	}, []models.RaceSchedule{
		{EventID: "ev", RaceCode: "r1", RaceLabel: "R1", StartTime: strPtr("09:00")},
		{EventID: "ev", RaceCode: "r2", RaceLabel: "R2", StartTime: strPtr("09:30")}, // 30 min < 60
	})
	parent := CheckMultiRacePerson{}.Run(ctx)[0]
	if n := len(parent.Subsections[1].Rows); n != 1 {
		t.Errorf("insuffisant: want 1 row, got %d", n)
	}
}

func TestCheckMultiRacePerson_Conforming(t *testing.T) {
	ctx := buildContext(t, []models.Inscription{
		{Dossard: 1, Nom: "X", Prenom: "x", CourseCode: "r1"},
		{Dossard: 2, Nom: "X", Prenom: "x", CourseCode: "r2"},
	}, []models.RaceSchedule{
		{EventID: "ev", RaceCode: "r1", RaceLabel: "R1", StartTime: strPtr("09:00")},
		{EventID: "ev", RaceCode: "r2", RaceLabel: "R2", StartTime: strPtr("11:00")}, // 120 min
	})
	parent := CheckMultiRacePerson{}.Run(ctx)[0]
	if n := len(parent.Subsections[2].Rows); n != 1 {
		t.Errorf("conforme: want 1 row, got %d", n)
	}
	if parent.Severity != SeverityInfo {
		t.Errorf("parent severity = %q, want info", parent.Severity)
	}
}

func TestCheckFFSLCLoisir(t *testing.T) {
	ctx := buildContext(t, []models.Inscription{
		// Signalé : FFSLC + préfixe L + pas de CM
		{Dossard: 1, Nom: "A", Prenom: "a", Federation: "FFSLC", Licence: "L007811"},
		// Exonéré : FFSLC + préfixe L mais CM validé
		{Dossard: 2, Nom: "B", Prenom: "b", Federation: "FFSLC", Licence: "L009999", CertificatMedicalValide: 1},
		// OK : licence compétition
		{Dossard: 3, Nom: "C", Prenom: "c", Federation: "FFSLC", Licence: "C001678"},
		// Non FFSLC, ignoré
		{Dossard: 4, Nom: "D", Prenom: "d", Federation: "FCB-BFC", Licence: "L1234"},
	}, nil)
	sections := CheckFFSLCLoisir{}.Run(ctx)
	if got := len(sections[0].Rows); got != 1 {
		t.Fatalf("want 1 row, got %d", got)
	}
	if sections[0].Rows[0].ItemKey != "1" {
		t.Errorf("wrong dossard: %q", sections[0].Rows[0].ItemKey)
	}
}

func TestCheckNonFFSLC(t *testing.T) {
	ctx := buildContext(t, []models.Inscription{
		{Dossard: 1, Nom: "A", Prenom: "a", Federation: "FCB-BFC", Licence: "xxx"},
		{Dossard: 2, Nom: "B", Prenom: "b", Federation: "FFSLC", Licence: "yyy"},
		{Dossard: 3, Nom: "C", Prenom: "c", Federation: "", Licence: ""},
	}, nil)
	sections := CheckNonFFSLC{}.Run(ctx)
	if got := len(sections[0].Rows); got != 1 {
		t.Fatalf("want 1 row, got %d", got)
	}
}

func TestCheckNoLicenseNoMedical(t *testing.T) {
	ctx := buildContext(t, []models.Inscription{
		{Dossard: 1, Nom: "A", Prenom: "a", LicenceValidee: 0, CertificatMedicalValide: 0}, // signalé
		{Dossard: 2, Nom: "B", Prenom: "b", LicenceValidee: 1, CertificatMedicalValide: 0}, // licence OK
		{Dossard: 3, Nom: "C", Prenom: "c", LicenceValidee: 0, CertificatMedicalValide: 1}, // CM OK
	}, nil)
	sections := CheckNoLicenseNoMedical{}.Run(ctx)
	if got := len(sections[0].Rows); got != 1 {
		t.Fatalf("want 1 row, got %d", got)
	}
	if sections[0].Rows[0].ItemKey != "1" {
		t.Errorf("wrong dossard: %q", sections[0].Rows[0].ItemKey)
	}
	// La licence absente doit s'afficher "(absente)".
	if sections[0].Rows[0].Cells[3] != "(absente)" {
		t.Errorf("licence cell = %q", sections[0].Rows[0].Cells[3])
	}
}

func TestPuceFormatIssue_Cases(t *testing.T) {
	cases := []struct {
		in       string
		wantSev  Severity
		wantHint string
	}{
		{"756098100771592", SeverityInfo, ""},
		{"756098100771592 CHE", SeverityWarn, "CHE"},
		{"967 000 010 557 210", SeverityWarn, "espaces"},
		{"S47000000547730", SeverityError, "Trop court"},
		{"FR SN 13194266", SeverityError, "Trop court"},
		{"", SeverityInfo, ""},
	}
	for _, tc := range cases {
		sev, reason := puceFormatIssue(tc.in)
		if sev != tc.wantSev {
			t.Errorf("puceFormatIssue(%q) sev = %q, want %q", tc.in, sev, tc.wantSev)
		}
		if tc.wantHint != "" && reason == "" {
			t.Errorf("puceFormatIssue(%q): reason is empty", tc.in)
		}
	}
}
