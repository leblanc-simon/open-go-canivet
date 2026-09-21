package xlsxparser

import "strings"

// Inspection décrit un fichier avant import : ses colonnes, le mapping
// proposé et de quoi remplir l'écran de correspondance.
type Inspection struct {
	SheetName      string           `json:"sheet_name"`
	HeaderRow      int              `json:"header_row"` // 1-based
	Columns        []InspectColumn  `json:"columns"`
	Fields         []InspectField   `json:"fields"`
	Mapping        map[string]int   `json:"mapping"`
	MappingSource  DetectionSource  `json:"mapping_source"`
	UnknownHeaders []UnknownColumn  `json:"unknown_headers"`
	Missing        []InspectField   `json:"missing_required"`
	DataRows       int              `json:"data_rows"`
	WithDossard    int              `json:"with_dossard"`
	WithoutDossard int              `json:"without_dossard"`
	Preview        []map[string]any `json:"preview"`
}

// InspectColumn est une colonne du fichier telle qu'affichée à l'utilisateur.
type InspectColumn struct {
	Index   int      `json:"index"`
	Name    string   `json:"name"` // A, B, … AF
	Header  string   `json:"header"`
	Samples []string `json:"samples"`
	Field   string   `json:"field"` // clé du champ proposé, "" si ignorée
}

// InspectField est un champ cible proposé dans le sélecteur.
type InspectField struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Group    string `json:"group"`
	Required bool   `json:"required"`
}

const inspectSamples = 3
const previewRows = 5

// Inspect lit le fichier sans rien écrire et retourne de quoi présenter
// l'écran de correspondance des colonnes. Un override non nil remplace le
// mapping détecté : l'aperçu reflète alors les choix de l'utilisateur.
func Inspect(data []byte, override ColumnMapping) (*Inspection, error) {
	sheet, err := readSheet(data)
	if err != nil {
		return nil, err
	}

	header := sheet.Header()
	det := DetectMapping(header)
	if len(override) > 0 {
		det.Mapping = override.Sanitize()
		det.Source = SourceManual
		det.MissingRequired = det.Mapping.MissingRequired()
		det.UnknownHeaders = unknownHeadersFor(header, det.Mapping)
	}

	fieldByIndex := make(map[int]FieldKey, len(det.Mapping))
	for k, idx := range det.Mapping {
		fieldByIndex[idx] = k
	}

	dataRows := sheet.DataRows()
	// Les classeurs traînent des colonnes fantômes au-delà de la dernière
	// colonne utile : on ne propose que celles qui portent quelque chose.
	width := usedWidth(header, dataRows)

	ins := &Inspection{
		SheetName:      sheet.SheetName,
		HeaderRow:      sheet.HeaderRow + 1,
		MappingSource:  det.Source,
		UnknownHeaders: det.UnknownHeaders,
		Mapping:        make(map[string]int, len(det.Mapping)),
	}
	for k, v := range det.Mapping {
		ins.Mapping[string(k)] = v
	}

	for _, f := range Fields {
		ins.Fields = append(ins.Fields, InspectField{
			Key: string(f.Key), Label: f.Label, Group: f.Group, Required: f.Required,
		})
	}
	for _, k := range det.MissingRequired {
		if f, ok := FieldByKey(k); ok {
			ins.Missing = append(ins.Missing, InspectField{
				Key: string(f.Key), Label: f.Label, Group: f.Group, Required: f.Required,
			})
		}
	}

	for c := 0; c < width; c++ {
		col := InspectColumn{Index: c, Name: ColumnName(c)}
		if c < len(header) {
			col.Header = strings.TrimSpace(header[c])
		}
		if k, ok := fieldByIndex[c]; ok {
			col.Field = string(k)
		}
		for _, row := range dataRows {
			if len(col.Samples) >= inspectSamples {
				break
			}
			if c < len(row) {
				if v := strings.TrimSpace(row[c]); v != "" {
					col.Samples = append(col.Samples, v)
				}
			}
		}
		ins.Columns = append(ins.Columns, col)
	}

	dossardIdx, hasDossard := det.Mapping[FieldDossard]
	for _, row := range dataRows {
		if isBlankRow(row) {
			continue
		}
		ins.DataRows++
		filled := false
		if hasDossard && dossardIdx < len(row) {
			filled = strings.TrimSpace(row[dossardIdx]) != ""
		}
		if filled {
			ins.WithDossard++
		} else {
			ins.WithoutDossard++
		}
	}

	ins.Preview = buildPreview(dataRows, det.Mapping)
	return ins, nil
}

// buildPreview rend les premières lignes telles que le mapping les interprète.
func buildPreview(rows [][]string, m ColumnMapping) []map[string]any {
	out := make([]map[string]any, 0, previewRows)
	for _, row := range rows {
		if len(out) >= previewRows {
			break
		}
		if isBlankRow(row) {
			continue
		}
		parsed, err := rowToInscription(row, m)
		item := map[string]any{}
		if err != nil {
			item["error"] = err.Error()
			out = append(out, item)
			continue
		}
		item["dossard"] = parsed.Dossard
		item["nom"] = parsed.Nom
		item["prenom"] = parsed.Prenom
		item["course"] = parsed.CourseLabel
		item["date_naissance"] = parsed.DateNaissance
		item["chien_nom"] = parsed.ChienNom
		item["chien_puce"] = parsed.ChienPuce
		item["chien_puce_ok"] = parsed.ChienPuceNormalisee != ""
		item["chien_date_naissance"] = parsed.ChienDateNaissance
		item["licence"] = parsed.Licence
		item["federation"] = parsed.Federation
		out = append(out, item)
	}
	return out
}

// usedWidth retourne le nombre de colonnes réellement porteuses de données :
// dernier index ayant un en-tête ou au moins une valeur, plus un.
func usedWidth(header []string, rows [][]string) int {
	last := -1
	for i, h := range header {
		if strings.TrimSpace(h) != "" {
			last = i
		}
	}
	for _, row := range rows {
		for i := len(row) - 1; i > last; i-- {
			if strings.TrimSpace(row[i]) != "" {
				last = i
				break
			}
		}
	}
	return last + 1
}

// unknownHeadersFor liste les en-têtes non vides qu'aucun champ n'utilise.
func unknownHeadersFor(header []string, m ColumnMapping) []UnknownColumn {
	used := make(map[int]bool, len(m))
	for _, idx := range m {
		used[idx] = true
	}
	var out []UnknownColumn
	for i, h := range header {
		h = strings.TrimSpace(h)
		if h == "" || used[i] {
			continue
		}
		out = append(out, UnknownColumn{Index: i, Header: h})
	}
	return out
}
