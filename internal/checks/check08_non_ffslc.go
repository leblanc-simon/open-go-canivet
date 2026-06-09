package checks

import (
	"sort"
	"strings"
)

type CheckNonFFSLC struct{}

func (CheckNonFFSLC) Run(ctx *Context) []*Section {
	section := &Section{
		CheckType: TypeNonFFSLC,
		Title:     "Licences non-FFSLC",
		Subtitle:  "Fédérations autres que FFSLC — vérifier la convention de reconnaissance",
		Columns:   []string{"Dossard", "Nom", "Prénom", "Licence", "Fédération", "Course"},
		Severity:  SeverityWarn,
		EmptyText: "Toutes les licences sont FFSLC.",
	}
	for _, in := range ctx.Inscriptions {
		fed := strings.TrimSpace(in.Federation)
		if fed == "" || fed == "FFSLC" {
			continue
		}
		section.Rows = append(section.Rows, Row{
			ItemKey: formatDossard(in.Dossard),
			Cells: []string{
				formatDossard(in.Dossard),
				in.Nom, in.Prenom, in.Licence, fed,
				courseLabel(ctx, in.CourseCode),
			},
		})
	}
	sort.SliceStable(section.Rows, func(i, j int) bool {
		return section.Rows[i].ItemKey < section.Rows[j].ItemKey
	})
	return []*Section{section}
}
