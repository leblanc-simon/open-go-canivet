package checks

import "sort"

type CheckYoungDogs struct{}

func (CheckYoungDogs) Run(ctx *Context) []*Section {
	section := &Section{
		CheckType: TypeYoungDogs,
		Title:     "Chiens trop jeunes",
		Subtitle:  "Seuil : " + itoa(ctx.Rules.DogMinAgeMonths) + " mois pleins à la date de l'événement",
		Columns:   []string{"Dossard", "Chien", "Né le", "Âge", "Puce", "Propriétaire", "Course"},
		Severity:  SeverityError,
		EmptyText: "Aucun chien sous le seuil minimum.",
	}
	for _, in := range ctx.Inscriptions {
		birth, ok := dogDOB(in.ChienDateNaissance)
		if !ok {
			continue
		}
		years, months := ageAt(birth, ctx.EventDate)
		totalMonths := years*12 + months
		if totalMonths >= ctx.Rules.DogMinAgeMonths {
			continue
		}
		puce := in.ChienPuce
		if puce == "" {
			puce = "—"
		}
		section.Rows = append(section.Rows, Row{
			ItemKey: formatDossard(in.Dossard),
			Cells: []string{
				formatDossard(in.Dossard),
				in.ChienNom,
				in.ChienDateNaissance,
				ageLabel(birth, ctx.EventDate),
				puce,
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
