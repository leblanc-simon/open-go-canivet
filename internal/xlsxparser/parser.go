package xlsxparser

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ParsedInscription est le résultat brut du parsing d'une ligne, prêt à être
// inséré/updaté par le merge. Les normalisations (puce, pays, course_code,
// booléens, dates) sont déjà appliquées.
type ParsedInscription struct {
	Dossard                 int
	Puce                    string
	Nom                     string
	Prenom                  string
	Genre                   string
	CourseRaw               string
	CourseCode              string
	CourseLabel             string
	DateNaissance           string
	Categorie               string
	CategorieHandisport     string
	ChienNom                string
	ChienRace               string
	ChienPuce               string
	ChienPuceNormalisee     string
	ChienDateNaissance      string
	ChienSexe               string
	Club                    string
	Region                  string
	Regle                   int
	Montant                 float64
	LicenceValidee          int
	CertificatMedicalValide int
	VaccinsValides          int
	Federation              string
	Licence                 string
	Adresse                 string
	Additional              string
	CodePostal              string
	Ville                   string
	Pays                    string
	Telephone               string
	Email                   string
	Accompagnateur          string
	DateInscription         time.Time
}

// ParsedFile est le résultat global d'un fichier : inscriptions + courses uniques.
type ParsedFile struct {
	Inscriptions []ParsedInscription
	Courses      []CourseEntry // déduit de la colonne F, unique par code
}

type CourseEntry struct {
	Code      string
	Label     string
	LabelFull string
}

var (
	ErrUnknownFormat = errors.New("format de fichier non reconnu (XLSX ou XLS attendu)")
	ErrSheetMissing  = errors.New("onglet 'Inscriptions' introuvable")
	ErrHeaderInvalid = errors.New("en-tête invalide : 'Dossard' attendu en A2")
)

const (
	magicXLSX = "PK\x03\x04"
	magicXLS  = "\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1"
)

// Parse détecte le format par les magic bytes et délègue au parser approprié.
func Parse(data []byte) (*ParsedFile, error) {
	switch {
	case bytes.HasPrefix(data, []byte(magicXLSX)):
		return parseXLSX(data)
	case bytes.HasPrefix(data, []byte(magicXLS)):
		return parseXLS(data)
	default:
		return nil, ErrUnknownFormat
	}
}

// rowToInscription transforme une ligne brute (slice de cellules texte) en ParsedInscription.
// Tolère les lignes plus courtes que 32 colonnes. Renvoie false si la ligne est vide (pas de dossard).
func rowToInscription(row []string) (ParsedInscription, bool, error) {
	cell := func(i int) string {
		if i >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[i])
	}

	dossardStr := cell(0)
	if dossardStr == "" {
		return ParsedInscription{}, false, nil
	}
	dossard, err := strconv.Atoi(dossardStr)
	if err != nil {
		return ParsedInscription{}, false, fmt.Errorf("dossard invalide %q: %w", dossardStr, err)
	}

	courseRaw := cell(5)
	courseCode, courseLabel, courseFull := ParseCourse(courseRaw)

	chienPuceBrut := cell(11)
	chienPuceNormalisee := NormalizePuce(chienPuceBrut)

	montant := 0.0
	if m := strings.TrimSpace(cell(17)); m != "" {
		m = strings.ReplaceAll(m, ",", ".")
		if v, err := strconv.ParseFloat(m, 64); err == nil {
			montant = v
		}
	}

	return ParsedInscription{
		Dossard:                 dossard,
		Puce:                    cell(1),
		Nom:                     cell(2),
		Prenom:                  cell(3),
		Genre:                   cell(4),
		CourseRaw:               courseFull,
		CourseCode:              courseCode,
		CourseLabel:             courseLabel,
		DateNaissance:           cell(6),
		Categorie:               cell(7),
		CategorieHandisport:     cell(8),
		ChienNom:                cell(9),
		ChienRace:               cell(10),
		ChienPuce:               chienPuceBrut,
		ChienPuceNormalisee:     chienPuceNormalisee,
		ChienDateNaissance:      ParseDogDOB(cell(12)),
		ChienSexe:               cell(13),
		Club:                    cell(14),
		Region:                  cell(15),
		Regle:                   NormalizeBool(cell(16)),
		Montant:                 montant,
		LicenceValidee:          NormalizeBool(cell(18)),
		CertificatMedicalValide: NormalizeBool(cell(19)),
		VaccinsValides:          NormalizeBool(cell(20)),
		Federation:              cell(21),
		Licence:                 cell(22),
		Adresse:                 cell(23),
		Additional:              cell(24),
		CodePostal:              cell(25),
		Ville:                   cell(26),
		Pays:                    TitleCasePays(cell(27)),
		Telephone:               cell(28),
		Email:                   cell(29),
		Accompagnateur:          cell(30),
		DateInscription:         ParseInscriptionDate(cell(31)),
	}, true, nil
}

// buildCourses extrait la liste unique de courses vues dans les inscriptions,
// dans l'ordre d'apparition (stable).
func buildCourses(items []ParsedInscription) []CourseEntry {
	seen := map[string]bool{}
	out := make([]CourseEntry, 0)
	for _, it := range items {
		if it.CourseCode == "" || seen[it.CourseCode] {
			continue
		}
		seen[it.CourseCode] = true
		out = append(out, CourseEntry{
			Code:      it.CourseCode,
			Label:     it.CourseLabel,
			LabelFull: it.CourseRaw,
		})
	}
	return out
}
