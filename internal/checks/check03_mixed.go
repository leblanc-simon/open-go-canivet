package checks

import (
	"sort"
	"strings"

	"github.com/sleblanc/open-go-canivet/internal/xlsxparser"
)

type CheckMixedBreeds struct{}

// Saisies à signaler : la race est exactement "croisé"/"croise" (sans
// distinction d'accent ni de casse) ou "X" tout seul. Toute valeur
// composée (ex: "Croisé husky", "X berger") est considérée comme une
// race décrite et n'est pas remontée.
var mixedExact = map[string]struct{}{
	"croise": {},
	"x":      {},
}

func (CheckMixedBreeds) Run(ctx *Context) []*Section {
	section := &Section{
		CheckType: TypeMixedBreeds,
		Title:     "Chiens croisés (contrôle visuel)",
		Subtitle:  `Saisie "croisé" ou "X" seul — race indéterminée à vérifier`,
		Columns:   []string{"Dossard", "Chien", "Race déclarée", "Propriétaire", "Course"},
		Severity:  SeverityWarn,
		EmptyText: "Aucun croisé déclaré.",
	}
	for _, in := range ctx.Inscriptions {
		race := strings.TrimSpace(xlsxparser.StripAccents(in.ChienRace))
		race = strings.Join(strings.Fields(race), " ")
		if race == "" {
			continue
		}
		if _, hit := mixedExact[race]; !hit {
			continue
		}
		section.Rows = append(section.Rows, Row{
			ItemKey: formatDossard(in.Dossard),
			Cells: []string{
				formatDossard(in.Dossard),
				in.ChienNom,
				in.ChienRace,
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
