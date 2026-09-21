package xlsxparser

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// ColumnMapping associe un champ cible à l'index (0-based) de la colonne du
// fichier qui l'alimente. Un champ absent de la map n'est pas alimenté.
type ColumnMapping map[FieldKey]int

// DetectionSource indique comment un mapping a été obtenu.
type DetectionSource string

const (
	SourceHeader   DetectionSource = "header"   // reconnaissance des libellés
	SourcePosition DetectionSource = "position" // repli sur le format canonique
	SourceManual   DetectionSource = "manual"   // fourni par l'utilisateur
)

// Detection décrit le résultat d'une reconnaissance d'en-tête.
type Detection struct {
	Mapping         ColumnMapping   `json:"mapping"`
	Source          DetectionSource `json:"source"`
	UnknownHeaders  []UnknownColumn `json:"unknown_headers"`
	MissingRequired []FieldKey      `json:"missing_required"`
}

// UnknownColumn signale une colonne dont l'en-tête n'a pas été reconnu.
type UnknownColumn struct {
	Index  int    `json:"index"`
	Header string `json:"header"`
}

var ErrMappingIncomplete = errors.New("mapping incomplet")

// DefaultMapping retourne le mapping positionnel du format canonique (export
// complet : Dossard en A, Date d'inscription en AF).
func DefaultMapping() ColumnMapping {
	m := make(ColumnMapping, len(Fields))
	for _, f := range Fields {
		if f.DefaultIndex >= 0 {
			m[f.Key] = f.DefaultIndex
		}
	}
	return m
}

// DetectMapping reconnaît les colonnes à partir des libellés d'en-tête. Si
// aucun libellé n'est reconnu (en-tête absente ou exotique), le mapping
// positionnel canonique est renvoyé à la place.
func DetectMapping(header []string) Detection {
	d := Detection{Mapping: ColumnMapping{}, Source: SourceHeader}
	taken := make(map[FieldKey]bool, len(Fields))

	for i, raw := range header {
		norm := normalizeFieldHeader(raw)
		if norm == "" {
			continue
		}
		key, ok := aliasIndex[norm]
		if !ok || taken[key] {
			if strings.TrimSpace(raw) != "" {
				d.UnknownHeaders = append(d.UnknownHeaders, UnknownColumn{Index: i, Header: strings.TrimSpace(raw)})
			}
			continue
		}
		taken[key] = true
		d.Mapping[key] = i
	}

	if len(d.Mapping) == 0 {
		d.Mapping = DefaultMapping()
		d.Source = SourcePosition
		d.UnknownHeaders = nil
	}
	d.MissingRequired = d.Mapping.MissingRequired()
	return d
}

// MissingRequired liste les champs obligatoires non alimentés.
func (m ColumnMapping) MissingRequired() []FieldKey {
	var out []FieldKey
	for _, f := range Fields {
		if !f.Required {
			continue
		}
		if _, ok := m[f.Key]; !ok {
			out = append(out, f.Key)
		}
	}
	return out
}

// Validate vérifie que les champs obligatoires sont présents et qu'aucune
// colonne n'est affectée deux fois.
func (m ColumnMapping) Validate() error {
	if missing := m.MissingRequired(); len(missing) > 0 {
		labels := make([]string, 0, len(missing))
		for _, k := range missing {
			if f, ok := FieldByKey(k); ok {
				labels = append(labels, f.Label)
			} else {
				labels = append(labels, string(k))
			}
		}
		return fmt.Errorf("%w : colonne manquante pour %s", ErrMappingIncomplete, strings.Join(labels, ", "))
	}

	byIndex := map[int][]string{}
	for key, idx := range m {
		if idx < 0 {
			return fmt.Errorf("%w : index négatif pour %q", ErrMappingIncomplete, key)
		}
		label := string(key)
		if f, ok := FieldByKey(key); ok {
			label = f.Label
		}
		byIndex[idx] = append(byIndex[idx], label)
	}
	for idx, labels := range byIndex {
		if len(labels) > 1 {
			sort.Strings(labels)
			return fmt.Errorf("%w : la colonne %s est affectée à plusieurs champs (%s)",
				ErrMappingIncomplete, ColumnName(idx), strings.Join(labels, ", "))
		}
	}
	return nil
}

// Clone retourne une copie indépendante.
func (m ColumnMapping) Clone() ColumnMapping {
	out := make(ColumnMapping, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// Sanitize retire les entrées inconnues ou négatives (valeur "ignorer" côté UI).
func (m ColumnMapping) Sanitize() ColumnMapping {
	out := make(ColumnMapping, len(m))
	for k, v := range m {
		if v < 0 {
			continue
		}
		if _, ok := FieldByKey(k); !ok {
			continue
		}
		out[k] = v
	}
	return out
}

// ColumnName convertit un index 0-based en nom de colonne tableur (0 → A, 26 → AA).
func ColumnName(idx int) string {
	if idx < 0 {
		return ""
	}
	name := ""
	for idx >= 0 {
		name = string(rune('A'+idx%26)) + name
		idx = idx/26 - 1
	}
	return name
}
