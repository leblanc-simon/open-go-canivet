package xlsxparser

import (
	"bytes"
	"testing"

	"github.com/xuri/excelize/v2"
)

// buildSampleXLSX génère un fichier XLSX en mémoire avec l'onglet "Inscriptions",
// l'en-tête en ligne 2 et quelques lignes de données.
func buildSampleXLSX(t *testing.T) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()

	sheet := "Inscriptions"
	idx, err := f.NewSheet(sheet)
	if err != nil {
		t.Fatal(err)
	}
	f.SetActiveSheet(idx)
	// Supprime la feuille par défaut.
	_ = f.DeleteSheet("Sheet1")

	header := []any{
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
	// Ligne 1 vide, ligne 2 en-tête, données à partir de la 3.
	for i, v := range header {
		cell, _ := excelize.CoordinatesToCellName(i+1, 2)
		_ = f.SetCellValue(sheet, cell, v)
	}

	rows := [][]any{
		{42, "", "Dupont", "Marie", "Femme", "Canicross court: Canicourt",
			"1990", "CFS", "",
			"Rex", "Labrador croisé", "756098100771592 CHE",
			"03/06/2015", "Mâle",
			"Canivet CC", "59", "X", 25.0,
			"X", "X", "X",
			"FFSLC", "C001234",
			"1 rue de la Gare", "", "59540", "Caudry", "france",
			"0612345678", "marie@example.com", "", "2026-04-10T14:30:00Z"},
		{43, "", "Martin", "Jean", "Homme", "CaniVTT: Cani VTT",
			"1985", "CHS", "",
			"Medor", "Staffordshire terrier américain", "967 000 010 557 210",
			"10/01/2018", "Mâle",
			"Canivet CC", "59", "X", 30.0,
			"X", "X", "X",
			"FFSLC", "L007811",
			"2 rue du Stade", "", "59540", "Caudry", "France",
			"0600000000", "jean@example.com", "", "2026-04-11T09:00:00Z"},
		{44, "", "Lefèvre", "Sophie", "Femme", "Canicross Benjamin: Canicross Benjamin",
			"2014", "CFB", "",
			"Snoopy", "Border Collie", "250269802012345",
			"15/05/2020", "Femelle",
			"Canivet CC", "59", "X", 10.0,
			"", "X", "X",
			"", "",
			"3 rue des Lilas", "", "59540", "Caudry", "FRANCE",
			"", "sophie@example.com", "Lefèvre Michel (None)", "2026-04-12T10:00:00Z"},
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

func TestParseXLSX_Sample(t *testing.T) {
	data := buildSampleXLSX(t)

	parsed, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got, want := len(parsed.Inscriptions), 3; got != want {
		t.Fatalf("got %d inscriptions, want %d", got, want)
	}

	// Dossard 42 : puce avec suffixe CHE → normalisée en 15 chiffres.
	in := parsed.Inscriptions[0]
	if in.Dossard != 42 {
		t.Errorf("dossard #1 = %d", in.Dossard)
	}
	if in.ChienPuceNormalisee != "756098100771592" {
		t.Errorf("puce normalisée = %q", in.ChienPuceNormalisee)
	}
	if in.ChienPuce != "756098100771592 CHE" {
		t.Errorf("puce brute = %q", in.ChienPuce)
	}
	if in.Pays != "France" {
		t.Errorf("pays = %q", in.Pays)
	}
	if in.CourseCode != "canicourt" {
		t.Errorf("course_code = %q", in.CourseCode)
	}
	if in.ChienDateNaissance != "2015-06-03" {
		t.Errorf("chien_date_naissance = %q", in.ChienDateNaissance)
	}
	if in.Regle != 1 || in.LicenceValidee != 1 || in.CertificatMedicalValide != 1 {
		t.Errorf("booléens: regle=%d lv=%d cm=%d", in.Regle, in.LicenceValidee, in.CertificatMedicalValide)
	}

	// Dossard 43 : puce avec espaces → normalisée.
	if parsed.Inscriptions[1].ChienPuceNormalisee != "967000010557210" {
		t.Errorf("puce 2 = %q", parsed.Inscriptions[1].ChienPuceNormalisee)
	}

	// Dossard 44 : benjamin, licence vide.
	if parsed.Inscriptions[2].Categorie != "CFB" {
		t.Errorf("catégorie = %q", parsed.Inscriptions[2].Categorie)
	}
	if parsed.Inscriptions[2].Accompagnateur != "Lefèvre Michel (None)" {
		t.Errorf("accompagnateur = %q", parsed.Inscriptions[2].Accompagnateur)
	}

	// Courses extraites : 3 uniques.
	if got, want := len(parsed.Courses), 3; got != want {
		t.Fatalf("got %d courses, want %d", got, want)
	}
}

func TestParse_UnknownFormat(t *testing.T) {
	_, err := Parse([]byte("garbage"))
	if err != ErrUnknownFormat {
		t.Fatalf("want ErrUnknownFormat, got %v", err)
	}
}
