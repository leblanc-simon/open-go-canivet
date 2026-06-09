package checks

import "sort"

type CheckCadetWatch struct{}

func (CheckCadetWatch) Run(ctx *Context) []*Section {
	section := &Section{
		CheckType: TypeCadetWatch,
		Title:     "Cadets sous surveillance",
		Subtitle:  "Cadets engagés dans une course marquée « surveillance cadet »",
		Columns:   []string{"Dossard", "Cadet", "Chien", "Race", "Course"},
		Severity:  SeverityInfo,
		EmptyText: "Aucun cadet à surveiller.",
	}

	cadetCodes := map[string]bool{}
	for _, y := range ctx.Youth {
		if y.Type == "cadet" {
			cadetCodes[y.Code] = true
		}
	}
	if len(cadetCodes) == 0 {
		return []*Section{section}
	}

	for _, in := range ctx.Inscriptions {
		if !cadetCodes[in.Categorie] {
			continue
		}
		race, ok := ctx.RaceByCode[in.CourseCode]
		if !ok || !race.CadetWatch {
			continue
		}
		section.Rows = append(section.Rows, Row{
			ItemKey: formatDossard(in.Dossard),
			Cells: []string{
				formatDossard(in.Dossard),
				in.Nom + " " + in.Prenom,
				in.ChienNom, in.ChienRace,
				courseLabel(ctx, in.CourseCode),
			},
		})
	}
	sort.SliceStable(section.Rows, func(i, j int) bool {
		return section.Rows[i].ItemKey < section.Rows[j].ItemKey
	})
	return []*Section{section}
}
