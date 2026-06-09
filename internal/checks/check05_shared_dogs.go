package checks

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sleblanc/open-go-canivet/internal/models"
)

type CheckSharedDogs struct{}

func (CheckSharedDogs) Run(ctx *Context) []*Section {
	section := &Section{
		CheckType: TypeSharedDogs,
		Title:     "Chiens partagés entre plusieurs coureurs",
		Subtitle:  fmt.Sprintf("Repos minimum entre deux courses : %d minutes", ctx.Rules.DogRestMinutes),
		Columns:   []string{"Puce", "Chien", "Propriétaires", "Courses", "Écart", "Repos"},
		Severity:  SeverityError,
		EmptyText: "Aucun chien n'est partagé entre plusieurs inscriptions.",
	}

	groups := map[string][]models.Inscription{}
	for _, in := range ctx.Inscriptions {
		if in.ChienPuceNormalisee == "" {
			continue
		}
		groups[in.ChienPuceNormalisee] = append(groups[in.ChienPuceNormalisee], in)
	}

	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, puce := range keys {
		items := groups[puce]
		if len(items) < 2 {
			continue
		}
		sort.SliceStable(items, func(i, j int) bool {
			mi := startMinutes(ctx, items[i].CourseCode)
			mj := startMinutes(ctx, items[j].CourseCode)
			if mi == mj {
				return items[i].Dossard < items[j].Dossard
			}
			// Horaires non saisis à la fin.
			if mi < 0 {
				return false
			}
			if mj < 0 {
				return true
			}
			return mi < mj
		})

		owners := make([]string, 0, len(items))
		chienNom := ""
		for _, it := range items {
			owners = append(owners, fmt.Sprintf("%s (%d)", proprietaire(it), it.Dossard))
			if chienNom == "" {
				chienNom = it.ChienNom
			}
		}

		// Une seule ligne par puce, concaténant toutes les paires consécutives.
		pairs := make([]string, 0, len(items)-1)
		gaps := make([]string, 0, len(items)-1)
		repos := "✅"
		for i := 0; i < len(items)-1; i++ {
			a, b := items[i], items[i+1]
			pairs = append(pairs, courseLabel(ctx, a.CourseCode)+" → "+courseLabel(ctx, b.CourseCode))
			ma := startMinutes(ctx, a.CourseCode)
			mb := startMinutes(ctx, b.CourseCode)
			if ma < 0 || mb < 0 {
				gaps = append(gaps, "?")
				repos = "?"
				continue
			}
			gap := mb - ma
			gaps = append(gaps, fmt.Sprintf("%d min", gap))
			if gap < ctx.Rules.DogRestMinutes {
				repos = "❌"
			}
		}

		section.Rows = append(section.Rows, Row{
			ItemKey: puce,
			Cells: []string{
				puce,
				chienNom,
				strings.Join(owners, " / "),
				strings.Join(pairs, " · "),
				strings.Join(gaps, " · "),
				repos,
			},
		})
	}

	return []*Section{section}
}
