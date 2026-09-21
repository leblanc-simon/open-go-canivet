package xlsxparser

import (
	"bytes"
	"fmt"

	"github.com/xuri/excelize/v2"
)

func readSheetXLSX(data []byte) (*RawSheet, error) {
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("ouverture xlsx: %w", err)
	}
	defer f.Close()

	sheet := findSheet(f.GetSheetList())
	if sheet == "" {
		return nil, ErrSheetMissing
	}

	rows, err := f.GetRows(sheet)
	if err != nil {
		return nil, fmt.Errorf("lecture onglet %q: %w", sheet, err)
	}

	return &RawSheet{
		SheetName: sheet,
		HeaderRow: findHeaderRow(rows),
		Rows:      rows,
	}, nil
}

func findSheet(names []string) string {
	for _, n := range names {
		if NormalizeSheetName(n) == "inscriptions" {
			return n
		}
	}
	return ""
}
