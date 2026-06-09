package checks

import "sort"

type CheckNoLicenseNoMedical struct{}

func (CheckNoLicenseNoMedical) Run(ctx *Context) []*Section {
	section := &Section{
		CheckType: TypeNoLicenseNoMedical,
		Title:     "Ni licence validée, ni certificat médical",
		Subtitle:  "À bloquer en start list tant qu'un justificatif n'est pas fourni",
		Columns:   []string{"Dossard", "Nom", "Prénom", "Licence", "Course"},
		Severity:  SeverityError,
		EmptyText: "Tous les inscrits ont au moins une pièce justificative.",
	}
	for _, in := range ctx.Inscriptions {
		if in.LicenceValidee == 1 || in.CertificatMedicalValide == 1 {
			continue
		}
		lic := in.Licence
		if lic == "" {
			lic = "(absente)"
		}
		section.Rows = append(section.Rows, Row{
			ItemKey: formatDossard(in.Dossard),
			Cells: []string{
				formatDossard(in.Dossard),
				in.Nom, in.Prenom, lic,
				courseLabel(ctx, in.CourseCode),
			},
		})
	}
	sort.SliceStable(section.Rows, func(i, j int) bool {
		return section.Rows[i].ItemKey < section.Rows[j].ItemKey
	})
	return []*Section{section}
}
