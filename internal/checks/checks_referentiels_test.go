package checks

import (
	"testing"

	"github.com/sleblanc/open-go-canivet/internal/models"
)

func TestCheckBenjamins_AllScenarios(t *testing.T) {
	// Lot 4 : lookup prioritaire dans la course. Accompagnateur trouvé en
	// course avec licence validée OU CM = OK ; sans pièce = warn ;
	// trouvé en référentiel mais hors course = warn ; loisir = error.
	inscriptions := []models.Inscription{
		// 101 — accompagnateur Dupont Sophie inscrit dans la même course r1, licence validée → OK
		{Dossard: 101, Nom: "Moreau", Prenom: "Emma", Categorie: "CFB", ChienNom: "Rex", CourseCode: "r1", Accompagnateur: "Dupont Sophie (None)"},
		// 102 — accompagnateur Lefebvre Mathieu non inscrit, mais en référentiel → loisir → error
		{Dossard: 102, Nom: "Rossi", Prenom: "Léo", Categorie: "CHB", ChienNom: "Milou", CourseCode: "r1", Accompagnateur: "Lefebvre Mathieu"},
		// 103 — accompagnateur ni en course ni en référentiel → warn
		{Dossard: 103, Nom: "Bernard", Prenom: "Alice", Categorie: "CFB", ChienNom: "Lulu", CourseCode: "r1", Accompagnateur: "Inconnu Personne"},
		// 104 — accompagnateur vide → warn
		{Dossard: 104, Nom: "Garcia", Prenom: "Tom", Categorie: "CHB", ChienNom: "Spike", CourseCode: "r1", Accompagnateur: ""},
		// 105 — accompagnateur Martin Paul en course, CM seulement → OK
		{Dossard: 105, Nom: "Petit", Prenom: "Sara", Categorie: "CFB", ChienNom: "Boo", CourseCode: "r1", Accompagnateur: "Martin Paul"},
		// 106 — accompagnateur Diaz Carla en course, ni licence ni CM → warn (nouveau)
		{Dossard: 106, Nom: "Roux", Prenom: "Hugo", Categorie: "CHB", ChienNom: "Patou", CourseCode: "r1", Accompagnateur: "Diaz Carla"},
		// 107 — accompagnateur Vidal Marc trouvé en référentiel hors course → warn
		{Dossard: 107, Nom: "Lopez", Prenom: "Maïa", Categorie: "CFB", ChienNom: "Nova", CourseCode: "r1", Accompagnateur: "Vidal Marc"},

		// Inscrits adultes présents dans r1 pour servir d'accompagnateurs.
		{Dossard: 201, Nom: "Dupont", Prenom: "Sophie", Categorie: "CFS", CourseCode: "r1", LicenceValidee: 1},
		{Dossard: 202, Nom: "Martin", Prenom: "Paul", Categorie: "CHS", CourseCode: "r1", CertificatMedicalValide: 1},
		{Dossard: 203, Nom: "Diaz", Prenom: "Carla", Categorie: "CFS", CourseCode: "r1"}, // ni licence ni CM
		// 999 hors course (r2) → ne doit pas servir au lookup r1
		{Dossard: 999, Nom: "Adulte", Prenom: "Pierre", Categorie: "CHS", CourseCode: "r2"},
	}
	ctx := buildContext(t, inscriptions, nil)
	ctx.Youth = []models.YouthCategory{
		{Code: "CFB", Type: "benjamin", Gender: "F"},
		{Code: "CHB", Type: "benjamin", Gender: "H"},
		{Code: "CFS", Type: "senior", Gender: "F"},
		{Code: "CHS", Type: "senior", Gender: "H"},
	}
	ctx.Licensees = []models.KnownLicensee{
		{Nom: "Lefebvre", Prenom: "Mathieu", Licence: "L007811", Federation: "FFSLC", Statut: "loisir"},
		{Nom: "Vidal", Prenom: "Marc", Licence: "C002601", Federation: "FFSLC", Statut: "competition"},
	}

	sections := CheckBenjamins{}.Run(ctx)
	if got := len(sections[0].Rows); got != 7 {
		t.Fatalf("want 7 benjamin rows, got %d", got)
	}
	sevByDossard := map[string]Severity{}
	for _, r := range sections[0].Rows {
		sevByDossard[r.ItemKey] = r.Severity
	}
	expected := map[string]Severity{
		"101": SeverityOK,    // accomp en course + licence validée
		"102": SeverityError, // référentiel loisir
		"103": SeverityWarn,  // non trouvé
		"104": SeverityWarn,  // vide
		"105": SeverityOK,    // accomp en course + CM
		"106": SeverityWarn,  // accomp en course sans pièce (nouveau warn)
		"107": SeverityWarn,  // référentiel mais hors course
	}
	for doss, want := range expected {
		if got := sevByDossard[doss]; got != want {
			t.Errorf("dossard %s sev = %q, want %q", doss, got, want)
		}
	}
}

func TestCheckMinimeAccomp(t *testing.T) {
	inscriptions := []models.Inscription{
		// Minime avec accompagnateur en course + licence validée → OK
		{Dossard: 1, Nom: "Y", Prenom: "Z", Categorie: "CFM", ChienNom: "Z", CourseCode: "r1", Accompagnateur: "Bernard Marc"},
		// Adulte support
		{Dossard: 50, Nom: "Bernard", Prenom: "Marc", Categorie: "CHS", CourseCode: "r1", LicenceValidee: 1},
	}
	ctx := buildContext(t, inscriptions, nil)
	ctx.Youth = []models.YouthCategory{
		{Code: "CFM", Type: "minime", Gender: "F"},
		{Code: "CHS", Type: "senior", Gender: "H"},
	}
	sections := CheckMinimeAccomp{}.Run(ctx)
	if got := len(sections[0].Rows); got != 1 {
		t.Fatalf("want 1 minime row, got %d", got)
	}
	if sections[0].Rows[0].Severity != SeverityOK {
		t.Errorf("minime sev = %q, want ok", sections[0].Rows[0].Severity)
	}
	if sections[0].CheckType != TypeMinimeAccomp {
		t.Errorf("checkType = %q, want %q", sections[0].CheckType, TypeMinimeAccomp)
	}
}

func TestCheckBenjamins_Override(t *testing.T) {
	ctx := buildContext(t, []models.Inscription{
		{Dossard: 42, Nom: "X", Prenom: "Y", Categorie: "CFB", Accompagnateur: "Introuvable"},
	}, nil)
	ctx.Youth = []models.YouthCategory{{Code: "CFB", Type: "benjamin", Gender: "F"}}
	ctx.OverrideByDoss = map[int]models.AccompagnateurOverride{
		42: {Dossard: 42, LicenceManual: "C099999", Federation: "FFSLC", Statut: "competition"},
	}
	sections := CheckBenjamins{}.Run(ctx)
	if sections[0].Rows[0].Severity != SeverityInfo {
		t.Errorf("override sev = %q, want info", sections[0].Rows[0].Severity)
	}
}

func TestCheckMinimes(t *testing.T) {
	ctx := buildContext(t, []models.Inscription{
		{Dossard: 1, Nom: "A", Prenom: "a", Categorie: "CFM", ChienNom: "Rex", ChienRace: "Husky", ChienSexe: "Mâle"},
		{Dossard: 2, Nom: "B", Prenom: "b", Categorie: "CHS"},
	}, nil)
	ctx.Youth = []models.YouthCategory{{Code: "CFM", Type: "minime", Gender: "F"}}
	sections := CheckMinimes{}.Run(ctx)
	if got := len(sections[0].Rows); got != 1 {
		t.Fatalf("want 1 minime, got %d", got)
	}
}

func TestCheckConsignation_RepeatOffenders(t *testing.T) {
	ctx := buildContext(t, []models.Inscription{
		{Dossard: 10, Nom: "Dupond", Prenom: "Jean", CourseCode: "r1"},
		{Dossard: 11, Nom: "Martin", Prenom: "Claire", Licence: "C001234", CourseCode: "r2"},
	}, nil)
	ctx.Consignation = []models.ConsignationEntry{
		{ID: 1, Nom: "Dupond", Prenom: "Jean", Severite: "rappel", Nature: "comportement", DateFait: "2025-01-15"},
		{ID: 2, Nom: "Dupond", Prenom: "Jean", Severite: "dsq", Nature: "dopage", DateFait: "2025-06-01"},
		{ID: 3, Licence: "C001234", Nom: "Martin", Prenom: "Claire", Severite: "avertissement", Nature: "départ", DateFait: "2025-03-10"},
	}
	parent := CheckConsignation{}.Run(ctx)[0]
	repeat := parent.Subsections[0]
	if got := len(repeat.Rows); got != 1 {
		t.Fatalf("repeat: want 1, got %d (Claire n'a qu'une entrée)", got)
	}
	if repeat.Rows[0].Cells[3] != "2" {
		t.Errorf("count = %q, want 2", repeat.Rows[0].Cells[3])
	}
}

func TestCheckConsignation_BitingDogs(t *testing.T) {
	ctx := buildContext(t, []models.Inscription{
		{Dossard: 1, Nom: "A", Prenom: "a", ChienNom: "Killer", ChienPuceNormalisee: "111111111111111", CourseCode: "r1"},
		{Dossard: 2, Nom: "B", Prenom: "b", ChienNom: "Brave", ChienPuceNormalisee: "222222222222222", CourseCode: "r1"},
	}, nil)
	ctx.BitingDogs = []models.BitingDog{
		{ChienPuce: "111111111111111", ChienNom: "Killer", DateConstat: "2024-07-15", Penalite: "DSQ"},
	}
	parent := CheckConsignation{}.Run(ctx)[0]
	biting := parent.Subsections[1]
	if got := len(biting.Rows); got != 1 {
		t.Fatalf("biting: want 1, got %d", got)
	}
}

func TestCheckConsignation_Incivility(t *testing.T) {
	ctx := buildContext(t, []models.Inscription{
		{Dossard: 1, Nom: "Bernard", Prenom: "Luc", CourseCode: "r1"},
		{Dossard: 2, Nom: "Non", Prenom: "Inscrit", CourseCode: "r2"},
	}, nil)
	ctx.Consignation = []models.ConsignationEntry{
		{ID: 1, Nom: "Bernard", Prenom: "Luc", Severite: "violence", Nature: "altercation"},
		{ID: 2, Nom: "Hors", Prenom: "Circuit", Severite: "violence", Nature: "ignoré"},
		{ID: 3, Nom: "Bernard", Prenom: "Luc", Severite: "rappel", Nature: "ignoré (non grave)"},
	}
	parent := CheckConsignation{}.Run(ctx)[0]
	incivility := parent.Subsections[2]
	if got := len(incivility.Rows); got != 1 {
		t.Fatalf("incivility: want 1 (Bernard violence), got %d", got)
	}
}

func TestCheckConsignation_CumulativeAlerts(t *testing.T) {
	// Les inscriptions ont LicenceValidee=1 ET CertificatMedicalValide=1 pour
	// isoler les alertes qu'on veut vraiment tester.
	ctx := buildContext(t, []models.Inscription{
		// Cumul OK : licence loisir FFSLC (→ invalide) + chien mordeur.
		{Dossard: 1, Nom: "A", Prenom: "a", Federation: "FFSLC", Licence: "L007811",
			LicenceValidee: 1, CertificatMedicalValide: 1,
			ChienPuceNormalisee: "111111111111111", CourseCode: "r1"},
		// Une seule alerte : consignation pour B. Licence compétition valide.
		{Dossard: 2, Nom: "B", Prenom: "b", Federation: "FFSLC", Licence: "C001234",
			LicenceValidee: 1, CertificatMedicalValide: 1, CourseCode: "r1"},
	}, nil)
	ctx.BitingDogs = []models.BitingDog{{ChienPuce: "111111111111111"}}
	ctx.Consignation = []models.ConsignationEntry{{ID: 1, Nom: "B", Prenom: "b", Severite: "rappel", Nature: "x"}}
	parent := CheckConsignation{}.Run(ctx)[0]
	cumul := parent.Subsections[3]
	if got := len(cumul.Rows); got != 1 {
		t.Fatalf("cumulative: want 1, got %d", got)
	}
	// Le participant listé est A (prénom + nom).
	if cumul.Rows[0].Cells[0] != "a A" {
		t.Errorf("got %q", cumul.Rows[0].Cells[0])
	}
}

func TestParseAccompagnateur(t *testing.T) {
	cases := []struct {
		in, wantNom, wantPrenom string
	}{
		{"Lefebvre Mathieu (None)", "Lefebvre", "Mathieu"},
		{"Lefebvre Mathieu", "Lefebvre", "Mathieu"},
		{"Van der Berg Jean-Pierre", "Van", "der Berg Jean-Pierre"},
		{"Solo", "Solo", ""},
		{"", "", ""},
	}
	for _, tc := range cases {
		gotNom, gotPrenom := parseAccompagnateur(tc.in)
		if gotNom != tc.wantNom || gotPrenom != tc.wantPrenom {
			t.Errorf("parseAccompagnateur(%q) = (%q,%q), want (%q,%q)", tc.in, gotNom, gotPrenom, tc.wantNom, tc.wantPrenom)
		}
	}
}
