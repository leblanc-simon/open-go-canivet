package xlsxparser

import "testing"

func TestNormalizePuce(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"756098100771592", "756098100771592"},
		{"756098100771592 CHE", "756098100771592"},
		{"967 000 010 557 210", "967000010557210"},
		{"FR SN 13194266", ""},
		{"S47000000547730", ""},
		{"", ""},
	}
	for _, tc := range tests {
		if got := NormalizePuce(tc.in); got != tc.want {
			t.Errorf("NormalizePuce(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestTitleCasePays(t *testing.T) {
	tests := map[string]string{
		"france":      "France",
		" France ":    "France",
		"FRANCE":      "France",
		"royaume uni": "Royaume Uni",
		"":            "",
	}
	for in, want := range tests {
		if got := TitleCasePays(in); got != want {
			t.Errorf("TitleCasePays(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormalizeBool(t *testing.T) {
	if NormalizeBool("X") != 1 {
		t.Error("X should be 1")
	}
	if NormalizeBool("x") != 1 {
		t.Error("x should be 1")
	}
	if NormalizeBool(" X ") != 1 {
		t.Error("' X ' should be 1")
	}
	if NormalizeBool("") != 0 {
		t.Error("empty should be 0")
	}
	if NormalizeBool("Y") != 0 {
		t.Error("Y should be 0")
	}
}

func TestParseCourse(t *testing.T) {
	cases := []struct {
		raw, code, label string
	}{
		{"Canicross court: Canicourt", "canicourt", "Canicourt"},
		{"Canicross long: Canicross long Femmes", "canicross_long_f", "Long Femmes"},
		{"Canicross long: Canicross long Hommes", "canicross_long_h", "Long Hommes"},
		{"CaniVTT: Cani VTT", "canivtt", "Cani VTT"},
		{"Canicross Cadet: Canicross Cadet", "canicross_cadet", "Cadet"},
		{"Canimarche non chronométrée: Canimarche", "canimarche", "Canimarche"},
		{"Cani Pédicycle: Cani Pédicycle", "canipedicycle", "Cani Pédicycle"},
		{"Canicross Minime: Canicross Minime", "canicross_minime", "Minime"},
		{"Canicross Benjamin: Canicross Benjamin", "canicross_benjamin", "Benjamin"},
		{"Canitrott: Cani Trott", "canitrott", "Cani Trott"},
	}
	for _, tc := range cases {
		code, label, _ := ParseCourse(tc.raw)
		if code != tc.code || label != tc.label {
			t.Errorf("ParseCourse(%q) = (%q,%q), want (%q,%q)", tc.raw, code, label, tc.code, tc.label)
		}
	}
}

func TestParseDogDOB(t *testing.T) {
	if got := ParseDogDOB("03/06/2015"); got != "2015-06-03" {
		t.Errorf("got %q", got)
	}
	if got := ParseDogDOB("2015-06-03"); got != "2015-06-03" {
		t.Errorf("got %q", got)
	}
	if got := ParseDogDOB(""); got != "" {
		t.Errorf("empty should stay empty, got %q", got)
	}
}

func TestStripAccents(t *testing.T) {
	if got := StripAccents("Pédicycle"); got != "pedicycle" {
		t.Errorf("got %q", got)
	}
	if got := StripAccents("CROISÉ"); got != "croise" {
		t.Errorf("got %q", got)
	}
}

func TestNormalizeSheetName(t *testing.T) {
	cases := map[string]string{
		"Inscriptions":   "inscriptions",
		" inscriptions ": "inscriptions",
		"INSCRIPTIONS":   "inscriptions",
		"Feuille 1":      "feuille1",
	}
	for in, want := range cases {
		if got := NormalizeSheetName(in); got != want {
			t.Errorf("NormalizeSheetName(%q) = %q, want %q", in, got, want)
		}
	}
}
