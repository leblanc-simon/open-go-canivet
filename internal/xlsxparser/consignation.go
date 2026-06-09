package xlsxparser

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

// ConsignationRow — ligne issue de l'onglet 1 (pénalités générales) ou 4
// (incivilités) du cahier de consignation. Cible : consignation_register.
type ConsignationRow struct {
	DateFait     string // ISO YYYY-MM-DD (vide si inconnue)
	Nom          string
	Prenom       string
	Licence      string // brut ; vide si "Non licencié" / vide
	ChienNom     string
	ChienPuce    string // 15 chiffres si normalisable, sinon brut
	Severite     string // rappel|avertissement|dsq|incivilite|violence|refus_controle
	Nature       string // texte libre (penalite + occurrence si dispo)
	Evenement    string // libellé course
	Notes        string // commentaire
	SourceSheet  string // pour traçabilité / debug
	SourceRowNum int    // 1-based dans l'onglet
}

// BitingDogRow — ligne issue de l'onglet 3 (chiens mordeurs). Cible : biting_dogs.
type BitingDogRow struct {
	DateConstat        string
	ProprietaireNom    string
	ProprietairePrenom string
	Licence            string
	ChienNom           string
	ChienPuce          string // doit être 15 chiffres, sinon ligne ignorée
	Penalite           string
	Notes              string
	SourceRowNum       int
}

// ParsedConsignation — résultat du parsing complet du cahier.
type ParsedConsignation struct {
	Penalties   []ConsignationRow // onglet 1 → severite mappé depuis "Penalite"
	Incivilites []ConsignationRow // onglet 4 → severite ∈ {incivilite,violence,refus_controle}
	Biting      []BitingDogRow    // onglet 3 → biting_dogs
	Warnings    []string          // erreurs non bloquantes (en-tête inattendu, lignes ignorées avec puce invalide…)
}

const (
	sheetPenalties   = "ConsPen_all_pénalités"
	sheetBiting      = "Suivi_pénalités_chiens_mordeurs"
	sheetIncivilites = "Suivi_incivilités_maltraitances"
)

// ParseCahierConsignation lit le XLSX entier et renvoie les trois listes
// structurées. Les onglets manquants déclenchent un warning, pas une erreur :
// le cahier officiel doit en avoir 5, mais un fichier d'export partiel reste
// utilisable.
func ParseCahierConsignation(data []byte) (*ParsedConsignation, error) {
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("ouverture xlsx: %w", err)
	}
	defer f.Close()

	out := &ParsedConsignation{}
	known := make(map[string]bool)
	for _, name := range f.GetSheetList() {
		known[name] = true
	}

	if known[sheetPenalties] {
		rows, warns, err := parsePenaltiesSheet(f, sheetPenalties)
		if err != nil {
			return nil, err
		}
		out.Penalties = rows
		out.Warnings = append(out.Warnings, warns...)
	} else {
		out.Warnings = append(out.Warnings, fmt.Sprintf("onglet %q absent", sheetPenalties))
	}

	if known[sheetBiting] {
		rows, warns, err := parseBitingSheet(f, sheetBiting)
		if err != nil {
			return nil, err
		}
		out.Biting = rows
		out.Warnings = append(out.Warnings, warns...)
	} else {
		out.Warnings = append(out.Warnings, fmt.Sprintf("onglet %q absent", sheetBiting))
	}

	if known[sheetIncivilites] {
		rows, warns, err := parseIncivilitesSheet(f, sheetIncivilites)
		if err != nil {
			return nil, err
		}
		out.Incivilites = rows
		out.Warnings = append(out.Warnings, warns...)
	} else {
		out.Warnings = append(out.Warnings, fmt.Sprintf("onglet %q absent", sheetIncivilites))
	}

	return out, nil
}

// parsePenaltiesSheet — onglet 1, 13 colonnes.
// Header attendu (row 1) : Date course | Nom course | Region FFSLC | Nom juge principal |
// Organisateur | NOM | PRENOM | Licence FSLC | Nom chien | Puce chien |
// Occurrence | Penalite | Commentaire
func parsePenaltiesSheet(f *excelize.File, sheet string) ([]ConsignationRow, []string, error) {
	raw, err := f.GetRows(sheet, excelize.Options{RawCellValue: true})
	if err != nil {
		return nil, nil, fmt.Errorf("lecture %s: %w", sheet, err)
	}
	if len(raw) < 2 {
		return nil, []string{fmt.Sprintf("onglet %q vide", sheet)}, nil
	}
	header := raw[0]
	idx := headerIndex(header)
	getCol := func(row []string, candidates ...string) string {
		for _, c := range candidates {
			if i, ok := idx[normalizeHeader(c)]; ok && i < len(row) {
				return strings.TrimSpace(row[i])
			}
		}
		return ""
	}

	var out []ConsignationRow
	var warns []string
	for i := 1; i < len(raw); i++ {
		row := raw[i]
		if len(row) == 0 {
			continue
		}
		nom := getCol(row, "nom")
		prenom := getCol(row, "prenom")
		if nom == "" && prenom == "" {
			continue
		}
		penalite := getCol(row, "penalite", "pénalité")
		occurrence := getCol(row, "occurrence")
		commentaire := getCol(row, "commentaire", "commentaires")
		nature := penalite
		if occurrence != "" && occurrence != "1" {
			nature = fmt.Sprintf("%s (occurrence %s)", penalite, occurrence)
		}
		if nature == "" {
			nature = commentaire
		}
		if strings.TrimSpace(nature) == "" {
			warns = append(warns, fmt.Sprintf("ligne %d (%s) : aucune pénalité, ignorée", i+1, sheet))
			continue
		}
		puceRaw := getCol(row, "puce chien", "puce")
		out = append(out, ConsignationRow{
			DateFait:     parseExcelDate(getCol(row, "date course", "date constat", "date du constat initial")),
			Nom:          nom,
			Prenom:       prenom,
			Licence:      cleanLicence(getCol(row, "licence fslc", "licence ffslc", "licence")),
			ChienNom:     getCol(row, "nom chien", "chien"),
			ChienPuce:    normalizeOrRawPuce(puceRaw),
			Severite:     mapSeverityPenalty(penalite),
			Nature:       nature,
			Evenement:    getCol(row, "nom course"),
			Notes:        commentaire,
			SourceSheet:  sheet,
			SourceRowNum: i + 1,
		})
	}
	return out, warns, nil
}

// parseBitingSheet — onglet 3, 13 colonnes (3 dernières = volet disciplinaire FFSLC, ignorées).
// Header : Date du constat initial | Nom | Prénom | Discipline | Licence | Puce |
// Penalité | Chien | Numéro de puce | Commentaires | (FFSLC × 3)
func parseBitingSheet(f *excelize.File, sheet string) ([]BitingDogRow, []string, error) {
	raw, err := f.GetRows(sheet, excelize.Options{RawCellValue: true})
	if err != nil {
		return nil, nil, fmt.Errorf("lecture %s: %w", sheet, err)
	}
	if len(raw) < 2 {
		return nil, []string{fmt.Sprintf("onglet %q vide", sheet)}, nil
	}
	header := raw[0]
	idx := headerIndex(header)
	getCol := func(row []string, candidates ...string) string {
		for _, c := range candidates {
			if i, ok := idx[normalizeHeader(c)]; ok && i < len(row) {
				return strings.TrimSpace(row[i])
			}
		}
		return ""
	}

	var out []BitingDogRow
	var warns []string
	for i := 1; i < len(raw); i++ {
		row := raw[i]
		if len(row) == 0 {
			continue
		}
		nom := getCol(row, "nom")
		prenom := getCol(row, "prenom")
		if nom == "" && prenom == "" {
			continue
		}
		// "Numéro de puce" est la colonne canonique du chien dans l'onglet 3.
		// "Puce" (col F) est généralement vide dans le fichier de réf — on l'utilise comme fallback.
		puceRaw := getCol(row, "numero de puce", "n° puce", "puce")
		puce := NormalizePuce(puceRaw)
		if puce == "" {
			warns = append(warns, fmt.Sprintf("ligne %d (%s) : pas de puce normalisable, ignorée", i+1, sheet))
			continue
		}
		out = append(out, BitingDogRow{
			DateConstat:        parseExcelDate(getCol(row, "date du constat initial", "date constat")),
			ProprietaireNom:    nom,
			ProprietairePrenom: prenom,
			Licence:            cleanLicence(getCol(row, "licence")),
			ChienNom:           getCol(row, "chien"),
			ChienPuce:          puce,
			Penalite:           getCol(row, "penalite", "pénalité"),
			Notes:              getCol(row, "commentaires", "commentaire"),
			SourceRowNum:       i + 1,
		})
	}
	return out, warns, nil
}

// parseIncivilitesSheet — onglet 4, ~12 colonnes (3 dernières ignorées).
// Header : Date du constat initial | Nom | Prénom | Licence | Puce | Pénalité |
// Chien | Numéro de puce | Commentaires | (FFSLC × 3)
func parseIncivilitesSheet(f *excelize.File, sheet string) ([]ConsignationRow, []string, error) {
	raw, err := f.GetRows(sheet, excelize.Options{RawCellValue: true})
	if err != nil {
		return nil, nil, fmt.Errorf("lecture %s: %w", sheet, err)
	}
	if len(raw) < 2 {
		return nil, []string{fmt.Sprintf("onglet %q vide", sheet)}, nil
	}
	header := raw[0]
	idx := headerIndex(header)
	getCol := func(row []string, candidates ...string) string {
		for _, c := range candidates {
			if i, ok := idx[normalizeHeader(c)]; ok && i < len(row) {
				return strings.TrimSpace(row[i])
			}
		}
		return ""
	}

	var out []ConsignationRow
	var warns []string
	for i := 1; i < len(raw); i++ {
		row := raw[i]
		if len(row) == 0 {
			continue
		}
		nom := getCol(row, "nom")
		prenom := getCol(row, "prenom")
		if nom == "" && prenom == "" {
			continue
		}
		penalite := getCol(row, "penalite", "pénalité")
		commentaire := getCol(row, "commentaires", "commentaire")
		nature := penalite
		if nature == "" {
			nature = commentaire
		}
		if strings.TrimSpace(nature) == "" {
			warns = append(warns, fmt.Sprintf("ligne %d (%s) : aucune info exploitable, ignorée", i+1, sheet))
			continue
		}
		puceRaw := getCol(row, "numero de puce", "puce")
		out = append(out, ConsignationRow{
			DateFait:     parseExcelDate(getCol(row, "date du constat initial", "date constat")),
			Nom:          nom,
			Prenom:       prenom,
			Licence:      cleanLicence(getCol(row, "licence")),
			ChienNom:     getCol(row, "chien"),
			ChienPuce:    normalizeOrRawPuce(puceRaw),
			Severite:     mapSeverityIncivilite(penalite, commentaire),
			Nature:       nature,
			Notes:        commentaire,
			SourceSheet:  sheet,
			SourceRowNum: i + 1,
		})
	}
	return out, warns, nil
}

// headerIndex construit la map header-normalisé → index, en gérant les
// libellés multi-ligne (\n) et espaces multiples.
func headerIndex(header []string) map[string]int {
	out := make(map[string]int, len(header))
	for i, h := range header {
		k := normalizeHeader(h)
		if k == "" {
			continue
		}
		if _, exists := out[k]; !exists {
			out[k] = i
		}
	}
	return out
}

func normalizeHeader(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "°", "")
	s = StripAccents(strings.TrimSpace(s))
	s = strings.Join(strings.Fields(s), " ")
	return s
}

// parseExcelDate accepte un nombre série Excel ("45297") ou une date déjà
// formatée ("2024-01-01", "01/01/2024"). Renvoie ISO YYYY-MM-DD ou "".
func parseExcelDate(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if v, err := strconv.ParseFloat(s, 64); err == nil && v > 1 {
		t, err := excelize.ExcelDateToTime(v, false)
		if err == nil {
			return t.Format("2006-01-02")
		}
	}
	return ParseDogDOB(s)
}

func cleanLicence(s string) string {
	s = strings.TrimSpace(s)
	low := strings.ToLower(StripAccents(s))
	if low == "" || low == "non licencie" || low == "non licence" {
		return ""
	}
	return s
}

// normalizeOrRawPuce : retourne la version 15-chiffres si possible,
// sinon le brut (pour stockage informatif). Utilisé pour consignation_register
// où la puce n'est pas la clé.
func normalizeOrRawPuce(s string) string {
	if n := NormalizePuce(s); n != "" {
		return n
	}
	return strings.TrimSpace(s)
}

// mapSeverityPenalty — convertit le texte libre de la colonne "Penalité" de
// l'onglet 1 vers une sévérité connue. Défaut : "rappel" (sanction la plus légère).
func mapSeverityPenalty(s string) string {
	low := strings.ToLower(StripAccents(s))
	switch {
	case low == "":
		return "rappel"
	case strings.Contains(low, "disqualif"), strings.Contains(low, "dsq"):
		return "dsq"
	case strings.Contains(low, "avertiss"):
		return "avertissement"
	case strings.Contains(low, "rappel"):
		return "rappel"
	case strings.Contains(low, "sanction"), strings.Contains(low, "mn"), strings.Contains(low, "min"):
		return "dsq"
	default:
		return "rappel"
	}
}

// mapSeverityIncivilite — onglet 4. Défaut : "incivilite". Override en
// "violence" ou "refus_controle" selon le texte de la pénalité OU du commentaire.
func mapSeverityIncivilite(penalite, commentaire string) string {
	combined := strings.ToLower(StripAccents(penalite + " " + commentaire))
	switch {
	case strings.Contains(combined, "violence"), strings.Contains(combined, "agress"):
		return "violence"
	case strings.Contains(combined, "refus"):
		return "refus_controle"
	default:
		return "incivilite"
	}
}
