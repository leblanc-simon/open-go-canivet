package checks

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sleblanc/open-go-canivet/internal/models"
)

type CheckMultiRacePerson struct{}

func (CheckMultiRacePerson) Run(ctx *Context) []*Section {
	parent := &Section{
		CheckType: TypeMultiRacePerson,
		Title:     "Personnes sur plusieurs courses",
		Subtitle:  fmt.Sprintf("Repos minimum entre deux courses : %d minutes", ctx.Rules.PersonRestMinutes),
	}

	conflit := &Section{
		CheckType: TypeMultiRacePerson,
		Title:     "Conflits d'horaires (départ identique)",
		Columns:   []string{"Nom", "Prénom", "Licence", "Dossards", "Courses"},
		Severity:  SeverityError,
		EmptyText: "Aucun conflit d'horaire détecté.",
	}
	insuffisant := &Section{
		CheckType: TypeMultiRacePerson,
		Title:     "Repos insuffisant",
		Columns:   []string{"Nom", "Prénom", "Licence", "Dossards", "Courses", "Écart (min)"},
		Severity:  SeverityWarn,
		EmptyText: "Aucun repos insuffisant.",
	}
	conforme := &Section{
		CheckType: TypeMultiRacePerson,
		Title:     "Conformes (information)",
		Columns:   []string{"Nom", "Prénom", "Licence", "Dossards", "Courses", "Écart (min)"},
		Severity:  SeverityInfo,
		EmptyText: "—",
	}

	groups := map[string][]models.Inscription{}
	for _, in := range ctx.Inscriptions {
		groups[personKey(in)] = append(groups[personKey(in)], in)
	}
	keys := make([]string, 0, len(groups))
	for k, v := range groups {
		if len(v) >= 2 {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	for _, k := range keys {
		items := groups[k]
		sort.SliceStable(items, func(i, j int) bool {
			mi := startMinutes(ctx, items[i].CourseCode)
			mj := startMinutes(ctx, items[j].CourseCode)
			if mi == mj {
				return items[i].Dossard < items[j].Dossard
			}
			if mi < 0 {
				return false
			}
			if mj < 0 {
				return true
			}
			return mi < mj
		})

		dossards := make([]string, 0, len(items))
		courses := make([]string, 0, len(items))
		coursesWithTime := make([]string, 0, len(items))
		for _, it := range items {
			dossards = append(dossards, formatDossard(it.Dossard))
			courses = append(courses, courseLabel(ctx, it.CourseCode))
			coursesWithTime = append(coursesWithTime, courseLabel(ctx, it.CourseCode)+" ("+courseStartLabel(ctx, it.CourseCode)+")")
		}
		gaps := make([]int, 0, len(items)-1)
		hasEqual := false
		allKnown := true
		for i := 0; i < len(items)-1; i++ {
			ma := startMinutes(ctx, items[i].CourseCode)
			mb := startMinutes(ctx, items[i+1].CourseCode)
			if ma < 0 || mb < 0 {
				allKnown = false
				continue
			}
			if ma == mb {
				hasEqual = true
			}
			gaps = append(gaps, mb-ma)
		}
		sortedDoss := append([]string(nil), dossards...)
		sort.Strings(sortedDoss)
		itemKey := strings.Join(sortedDoss, "-")

		nom, prenom, licence := items[0].Nom, items[0].Prenom, items[0].Licence

		switch {
		case hasEqual:
			conflit.Rows = append(conflit.Rows, Row{
				ItemKey: itemKey,
				Cells:   []string{nom, prenom, licence, strings.Join(dossards, ", "), strings.Join(coursesWithTime, " + ")},
			})
		case !allKnown:
			// Si les horaires ne sont pas tous saisis, on tombe en "à vérifier" = warn.
			insuffisant.Rows = append(insuffisant.Rows, Row{
				ItemKey:  itemKey,
				Severity: SeverityInfo,
				Cells: []string{
					nom, prenom, licence,
					strings.Join(dossards, ", "),
					strings.Join(coursesWithTime, " → "),
					"horaires incomplets",
				},
			})
		default:
			minGap := gaps[0]
			for _, g := range gaps[1:] {
				if g < minGap {
					minGap = g
				}
			}
			row := Row{
				ItemKey: itemKey,
				Cells: []string{
					nom, prenom, licence,
					strings.Join(dossards, ", "),
					strings.Join(courses, " → "),
					fmt.Sprintf("%d", minGap),
				},
			}
			if minGap < ctx.Rules.PersonRestMinutes {
				insuffisant.Rows = append(insuffisant.Rows, row)
			} else {
				conforme.Rows = append(conforme.Rows, row)
			}
		}
	}

	sortRows(conflit)
	sortRows(insuffisant)
	sortRows(conforme)

	parent.Subsections = []*Section{conflit, insuffisant, conforme}
	// Severity parent = pire cas non vide.
	switch {
	case len(conflit.Rows) > 0:
		parent.Severity = SeverityError
	case len(insuffisant.Rows) > 0:
		parent.Severity = SeverityWarn
	default:
		parent.Severity = SeverityInfo
	}
	return []*Section{parent}
}

func sortRows(s *Section) {
	sort.SliceStable(s.Rows, func(i, j int) bool {
		return s.Rows[i].Cells[0]+s.Rows[i].Cells[1] < s.Rows[j].Cells[0]+s.Rows[j].Cells[1]
	})
}
