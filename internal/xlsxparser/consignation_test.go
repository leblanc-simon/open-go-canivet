package xlsxparser

import (
	"os"
	"path/filepath"
	"testing"
)

// fixturePath localise le cahier de consignation officiel (committé dans specs/).
func fixturePath(t *testing.T) string {
	t.Helper()
	// Le binaire de test tourne dans internal/xlsxparser/ — on remonte deux crans.
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	p := filepath.Join(wd, "..", "..", "specs", "Cahier_consignation_260430.xlsx")
	if _, err := os.Stat(p); err != nil {
		t.Skipf("fixture absente (%s) : %v", p, err)
	}
	return p
}

func TestParseCahierConsignation_RealFixture(t *testing.T) {
	data, err := os.ReadFile(fixturePath(t))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	res, err := ParseCahierConsignation(data)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	// D'après specs/cahier-consignation-rgpd.md :
	// onglet 1 = 1366 lignes utiles ; onglet 3 = 132 ; onglet 4 = 31.
	// On accepte une marge de quelques lignes (en-têtes multiples ou lignes vides).
	if got := len(res.Penalties); got < 1300 || got > 1400 {
		t.Errorf("Penalties: want ~1366, got %d", got)
	}
	// Onglet 3 : sur les 132 fiches du cahier, seules ~45 ont une puce de chien à
	// 15 chiffres exploitable. Les autres sont ignorées (warnings émis) car la
	// table biting_dogs exige une puce unique pour le match du contrôle #17.
	if got := len(res.Biting); got < 30 || got > 80 {
		t.Errorf("Biting: want ~45 (fiches avec puce normalisable), got %d", got)
	}
	if got := len(res.Incivilites); got < 20 || got > 40 {
		t.Errorf("Incivilites: want ~31, got %d", got)
	}

	// Chaque ligne pénalité doit avoir une sévérité valide.
	for i, p := range res.Penalties {
		switch p.Severite {
		case "rappel", "avertissement", "dsq":
			// ok
		default:
			t.Errorf("Penalties[%d]: sévérité inattendue %q (penalite=%q)", i, p.Severite, p.Nature)
			if i > 5 {
				break
			}
		}
	}

	// Chaque ligne incivilité doit être ∈ {incivilite, violence, refus_controle}.
	for i, p := range res.Incivilites {
		switch p.Severite {
		case "incivilite", "violence", "refus_controle":
		default:
			t.Errorf("Incivilites[%d]: sévérité inattendue %q", i, p.Severite)
		}
	}

	// Date Excel : la 1re ligne du fichier de référence est sur 2024.
	if len(res.Penalties) > 0 {
		d := res.Penalties[0].DateFait
		if len(d) != 10 || (d[:4] != "2024" && d[:4] != "2023" && d[:4] != "2025") {
			t.Errorf("Date première pénalité = %q, attendu une date ISO récente", d)
		}
	}
}

func TestMapSeverityPenalty(t *testing.T) {
	cases := map[string]string{
		"":                    "rappel",
		"Rappel au Règlement": "rappel",
		"Avertissement":       "avertissement",
		"DSQ":                 "dsq",
		"Disqualification":    "dsq",
		"sanction 1mn":        "dsq",
		"sanction 2 min":      "dsq",
		"valeur inconnue zzz": "rappel",
	}
	for in, want := range cases {
		if got := mapSeverityPenalty(in); got != want {
			t.Errorf("mapSeverityPenalty(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMapSeverityIncivilite(t *testing.T) {
	cases := []struct {
		pen, com, want string
	}{
		{"", "", "incivilite"},
		{"", "Violences envers juge", "violence"},
		{"", "chien agressif", "violence"},
		{"", "Refus de contrôle vétérinaire", "refus_controle"},
		{"DSQ", "comportement déplacé", "incivilite"},
	}
	for _, c := range cases {
		if got := mapSeverityIncivilite(c.pen, c.com); got != c.want {
			t.Errorf("mapSeverityIncivilite(%q,%q) = %q, want %q", c.pen, c.com, got, c.want)
		}
	}
}

func TestParseExcelDate(t *testing.T) {
	cases := map[string]string{
		"": "",
		// Excel serial 45292 → 2024-01-01 (epoch 1899-12-30).
		"45292":      "2024-01-01",
		"2024-03-15": "2024-03-15",
		"15/03/2024": "2024-03-15",
		"pasunedate": "pasunedate", // ParseDogDOB renvoie l'entrée si elle échoue
	}
	for in, want := range cases {
		if got := parseExcelDate(in); got != want {
			t.Errorf("parseExcelDate(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCleanLicence(t *testing.T) {
	cases := map[string]string{
		"":             "",
		" C123456 ":    "C123456",
		"Non licencié": "",
		"NON LICENCIE": "",
		"non licencie": "",
	}
	for in, want := range cases {
		if got := cleanLicence(in); got != want {
			t.Errorf("cleanLicence(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormalizeHeader(t *testing.T) {
	cases := map[string]string{
		"Date du constat initial":         "date du constat initial",
		"Numéro de puce":                  "numero de puce",
		"Date de la décision  \n= Date d": "date de la decision = date d",
		"  Nom  ":                         "nom",
	}
	for in, want := range cases {
		if got := normalizeHeader(in); got != want {
			t.Errorf("normalizeHeader(%q) = %q, want %q", in, got, want)
		}
	}
}
