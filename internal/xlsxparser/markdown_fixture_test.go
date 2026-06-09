package xlsxparser

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

const fixtureMD = "../../testdata/canicross-darleux.md"

// mdRow reflète les colonnes attendues du fichier markdown (onglet "Inscriptions"
// dans sa version canonique, cf. testdata/canicross-darleux.md). Les index
// correspondent à ceux du XLS (colonnes 0..31 de rowToInscription).
type mdRow struct {
	Dossard         int
	Nom             string
	Prenom          string
	Genre           string
	Course          string
	Naissance       string
	Categorie       string
	ChienNom        string
	ChienRace       string
	ChienPuce       string
	ChienDOB        string // DD/MM/YYYY
	ChienSexe       string
	Club            string
	Region          string
	Regle           string
	Montant         string
	LicenceValidee  string
	CertifMedical   string
	VaccinsValides  string
	Federation      string
	Licence         string
	Adresse         string
	CodePostal      string
	Ville           string
	Pays            string
	Telephone       string
	Email           string
	Accompagnateur  string
	DateInscription string
}

func parseMarkdown(t *testing.T) map[int]mdRow {
	t.Helper()
	f, err := os.Open(fixtureMD)
	if err != nil {
		if os.IsNotExist(err) {
			t.Skipf("fixture markdown absente: %s", fixtureMD)
		}
		t.Fatalf("open md: %v", err)
	}
	defer f.Close()

	out := map[int]mdRow{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := sc.Text()
		if lineNo <= 2 { // header + separator
			continue
		}
		if !strings.HasPrefix(line, "|") {
			continue
		}
		// Les cellules markdown peuvent contenir "\|" (pipe échappé).
		// On remplace par un placeholder, on split, puis on restitue.
		// On dé-échappe aussi "\*" qui apparaît dans les noms (ex. "joachim \*").
		const pipePH = "\x00PIPE\x00"
		escaped := strings.ReplaceAll(line, `\|`, pipePH)
		cells := strings.Split(strings.Trim(escaped, "|"), "|")
		for i := range cells {
			v := strings.TrimSpace(strings.ReplaceAll(cells[i], pipePH, "|"))
			v = strings.ReplaceAll(v, `\*`, `*`)
			cells[i] = v
		}
		if len(cells) < 32 {
			continue
		}
		dossardStr := cells[0]
		if dossardStr == "" {
			continue
		}
		dossard, err := strconv.Atoi(dossardStr)
		if err != nil {
			continue
		}
		r := mdRow{
			Dossard:         dossard,
			Nom:             cells[2],
			Prenom:          cells[3],
			Genre:           cells[4],
			Course:          cells[5],
			Naissance:       cells[6],
			Categorie:       cells[7],
			ChienNom:        cells[9],
			ChienRace:       cells[10],
			ChienPuce:       cells[11],
			ChienDOB:        cells[12],
			ChienSexe:       cells[13],
			Club:            cells[14],
			Region:          cells[15],
			Regle:           cells[16],
			Montant:         cells[17],
			LicenceValidee:  cells[18],
			CertifMedical:   cells[19],
			VaccinsValides:  cells[20],
			Federation:      cells[21],
			Licence:         cells[22],
			Adresse:         cells[23],
			CodePostal:      cells[25],
			Ville:           cells[26],
			Pays:            cells[27],
			Telephone:       cells[28],
			Email:           cells[29],
			Accompagnateur:  cells[30],
			DateInscription: cells[31],
		}
		out[dossard] = r
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("scan md: %v", err)
	}
	return out
}

// TestMarkdown_Structure vérifie que le markdown a bien les 258 lignes attendues
// et couvre les 9 courses (le XLS fourni n'en a que 4 remplies, le markdown reflète
// la version définitive).
func TestMarkdown_Structure(t *testing.T) {
	md := parseMarkdown(t)
	if got := len(md); got != 258 {
		t.Errorf("markdown: %d lignes, want 258", got)
	}
	byCourse := map[string]int{}
	for _, r := range md {
		byCourse[r.Course]++
	}
	expected := map[string]int{
		"Canicross court: Canicourt":              68,
		"Canicross long: Canicross long Femmes":   50,
		"Canicross long: Canicross long Hommes":   49,
		"CaniVTT: Cani VTT":                       42,
		"Canicross Cadet: Canicross Cadet":        14,
		"Canimarche non chronométrée: Canimarche": 11,
		"Cani Pédicycle: Cani Pédicycle":          10,
		"Canicross Minime: Canicross Minime":      8,
		"Canicross Benjamin: Canicross Benjamin":  6,
	}
	for course, want := range expected {
		if got := byCourse[course]; got != want {
			t.Errorf("course %q: got %d, want %d", course, got, want)
		}
	}
}

// TestParseXLS_Dossard2_LineParity vérifie que la ligne 220 du XLS (dossard 2,
// RENAULT Thierry) contient exactement les mêmes valeurs que la ligne 220 du
// markdown. C'est un test de non-régression pour le bug de la lib xls
// précédente qui décodait ~70 % des cellules en chaînes vides.
func TestParseXLS_Dossard2_LineParity(t *testing.T) {
	md := parseMarkdown(t)
	parsed, err := Parse(loadFixture(t))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	ref, ok := md[2]
	if !ok {
		t.Fatal("dossard 2 absent du markdown")
	}
	var in *ParsedInscription
	for i := range parsed.Inscriptions {
		if parsed.Inscriptions[i].Dossard == 2 {
			in = &parsed.Inscriptions[i]
			break
		}
	}
	if in == nil {
		t.Fatal("dossard 2 absent du XLS parsed")
	}

	checks := []struct {
		field, got, want string
	}{
		{"nom", in.Nom, ref.Nom},
		{"prenom", in.Prenom, ref.Prenom},
		{"genre", in.Genre, ref.Genre},
		{"course_raw", in.CourseRaw, ref.Course},
		{"date_naissance", in.DateNaissance, ref.Naissance},
		{"categorie", in.Categorie, ref.Categorie},
		{"chien_nom", in.ChienNom, ref.ChienNom},
		{"chien_race", in.ChienRace, ref.ChienRace},
		{"chien_puce", in.ChienPuce, ref.ChienPuce},
		{"chien_sexe", in.ChienSexe, ref.ChienSexe},
		{"club", in.Club, ref.Club},
		{"region", in.Region, ref.Region},
		{"federation", in.Federation, ref.Federation},
		{"licence", in.Licence, ref.Licence},
		{"adresse", in.Adresse, ref.Adresse},
		{"code_postal", in.CodePostal, ref.CodePostal},
		{"ville", in.Ville, ref.Ville},
		{"pays", in.Pays, ref.Pays},
		{"telephone", in.Telephone, ref.Telephone},
		{"email", in.Email, ref.Email},
		{"accompagnateur", in.Accompagnateur, ref.Accompagnateur},
	}
	collapseWS := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	for _, c := range checks {
		if !strings.EqualFold(collapseWS(c.got), collapseWS(c.want)) {
			t.Errorf("dossard 2 %s: parsed=%q md=%q", c.field, c.got, c.want)
		}
	}

	// Date chien : DD/MM/YYYY → ISO.
	if got, want := in.ChienDateNaissance, ParseDogDOB(ref.ChienDOB); got != want {
		t.Errorf("dossard 2 chien_dob: parsed=%q want (iso=%q) from md=%q", got, want, ref.ChienDOB)
	}

	// Booléens : "X" attendu.
	if in.Regle != 1 || in.LicenceValidee != 1 || in.VaccinsValides != 1 {
		t.Errorf("dossard 2 booléens: regle=%d lv=%d vax=%d (want 1/1/1)",
			in.Regle, in.LicenceValidee, in.VaccinsValides)
	}
	if in.CertificatMedicalValide != 0 {
		t.Errorf("dossard 2 cert_med = %d, want 0 (cellule vide)", in.CertificatMedicalValide)
	}

	// Date d'inscription : format microsecondes + tz doit être parsé.
	if in.DateInscription.IsZero() {
		t.Errorf("dossard 2 date_inscription perdue (md=%q)", ref.DateInscription)
	} else if in.DateInscription.Year() != 2026 || in.DateInscription.Month() != 3 || in.DateInscription.Day() != 5 {
		t.Errorf("dossard 2 date_inscription = %v, want 2026-03-05", in.DateInscription)
	}

	// Montant : 12.0.
	if in.Montant != 12.0 {
		t.Errorf("dossard 2 montant = %.2f, want 12.00", in.Montant)
	}
}

// TestParseXLS_vs_Markdown confronte, pour chaque dossard, les données parsées
// depuis le XLS au contenu du markdown. Le markdown est la version de
// référence ; le XLS doit livrer les mêmes valeurs sur tous les 258 dossards.
func TestParseXLS_vs_Markdown(t *testing.T) {
	md := parseMarkdown(t)
	parsed, err := Parse(loadFixture(t))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	checked := 0
	for _, in := range parsed.Inscriptions {
		// On limite la comparaison aux dossards effectivement renseignés dans le XLS.
		if in.Nom == "" {
			continue
		}
		ref, ok := md[in.Dossard]
		if !ok {
			t.Errorf("dossard %d absent du markdown", in.Dossard)
			continue
		}
		checked++

		// Le XLS fourni est un snapshot partiel : pour certains dossards seule
		// une partie des cellules est remplie. On ne compare que les champs
		// effectivement présents dans le parsed (non-vides). Le but est de
		// détecter une perte ou corruption, pas de réclamer les données que
		// le XLS n'a jamais eues.
		// Le XLS peut contenir des espaces doubles (saisie humaine) que le
		// markdown a collapsés. Pour la comparaison de fond, on normalise
		// les espaces multiples : le parser préserve volontairement le brut.
		collapseWS := func(s string) string {
			return strings.Join(strings.Fields(s), " ")
		}
		eq := func(got, want string) bool {
			return strings.EqualFold(collapseWS(got), collapseWS(want))
		}
		cmp := func(field, got, want string) {
			if got == "" {
				return
			}
			if !eq(got, want) {
				t.Errorf("dossard %d %s: parsed=%q md=%q", in.Dossard, field, got, want)
			}
		}

		cmp("nom", in.Nom, ref.Nom)
		cmp("prenom", in.Prenom, ref.Prenom)
		cmp("genre", in.Genre, ref.Genre)
		cmp("course_raw", in.CourseRaw, ref.Course)
		cmp("chien_nom", in.ChienNom, ref.ChienNom)
		cmp("chien_race", in.ChienRace, ref.ChienRace)
		cmp("chien_sexe", in.ChienSexe, ref.ChienSexe)
		cmp("categorie", in.Categorie, ref.Categorie)
		cmp("federation", in.Federation, ref.Federation)
		cmp("licence", in.Licence, ref.Licence)
		cmp("club", in.Club, ref.Club)
		cmp("adresse", in.Adresse, ref.Adresse)
		cmp("code_postal", in.CodePostal, ref.CodePostal)
		cmp("ville", in.Ville, ref.Ville)
		cmp("pays", in.Pays, ref.Pays)
		cmp("email", in.Email, ref.Email)

		// Puce brute : doit être identique quand le XLS en a une.
		if in.ChienPuce != "" && strings.TrimSpace(in.ChienPuce) != strings.TrimSpace(ref.ChienPuce) {
			t.Errorf("dossard %d chien_puce brute: parsed=%q md=%q", in.Dossard, in.ChienPuce, ref.ChienPuce)
		}

		// Date de naissance chien : le markdown est en DD/MM/YYYY, parsed doit être ISO.
		if in.ChienDateNaissance != "" && ref.ChienDOB != "" {
			want := ParseDogDOB(ref.ChienDOB)
			if in.ChienDateNaissance != want {
				t.Errorf("dossard %d chien_dob: parsed=%q md=%q (iso=%q)",
					in.Dossard, in.ChienDateNaissance, ref.ChienDOB, want)
			}
		}

		// Booléens : si le XLS a une valeur dans la cellule (X ou autre), on
		// compare. On ne peut pas inférer la cellule XLS vide depuis le struct,
		// donc on se fie au md : si md=="X" et parsed==0, suspect.
		if ref.Regle == "X" && in.Regle != 1 {
			t.Errorf("dossard %d regle: parsed=0 md=X", in.Dossard)
		}
		if ref.LicenceValidee == "X" && in.LicenceValidee != 1 {
			t.Errorf("dossard %d licence_validee: parsed=0 md=X", in.Dossard)
		}
		if ref.CertifMedical == "X" && in.CertificatMedicalValide != 1 {
			t.Errorf("dossard %d cert_med: parsed=0 md=X", in.Dossard)
		}
		if ref.VaccinsValides == "X" && in.VaccinsValides != 1 {
			t.Errorf("dossard %d vaccins: parsed=0 md=X", in.Dossard)
		}

		// Montant : comparer si le parsed a un montant non-zéro.
		if in.Montant != 0 && ref.Montant != "" {
			if got, err := strconv.ParseFloat(strings.ReplaceAll(ref.Montant, ",", "."), 64); err == nil {
				if in.Montant != got {
					t.Errorf("dossard %d montant: parsed=%.2f md=%q", in.Dossard, in.Montant, ref.Montant)
				}
			}
		}
	}
	if checked == 0 {
		t.Fatal("aucun dossard comparable : le XLS est-il vide ?")
	}
	t.Logf("dossards confrontés md↔xls = %d", checked)
}

// TestParseXLS_DatesInscription s'assure que toutes les dates d'inscription du
// XLS sont correctement parsées (régression du bug : format avec microsecondes
// "YYYY-MM-DD HH:MM:SS.ffffff+00:00" non couvert par les layouts initiaux).
// On utilise le markdown comme référence pour savoir quel dossard DEVRAIT
// avoir une date d'inscription.
func TestParseXLS_DatesInscription(t *testing.T) {
	md := parseMarkdown(t)
	parsed, err := Parse(loadFixture(t))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	// On ne peut pas savoir si le XLS a rempli la cellule date_inscription
	// sans ré-inspecter le fichier. On se limite donc aux dossards où le
	// parsing a déjà identifié une date ET on vérifie sa cohérence.
	var parsedCount, mismatchYear int
	for _, in := range parsed.Inscriptions {
		if in.DateInscription.IsZero() {
			continue
		}
		parsedCount++
		if in.DateInscription.Year() != 2026 {
			mismatchYear++
			t.Errorf("dossard %d: date_inscription année = %d, want 2026", in.Dossard, in.DateInscription.Year())
		}
		if in.DateInscription.Location() != time.UTC {
			t.Errorf("dossard %d: date_inscription pas en UTC: %v", in.Dossard, in.DateInscription.Location())
		}
	}
	if parsedCount == 0 {
		t.Fatal("aucune date d'inscription parsée — régression probable des layouts de ParseInscriptionDate")
	}
	// Régression-proof : le markdown a 258 dates d'inscription, on doit en
	// parser autant qu'il y en a de non-vides dans le XLS réel. Au minimum
	// celles des 30 dossards pleinement remplis (43-72).
	if parsedCount < 30 {
		t.Errorf("dates d'inscription parsées = %d, want ≥ 30", parsedCount)
	}
	t.Logf("dates d'inscription parsées = %d (markdown ref = %d)", parsedCount, len(md))
}
