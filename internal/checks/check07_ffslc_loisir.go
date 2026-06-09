package checks

import (
	"sort"
	"strings"
)

type CheckFFSLCLoisir struct{}

func (CheckFFSLCLoisir) Run(ctx *Context) []*Section {
	section := &Section{
		CheckType: TypeFFSLCLoisir,
		Title:     "Licences FFSLC loisir sans certificat médical",
		Subtitle:  "Préfixe de licence « " + ctx.Rules.FFSLCLoisirPrefix + " » et certificat médical non validé",
		Columns:   []string{"Dossard", "Nom", "Prénom", "Licence", "Course"},
		Severity:  SeverityError,
		Note:      "Une licence loisir FFSLC est tolérée en compétition si un certificat médical valide est fourni.",
		EmptyText: "Aucune licence loisir FFSLC sans certificat médical.",
	}
	prefix := ctx.Rules.FFSLCLoisirPrefix
	for _, in := range ctx.Inscriptions {
		if strings.TrimSpace(in.Federation) != "FFSLC" {
			continue
		}
		if prefix == "" || !strings.HasPrefix(strings.TrimSpace(in.Licence), prefix) {
			continue
		}
		if in.CertificatMedicalValide == 1 {
			continue
		}
		section.Rows = append(section.Rows, Row{
			ItemKey: formatDossard(in.Dossard),
			Cells: []string{
				formatDossard(in.Dossard),
				in.Nom, in.Prenom, in.Licence,
				courseLabel(ctx, in.CourseCode),
			},
		})
	}
	sort.SliceStable(section.Rows, func(i, j int) bool {
		return section.Rows[i].ItemKey < section.Rows[j].ItemKey
	})
	return []*Section{section}
}
