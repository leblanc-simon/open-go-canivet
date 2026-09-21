package xlsxparser

import (
	"bytes"
	"strings"
)

// RawSheet est la vue brute d'un onglet, indépendante du format de fichier.
// Rows contient toutes les lignes, y compris l'éventuelle ligne de titre et
// la ligne d'en-tête ; HeaderRow en est l'index 0-based.
type RawSheet struct {
	SheetName string
	HeaderRow int
	Rows      [][]string
}

// Header retourne la ligne d'en-tête, ou nil.
func (s *RawSheet) Header() []string {
	if s.HeaderRow < 0 || s.HeaderRow >= len(s.Rows) {
		return nil
	}
	return s.Rows[s.HeaderRow]
}

// DataRows retourne les lignes de données (après l'en-tête).
func (s *RawSheet) DataRows() [][]string {
	if s.HeaderRow+1 >= len(s.Rows) {
		return nil
	}
	return s.Rows[s.HeaderRow+1:]
}

// Width retourne le nombre de colonnes, en-tête et données confondues.
func (s *RawSheet) Width() int {
	w := 0
	for _, r := range s.Rows {
		if len(r) > w {
			w = len(r)
		}
	}
	return w
}

// readSheet détecte le format par les magic bytes et retourne l'onglet
// "Inscriptions" sous forme brute.
func readSheet(data []byte) (*RawSheet, error) {
	switch {
	case bytes.HasPrefix(data, []byte(magicXLSX)):
		return readSheetXLSX(data)
	case bytes.HasPrefix(data, []byte(magicXLS)):
		return readSheetXLS(data)
	default:
		return nil, ErrUnknownFormat
	}
}

// findHeaderRow repère la ligne d'en-tête parmi les premières lignes : celle
// qui reconnaît le plus de libellés. Sans candidat crédible, on retombe sur la
// ligne 2 (index 1), position historique du format canonique.
func findHeaderRow(rows [][]string) int {
	const scanDepth = 6
	const minHits = 3

	best, bestHits := -1, 0
	for i := 0; i < scanDepth && i < len(rows); i++ {
		hits := 0
		seen := map[FieldKey]bool{}
		for _, cell := range rows[i] {
			norm := normalizeFieldHeader(cell)
			if norm == "" {
				continue
			}
			if key, ok := aliasIndex[norm]; ok && !seen[key] {
				seen[key] = true
				hits++
			}
		}
		if hits > bestHits {
			best, bestHits = i, hits
		}
	}
	if bestHits >= minHits {
		return best
	}
	if len(rows) > 1 {
		return 1
	}
	return 0
}

// isBlankRow signale une ligne sans aucune cellule non vide.
func isBlankRow(row []string) bool {
	for _, c := range row {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}
