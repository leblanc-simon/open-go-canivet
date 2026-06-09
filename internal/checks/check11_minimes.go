package checks

import "sort"

type CheckMinimes struct{}

func (CheckMinimes) Run(ctx *Context) []*Section {
	section := &Section{
		CheckType: TypeMinimeWatchlist,
		Title:     "Minimes — vigilance chien / coureur",
		Subtitle:  "Listing informatif (poids, taille, harnais à vérifier visuellement au départ)",
		Columns:   []string{"Dossard", "Minime", "Chien", "Race", "Sexe"},
		Severity:  SeverityInfo,
		EmptyText: "Aucun minime inscrit.",
	}
	minimeCodes := map[string]bool{}
	for _, y := range ctx.Youth {
		if y.Type == "minime" {
			minimeCodes[y.Code] = true
		}
	}
	for _, in := range ctx.Inscriptions {
		if !minimeCodes[in.Categorie] {
			continue
		}
		section.Rows = append(section.Rows, Row{
			ItemKey: formatDossard(in.Dossard),
			Cells: []string{
				formatDossard(in.Dossard),
				in.Nom + " " + in.Prenom,
				in.ChienNom, in.ChienRace, in.ChienSexe,
			},
		})
	}
	sort.SliceStable(section.Rows, func(i, j int) bool {
		return section.Rows[i].ItemKey < section.Rows[j].ItemKey
	})
	return []*Section{section}
}
