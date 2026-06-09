package checks

import (
	"sort"
)

type CheckOldDogs struct{}

func (CheckOldDogs) Run(ctx *Context) []*Section {
	section := &Section{
		CheckType: TypeOldDogs,
		Title:     "Chiens âgés",
		Subtitle:  "Seuil : " + itoa(ctx.Rules.DogMinAgeYears) + " ans à la date de l'événement",
		Columns:   []string{"Dossard", "Chien", "Né le", "Âge", "Puce", "Propriétaire", "Course"},
		Severity:  SeverityWarn,
		EmptyText: "Aucun chien au-dessus du seuil.",
	}
	for _, in := range ctx.Inscriptions {
		birth, ok := dogDOB(in.ChienDateNaissance)
		if !ok {
			continue
		}
		y, _ := ageAt(birth, ctx.EventDate)
		if y < ctx.Rules.DogMinAgeYears {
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

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		return "-" + string(b)
	}
	return string(b)
}
