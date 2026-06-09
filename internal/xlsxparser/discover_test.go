//go:build discover

package xlsxparser

import (
	"fmt"
	"os"
	"testing"
)

// TestDiscoverXLS inspecte le fichier fixture réel et affiche un résumé.
// Exécution manuelle : go test -tags discover -run DiscoverXLS -v ./internal/xlsxparser
func TestDiscoverXLS(t *testing.T) {
	data, err := os.ReadFile("../../testdata/canicross-darleux.xls")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	t.Logf("file size: %d bytes", len(data))

	parsed, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	t.Logf("total inscriptions: %d", len(parsed.Inscriptions))
	t.Logf("courses uniques: %d", len(parsed.Courses))
	for _, c := range parsed.Courses {
		t.Logf("  course: code=%q label=%q full=%q", c.Code, c.Label, c.LabelFull)
	}
	if len(parsed.Inscriptions) > 0 {
		first := parsed.Inscriptions[0]
		t.Logf("first: dossard=%d nom=%q prenom=%q course=%q", first.Dossard, first.Nom, first.Prenom, first.CourseRaw)
		t.Logf("first chien: nom=%q race=%q puce_brute=%q puce_norm=%q dob=%q", first.ChienNom, first.ChienRace, first.ChienPuce, first.ChienPuceNormalisee, first.ChienDateNaissance)
		t.Logf("first misc: regle=%d montant=%.2f federation=%q licence=%q pays=%q", first.Regle, first.Montant, first.Federation, first.Licence, first.Pays)
	}

	// Statistiques puce.
	validPuce, invalidPuce := 0, 0
	for _, in := range parsed.Inscriptions {
		if in.ChienPuceNormalisee != "" {
			validPuce++
		} else if in.ChienPuce != "" {
			invalidPuce++
		}
	}
	fmt.Printf("STATS puces: %d valides (15 chiffres), %d invalides (non-conformes)\n", validPuce, invalidPuce)

	// Échantillonnage : distribution par course, quelques lignes "vides".
	byCourse := map[string]int{}
	for _, in := range parsed.Inscriptions {
		byCourse[in.CourseCode]++
	}
	fmt.Printf("\nSTATS par course:\n")
	for code, n := range byCourse {
		fmt.Printf("  %-25s %d lignes\n", code, n)
	}

	fmt.Printf("\nECHANTILLON 5 premières lignes:\n")
	for i := 0; i < 5 && i < len(parsed.Inscriptions); i++ {
		in := parsed.Inscriptions[i]
		fmt.Printf("  [%d] dossard=%d course=%q nom=%q prenom=%q chien=%q puce=%q licence=%q\n",
			i, in.Dossard, in.CourseCode, in.Nom, in.Prenom, in.ChienNom, in.ChienPuce, in.Licence)
	}
	fmt.Printf("\nECHANTILLON 5 dernières lignes:\n")
	for i := len(parsed.Inscriptions) - 5; i < len(parsed.Inscriptions); i++ {
		in := parsed.Inscriptions[i]
		fmt.Printf("  [%d] dossard=%d course=%q nom=%q prenom=%q chien=%q puce=%q licence=%q\n",
			i, in.Dossard, in.CourseCode, in.Nom, in.Prenom, in.ChienNom, in.ChienPuce, in.Licence)
	}

	fmt.Printf("\nECHANTILLON 5 lignes avec nom vide:\n")
	shown := 0
	for i, in := range parsed.Inscriptions {
		if in.Nom == "" && shown < 5 {
			fmt.Printf("  [%d] dossard=%d course=%q prenom=%q chien=%q puce=%q licence=%q\n",
				i, in.Dossard, in.CourseCode, in.Prenom, in.ChienNom, in.ChienPuce, in.Licence)
			shown++
		}
	}
}
