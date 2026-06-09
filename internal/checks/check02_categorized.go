package checks

import (
	"sort"
	"strings"

	"github.com/sleblanc/open-go-canivet/internal/xlsxparser"
)

type CheckCategorizedBreeds struct{}

func (CheckCategorizedBreeds) Run(ctx *Context) []*Section {
	section := &Section{
		CheckType: TypeCategorizedBreeds,
		Title:     "Chiens potentiellement catégorisés",
		Subtitle:  "Catégories 1 ou 2 du droit français — à vérifier avec le LOF / certificat d'aptitude",
		Columns:   []string{"Dossard", "Chien", "Race déclarée", "Catégorisation", "Propriétaire", "Course"},
		Severity:  SeverityError,
		EmptyText: "Aucune race catégorisée détectée.",
	}

	for _, in := range ctx.Inscriptions {
		race := xlsxparser.StripAccents(in.ChienRace)
		if race == "" {
			continue
		}
		var matches []string
		for _, b := range ctx.Breeds {
			if strings.Contains(race, b.Pattern) {
				label := b.CategorizationText
				if label == "" {
					label = "Cat. " + b.Category
				}
				matches = append(matches, label)
			}
		}
		if len(matches) == 0 {
			continue
		}
		section.Rows = append(section.Rows, Row{
			ItemKey: formatDossard(in.Dossard),
			Cells: []string{
				formatDossard(in.Dossard),
				in.ChienNom,
				in.ChienRace,
				strings.Join(dedupStrings(matches), " / "),
				proprietaire(in),
				courseLabel(ctx, in.CourseCode),
			},
		})
	}
	sort.SliceStable(section.Rows, func(i, j int) bool {
		return section.Rows[i].ItemKey < section.Rows[j].ItemKey
	})
	return []*Section{section}
}

func dedupStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}
