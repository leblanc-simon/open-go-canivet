package xlsxparser

import (
	"bytes"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/shakinm/xlsReader/xls"
	"golang.org/x/text/encoding/charmap"
)

// parseXLS lit un classeur BIFF8 (.xls) via shakinm/xlsReader.
//
// Historique : la lib précédente (extrame/xls) décodait silencieusement de
// nombreuses cellules en chaîne vide sur la fixture Arleux (perte d'environ
// 70 % des inscriptions). shakinm lit l'ensemble des Label / LabelSST mais
// retourne parfois des chaînes Windows-1252 non transcodées ; on recouvre
// l'UTF-8 via fixCP1252 appliqué à la sortie de chaque cellule.
func parseXLS(data []byte) (*ParsedFile, error) {
	wb, err := xls.OpenReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("ouverture xls: %w", err)
	}

	sheets := wb.GetSheets()
	sheetIdx := -1
	for i := range sheets {
		if NormalizeSheetName(sheets[i].GetName()) == "inscriptions" {
			sheetIdx = i
			break
		}
	}
	if sheetIdx < 0 {
		return nil, ErrSheetMissing
	}
	sheet := sheets[sheetIdx]

	// GetNumberRows renvoie le nombre de lignes (1-based).
	nRows := sheet.GetNumberRows()
	if nRows < 2 {
		return nil, ErrHeaderInvalid
	}

	// En-tête attendue en ligne 2 (index 1).
	headerRow, err := sheet.GetRow(1)
	if err != nil {
		return nil, ErrHeaderInvalid
	}
	headerCell, err := headerRow.GetCol(0)
	if err != nil || !strings.EqualFold(strings.TrimSpace(fixCP1252(headerCell.GetString())), "Dossard") {
		return nil, ErrHeaderInvalid
	}

	out := make([]ParsedInscription, 0)
	for ri := 2; ri < nRows; ri++ {
		r, err := sheet.GetRow(ri)
		if err != nil || r == nil {
			continue
		}
		row := make([]string, 33)
		for c := 0; c < 33; c++ {
			cell, err := r.GetCol(c)
			if err != nil {
				continue
			}
			row[c] = fixCP1252(cell.GetString())
		}
		parsed, ok, err := rowToInscription(row)
		if err != nil {
			return nil, fmt.Errorf("ligne %d: %w", ri+1, err)
		}
		if ok {
			out = append(out, parsed)
		}
	}
	return &ParsedFile{Inscriptions: out, Courses: buildCourses(out)}, nil
}

// fixCP1252 restaure l'UTF-8 quand shakinm retourne une chaîne Windows-1252
// brute (Label BIFF non-Unicode). Les chaînes déjà UTF-8 passent inchangées.
func fixCP1252(s string) string {
	if s == "" || utf8.ValidString(s) {
		return s
	}
	decoded, err := charmap.Windows1252.NewDecoder().String(s)
	if err != nil {
		return s
	}
	return decoded
}
