package xlsxparser

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"
)

func parseXLSX(data []byte) (*ParsedFile, error) {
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
	if len(rows) < 2 {
		return nil, ErrHeaderInvalid
	}

	// Ligne 2 = en-tête (index 1). A2 doit valoir "Dossard".
	header := rows[1]
	if len(header) == 0 || !strings.EqualFold(strings.TrimSpace(header[0]), "Dossard") {
		return nil, ErrHeaderInvalid
	}

	out := make([]ParsedInscription, 0, len(rows)-2)
	for i := 2; i < len(rows); i++ {
		parsed, ok, err := rowToInscription(rows[i])
		if err != nil {
			return nil, fmt.Errorf("ligne %d: %w", i+1, err)
		}
		if ok {
			out = append(out, parsed)
		}
	}

	return &ParsedFile{
		Inscriptions: out,
		Courses:      buildCourses(out),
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
