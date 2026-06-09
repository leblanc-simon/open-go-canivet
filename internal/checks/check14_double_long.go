package checks

import (
	"sort"
	"strings"
)

type CheckDoubleLongCourse struct{}

func (CheckDoubleLongCourse) Run(ctx *Context) []*Section {
	section := &Section{
		CheckType: TypeDoubleLongCourse,
		Title:     "Chiens engagés sur 2 longues courses",
		Subtitle:  "Un même chien ne peut pas faire deux longues distances dans le même événement",
		Columns:   []string{"Puce", "Chien", "Propriétaires", "Courses (longues)"},
		Severity:  SeverityError,
		EmptyText: "Aucun chien sur deux longues courses.",
	}

	byPuce := map[string][]int{}
	for i, in := range ctx.Inscriptions {
		if in.ChienPuceNormalisee == "" {
			continue
		}
		race, ok := ctx.RaceByCode[in.CourseCode]
		if !ok || !race.IsLongCourse {
			continue
		}
		byPuce[in.ChienPuceNormalisee] = append(byPuce[in.ChienPuceNormalisee], i)
	}

	keys := make([]string, 0, len(byPuce))
	for k, idxs := range byPuce {
		if len(idxs) >= 2 {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	for _, puce := range keys {
		idxs := byPuce[puce]
		owners := make([]string, 0, len(idxs))
		races := make([]string, 0, len(idxs))
		chienNom := ""
		for _, i := range idxs {
			in := ctx.Inscriptions[i]
			if chienNom == "" {
				chienNom = in.ChienNom
			}
			owners = append(owners, proprietaire(in)+" ("+formatDossard(in.Dossard)+")")
			races = append(races, courseLabel(ctx, in.CourseCode))
		}
		section.Rows = append(section.Rows, Row{
			ItemKey: puce,
			Cells: []string{
				puce,
				chienNom,
				strings.Join(owners, " / "),
				strings.Join(races, " + "),
			},
		})
	}
	return []*Section{section}
}
