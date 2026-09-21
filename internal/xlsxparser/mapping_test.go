package xlsxparser

import (
	"bytes"
	"errors"
	"testing"

	"github.com/xuri/excelize/v2"
)

// headerCanonical est l'en-tête de l'export complet (32 colonnes).
var headerCanonical = []string{
	"Dossard", "Puce", "Nom de famille", "Prénom", "Genre", "Course",
	"Date de naissance", "Catégorie", "Catégorie handisport",
	"#1 Chien - nom", "#1 Chien - race", "#1 Chien - puce",
	"#1 Chien - Date de naissance", "#1 Chien - Sexe",
	"Club", "Région", "Réglé", "Montant",
	"Licence validée", "Certificat médical validé", "Vaccins validés",
	"Fédération", "Licence",
	"Adresse", "Additional", "Code postal", "Ville", "Pays",
	"Téléphone", "Email", "Accompagnateur", "Date d'inscription",
}

// headerSlim est l'export allégé : ni date de naissance humaine ni
// coordonnées postales. Les colonnes suivantes glissent donc de 1 puis de 7.
var headerSlim = []string{
	"Dossard", "Puce", "Nom de famille", "Prénom", "Genre", "Course",
	"Catégorie", "Catégorie handisport",
	"#1 Chien - nom", "#1 Chien - race", "#1 Chien - puce",
	"#1 Chien - Date de naissance", "#1 Chien - Sexe",
	"Club", "Région", "Réglé", "Montant",
	"Licence validée", "Certificat médical validé", "Vaccins validés",
	"Fédération", "Licence",
	"Email", "Accompagnateur", "Date d'inscription",
}

func TestDetectMapping_Canonical(t *testing.T) {
	d := DetectMapping(headerCanonical)
	if d.Source != SourceHeader {
		t.Fatalf("source = %q, want header", d.Source)
	}
	if len(d.MissingRequired) != 0 {
		t.Fatalf("champs requis manquants: %v", d.MissingRequired)
	}
	want := DefaultMapping()
	for key, idx := range want {
		if got, ok := d.Mapping[key]; !ok || got != idx {
			t.Errorf("%s: got %d (present=%v), want %d", key, got, ok, idx)
		}
	}
}

// Le décalage de l'export allégé est exactement ce que le mapping positionnel
// ne sait pas voir : sans reconnaissance d'en-tête, chien_puce lirait la date
// de naissance du chien.
func TestDetectMapping_Slim(t *testing.T) {
	d := DetectMapping(headerSlim)
	if d.Source != SourceHeader {
		t.Fatalf("source = %q, want header", d.Source)
	}
	if len(d.MissingRequired) != 0 {
		t.Fatalf("champs requis manquants: %v", d.MissingRequired)
	}

	cases := map[FieldKey]int{
		FieldDossard:            0,
		FieldNom:                2,
		FieldCourse:             5,
		FieldCategorie:          6,
		FieldChienPuce:          10,
		FieldChienDateNaissance: 11,
		FieldChienSexe:          12,
		FieldClub:               13,
		FieldLicence:            21,
		FieldEmail:              22,
		FieldDateInscription:    24,
	}
	for key, want := range cases {
		if got, ok := d.Mapping[key]; !ok || got != want {
			t.Errorf("%s: got %d (present=%v), want %d", key, got, ok, want)
		}
	}
	// Les champs absents du fichier ne doivent pas être mappés au hasard.
	for _, key := range []FieldKey{FieldDateNaissance, FieldAdresse, FieldCodePostal, FieldVille, FieldPays, FieldTelephone} {
		if idx, ok := d.Mapping[key]; ok {
			t.Errorf("%s ne devrait pas être mappé, got colonne %d", key, idx)
		}
	}
}

func TestDetectMapping_FallbackPositional(t *testing.T) {
	d := DetectMapping([]string{"col1", "col2", "col3"})
	if d.Source != SourcePosition {
		t.Fatalf("source = %q, want position", d.Source)
	}
	if got := d.Mapping[FieldChienPuce]; got != 11 {
		t.Errorf("chien_puce = %d, want 11", got)
	}
}

func TestDetectMapping_DuplicateHeaderIgnored(t *testing.T) {
	d := DetectMapping([]string{"Nom de famille", "Prénom", "Course", "Nom"})
	if got := d.Mapping[FieldNom]; got != 0 {
		t.Errorf("nom = %d, want 0 (première occurrence)", got)
	}
	if len(d.UnknownHeaders) != 1 || d.UnknownHeaders[0].Index != 3 {
		t.Errorf("colonne dupliquée non signalée: %+v", d.UnknownHeaders)
	}
}

func TestMappingValidate(t *testing.T) {
	t.Run("requis manquant", func(t *testing.T) {
		m := ColumnMapping{FieldNom: 0, FieldPrenom: 1}
		err := m.Validate()
		if !errors.Is(err, ErrMappingIncomplete) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("colonne affectée deux fois", func(t *testing.T) {
		m := ColumnMapping{FieldNom: 0, FieldPrenom: 1, FieldCourse: 2, FieldClub: 2}
		if err := m.Validate(); !errors.Is(err, ErrMappingIncomplete) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("valide", func(t *testing.T) {
		m := ColumnMapping{FieldNom: 0, FieldPrenom: 1, FieldCourse: 2}
		if err := m.Validate(); err != nil {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestColumnName(t *testing.T) {
	cases := map[int]string{0: "A", 25: "Z", 26: "AA", 31: "AF", 51: "AZ", 52: "BA"}
	for idx, want := range cases {
		if got := ColumnName(idx); got != want {
			t.Errorf("ColumnName(%d) = %q, want %q", idx, got, want)
		}
	}
}

func TestNormalizeFieldHeader(t *testing.T) {
	cases := map[string]string{
		"#1 Chien - Date de naissance": "1 chien date de naissance",
		"  Prénom  ":                   "prenom",
		"Catégorie handisport":         "categorie handisport",
		"Date d'inscription":           "date d inscription",
		"N° de licence":                "n de licence",
	}
	for in, want := range cases {
		if got := normalizeFieldHeader(in); got != want {
			t.Errorf("normalizeFieldHeader(%q) = %q, want %q", in, got, want)
		}
	}
}

// buildXLSX construit un classeur avec une ligne de titre, l'en-tête donnée en
// ligne 2 et les lignes fournies ensuite.
func buildXLSX(t *testing.T, header []string, rows [][]any) []byte {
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

	for i, v := range header {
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

func slimRow(dossard any) []any {
	return []any{
		dossard, "", "Dupont", "Marie", "Femme", "Canicross court: Canicourt",
		"CFS", "",
		"Rex", "Labrador", "756098100771592",
		"03/06/2015", "Mâle",
		"Canivet CC", "59", "X", 25.0,
		"X", "X", "X",
		"FFSLC", "C001234",
		"marie@example.com", "", "2026-04-10T14:30:00Z",
	}
}

// Le format allégé doit produire les mêmes valeurs métier que le canonique :
// c'est le cas qui corrompait silencieusement les données avant le mapping
// par en-tête.
func TestParse_SlimFormat(t *testing.T) {
	data := buildXLSX(t, headerSlim, [][]any{slimRow(7)})

	parsed, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(parsed.Inscriptions) != 1 {
		t.Fatalf("got %d inscriptions", len(parsed.Inscriptions))
	}
	in := parsed.Inscriptions[0]
	if in.Dossard != 7 {
		t.Errorf("dossard = %d", in.Dossard)
	}
	if in.ChienPuceNormalisee != "756098100771592" {
		t.Errorf("puce = %q", in.ChienPuceNormalisee)
	}
	if in.ChienDateNaissance != "2015-06-03" {
		t.Errorf("chien dob = %q", in.ChienDateNaissance)
	}
	if in.ChienSexe != "Mâle" {
		t.Errorf("chien sexe = %q", in.ChienSexe)
	}
	if in.Club != "Canivet CC" {
		t.Errorf("club = %q", in.Club)
	}
	if in.Federation != "FFSLC" || in.Licence != "C001234" {
		t.Errorf("fédé/licence = %q / %q", in.Federation, in.Licence)
	}
	if in.Email != "marie@example.com" {
		t.Errorf("email = %q", in.Email)
	}
	if in.VaccinsValides != 1 || in.CertificatMedicalValide != 1 {
		t.Errorf("booléens: vac=%d cm=%d", in.VaccinsValides, in.CertificatMedicalValide)
	}
	// Champs absents du fichier : vides, pas décalés.
	if in.DateNaissance != "" || in.Ville != "" || in.Pays != "" {
		t.Errorf("champs absents non vides: dob=%q ville=%q pays=%q", in.DateNaissance, in.Ville, in.Pays)
	}
	if in.DateInscription.IsZero() {
		t.Error("date d'inscription non parsée")
	}
}

func TestParseWithOptions_ManualMapping(t *testing.T) {
	// En-têtes volontairement inconnus : seul le mapping manuel peut s'en sortir.
	header := []string{"col_a", "col_b", "col_c"}
	rows := [][]any{{"Durand", "Paul", "CaniVTT: Cani VTT"}}
	data := buildXLSX(t, header, rows)

	parsed, err := ParseWithOptions(data, Options{
		Mapping:      ColumnMapping{FieldNom: 0, FieldPrenom: 1, FieldCourse: 2},
		TempDossards: true,
	})
	if err != nil {
		t.Fatalf("ParseWithOptions: %v", err)
	}
	if len(parsed.Inscriptions) != 1 {
		t.Fatalf("got %d inscriptions", len(parsed.Inscriptions))
	}
	if parsed.MappingSource != SourceManual {
		t.Errorf("source = %q", parsed.MappingSource)
	}
	in := parsed.Inscriptions[0]
	if in.Nom != "Durand" || in.Prenom != "Paul" || in.CourseCode != "canivtt" {
		t.Errorf("mapping manuel: %+v", in)
	}
	if !in.DossardTemporaire {
		t.Error("dossard non marqué provisoire")
	}
}

func TestParseWithOptions_MappingIncomplet(t *testing.T) {
	data := buildXLSX(t, []string{"col_a"}, [][]any{{"Durand"}})
	_, err := ParseWithOptions(data, Options{Mapping: ColumnMapping{FieldNom: 0}})
	if !errors.Is(err, ErrMappingIncomplete) {
		t.Fatalf("err = %v, want ErrMappingIncomplete", err)
	}
}

func TestParse_NoDossard(t *testing.T) {
	data := buildXLSX(t, headerSlim, [][]any{slimRow(""), slimRow("")})

	if _, err := Parse(data); !errors.Is(err, ErrNoDossard) {
		t.Fatalf("Parse: err = %v, want ErrNoDossard", err)
	}

	parsed, err := ParseWithOptions(data, Options{TempDossards: true})
	if err != nil {
		t.Fatalf("ParseWithOptions: %v", err)
	}
	if got := len(parsed.Inscriptions); got != 2 {
		t.Fatalf("got %d inscriptions, want 2", got)
	}
	if parsed.MissingDossard != 2 {
		t.Errorf("missing_dossard = %d, want 2", parsed.MissingDossard)
	}
	if len(parsed.SkippedRows) != 0 {
		t.Errorf("lignes écartées: %+v", parsed.SkippedRows)
	}
}

func TestParse_DossardInvalideEcarte(t *testing.T) {
	data := buildXLSX(t, headerSlim, [][]any{slimRow(1), slimRow("abc")})

	parsed, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := len(parsed.Inscriptions); got != 1 {
		t.Fatalf("got %d inscriptions, want 1", got)
	}
	if len(parsed.SkippedRows) != 1 || parsed.SkippedRows[0].Row != 4 {
		t.Fatalf("lignes écartées = %+v", parsed.SkippedRows)
	}
}

func TestInspect_Slim(t *testing.T) {
	data := buildXLSX(t, headerSlim, [][]any{slimRow(""), slimRow(12)})

	ins, err := Inspect(data, nil)
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	if ins.SheetName != "Inscriptions" || ins.HeaderRow != 2 {
		t.Errorf("onglet=%q header_row=%d", ins.SheetName, ins.HeaderRow)
	}
	if ins.DataRows != 2 || ins.WithDossard != 1 || ins.WithoutDossard != 1 {
		t.Errorf("lignes=%d avec=%d sans=%d", ins.DataRows, ins.WithDossard, ins.WithoutDossard)
	}
	if ins.MappingSource != SourceHeader {
		t.Errorf("source = %q", ins.MappingSource)
	}
	if len(ins.Columns) != len(headerSlim) {
		t.Errorf("colonnes = %d, want %d", len(ins.Columns), len(headerSlim))
	}
	if ins.Columns[10].Field != string(FieldChienPuce) {
		t.Errorf("colonne K = %q, want chien_puce", ins.Columns[10].Field)
	}
	if len(ins.Preview) != 2 {
		t.Fatalf("aperçu = %d lignes", len(ins.Preview))
	}
	if ins.Preview[0]["chien_puce_ok"] != true {
		t.Errorf("aperçu puce: %+v", ins.Preview[0])
	}

	// Override : forcer la colonne Club sur le champ Région.
	override := ColumnMapping{FieldNom: 2, FieldPrenom: 3, FieldCourse: 5, FieldRegion: 13}
	ins2, err := Inspect(data, override)
	if err != nil {
		t.Fatalf("Inspect override: %v", err)
	}
	if ins2.MappingSource != SourceManual {
		t.Errorf("source override = %q", ins2.MappingSource)
	}
	if ins2.Columns[13].Field != string(FieldRegion) {
		t.Errorf("colonne N = %q, want region", ins2.Columns[13].Field)
	}
	if ins2.Columns[10].Field != "" {
		t.Errorf("colonne K devrait être ignorée, got %q", ins2.Columns[10].Field)
	}
}
