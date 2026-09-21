package xlsxparser

import (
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
	DossardTemporaire       bool
	SourceRow               int // ligne 1-based dans le fichier, pour les messages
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
	Inscriptions   []ParsedInscription
	Courses        []CourseEntry // déduit de la colonne course, unique par code
	Mapping        ColumnMapping
	MappingSource  DetectionSource
	SkippedRows    []SkippedRow
	MissingDossard int // lignes retenues sans dossard dans le fichier
}

// SkippedRow décrit une ligne écartée à l'import et pourquoi.
type SkippedRow struct {
	Row    int    `json:"row"`
	Reason string `json:"reason"`
}

type CourseEntry struct {
	Code      string
	Label     string
	LabelFull string
}

// Options pilote le parsing : mapping explicite (sinon détection) et
// attribution de dossards provisoires aux lignes qui n'en portent pas.
type Options struct {
	Mapping      ColumnMapping
	TempDossards bool
}

var (
	ErrUnknownFormat = errors.New("format de fichier non reconnu (XLSX ou XLS attendu)")
	ErrSheetMissing  = errors.New("onglet 'Inscriptions' introuvable")
	ErrHeaderInvalid = errors.New("en-tête introuvable : aucune colonne reconnue")
	ErrNoDossard     = errors.New("aucun dossard dans le fichier : activer les dossards provisoires ou corriger l'export")
)

const (
	magicXLSX = "PK\x03\x04"
	magicXLS  = "\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1"
)

// Parse lit un fichier avec détection automatique du mapping et exige que les
// dossards soient présents.
func Parse(data []byte) (*ParsedFile, error) {
	return ParseWithOptions(data, Options{})
}

// ParseWithOptions lit un fichier en appliquant le mapping fourni (ou celui
// détecté à partir des en-têtes). Les lignes sans dossard sont écartées, sauf
// si TempDossards est actif : elles sont alors marquées pour recevoir un
// numéro provisoire (attribué par AssignTempDossards, qui a accès à la DB).
func ParseWithOptions(data []byte, opts Options) (*ParsedFile, error) {
	sheet, err := readSheet(data)
	if err != nil {
		return nil, err
	}

	mapping := opts.Mapping
	source := SourceManual
	if len(mapping) == 0 {
		d := DetectMapping(sheet.Header())
		mapping, source = d.Mapping, d.Source
	}
	mapping = mapping.Sanitize()
	if err := mapping.Validate(); err != nil {
		return nil, err
	}

	out := make([]ParsedInscription, 0, len(sheet.Rows))
	var skipped []SkippedRow
	missing := 0

	for i, row := range sheet.DataRows() {
		lineNo := sheet.HeaderRow + 2 + i // 1-based dans le fichier
		if isBlankRow(row) {
			continue
		}
		parsed, err := rowToInscription(row, mapping)
		if err != nil {
			skipped = append(skipped, SkippedRow{Row: lineNo, Reason: err.Error()})
			continue
		}
		if parsed.Nom == "" && parsed.Prenom == "" {
			skipped = append(skipped, SkippedRow{Row: lineNo, Reason: "nom et prénom vides"})
			continue
		}
		if parsed.Dossard == 0 {
			if !opts.TempDossards {
				skipped = append(skipped, SkippedRow{Row: lineNo, Reason: "dossard absent"})
				continue
			}
			parsed.DossardTemporaire = true
			missing++
		}
		parsed.SourceRow = lineNo
		out = append(out, parsed)
	}

	if len(out) == 0 && missing == 0 && len(skipped) > 0 {
		allNoDossard := true
		for _, s := range skipped {
			if s.Reason != "dossard absent" {
				allNoDossard = false
				break
			}
		}
		if allNoDossard {
			return nil, ErrNoDossard
		}
	}

	return &ParsedFile{
		Inscriptions:   out,
		Courses:        buildCourses(out),
		Mapping:        mapping,
		MappingSource:  source,
		SkippedRows:    skipped,
		MissingDossard: missing,
	}, nil
}

// rowToInscription transforme une ligne brute en ParsedInscription selon le
// mapping. Les colonnes hors de la ligne ou non mappées donnent une valeur vide.
func rowToInscription(row []string, m ColumnMapping) (ParsedInscription, error) {
	cell := func(k FieldKey) string {
		idx, ok := m[k]
		if !ok || idx < 0 || idx >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[idx])
	}

	dossard := 0
	if s := cell(FieldDossard); s != "" {
		v, err := strconv.Atoi(s)
		if err != nil {
			return ParsedInscription{}, fmt.Errorf("dossard invalide %q", s)
		}
		dossard = v
	}

	courseCode, courseLabel, courseFull := ParseCourse(cell(FieldCourse))
	chienPuceBrut := cell(FieldChienPuce)

	montant := 0.0
	if s := cell(FieldMontant); s != "" {
		if v, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", "."), 64); err == nil {
			montant = v
		}
	}

	return ParsedInscription{
		Dossard:                 dossard,
		Puce:                    cell(FieldPuce),
		Nom:                     cell(FieldNom),
		Prenom:                  cell(FieldPrenom),
		Genre:                   cell(FieldGenre),
		CourseRaw:               courseFull,
		CourseCode:              courseCode,
		CourseLabel:             courseLabel,
		DateNaissance:           cell(FieldDateNaissance),
		Categorie:               cell(FieldCategorie),
		CategorieHandisport:     cell(FieldCategorieHandisport),
		ChienNom:                cell(FieldChienNom),
		ChienRace:               cell(FieldChienRace),
		ChienPuce:               chienPuceBrut,
		ChienPuceNormalisee:     NormalizePuce(chienPuceBrut),
		ChienDateNaissance:      ParseDogDOB(cell(FieldChienDateNaissance)),
		ChienSexe:               cell(FieldChienSexe),
		Club:                    cell(FieldClub),
		Region:                  cell(FieldRegion),
		Regle:                   NormalizeBool(cell(FieldRegle)),
		Montant:                 montant,
		LicenceValidee:          NormalizeBool(cell(FieldLicenceValidee)),
		CertificatMedicalValide: NormalizeBool(cell(FieldCertificatMedical)),
		VaccinsValides:          NormalizeBool(cell(FieldVaccinsValides)),
		Federation:              cell(FieldFederation),
		Licence:                 cell(FieldLicence),
		Adresse:                 cell(FieldAdresse),
		Additional:              cell(FieldAdditional),
		CodePostal:              cell(FieldCodePostal),
		Ville:                   cell(FieldVille),
		Pays:                    TitleCasePays(cell(FieldPays)),
		Telephone:               cell(FieldTelephone),
		Email:                   cell(FieldEmail),
		Accompagnateur:          cell(FieldAccompagnateur),
		DateInscription:         ParseInscriptionDate(cell(FieldDateInscription)),
	}, nil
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
