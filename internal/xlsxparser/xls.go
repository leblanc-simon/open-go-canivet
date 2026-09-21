package xlsxparser

import (
	"bytes"
	"fmt"
	"unicode/utf8"

	"github.com/shakinm/xlsReader/xls"
	"golang.org/x/text/encoding/charmap"
)

// readSheetXLS lit un classeur BIFF8 (.xls) via shakinm/xlsReader.
//
// Historique : la lib précédente (extrame/xls) décodait silencieusement de
// nombreuses cellules en chaîne vide sur la fixture Arleux (perte d'environ
// 70 % des inscriptions). shakinm lit l'ensemble des Label / LabelSST mais
// retourne parfois des chaînes Windows-1252 non transcodées ; on recouvre
// l'UTF-8 via fixCP1252 appliqué à la sortie de chaque cellule.
func readSheetXLS(data []byte) (*RawSheet, error) {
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

	nRows := sheet.GetNumberRows()
	rows := make([][]string, 0, nRows)
	for ri := 0; ri < nRows; ri++ {
		r, err := sheet.GetRow(ri)
		if err != nil || r == nil {
			rows = append(rows, nil)
			continue
		}
		cols := r.GetCols()
		row := make([]string, len(cols))
		for c := range cols {
			row[c] = fixCP1252(cols[c].GetString())
		}
		rows = append(rows, row)
	}

	return &RawSheet{
		SheetName: sheet.GetName(),
		HeaderRow: findHeaderRow(rows),
		Rows:      rows,
	}, nil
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
