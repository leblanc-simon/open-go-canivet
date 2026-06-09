package checks

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sleblanc/open-go-canivet/internal/models"
)

type CheckConsignation struct{}

func (CheckConsignation) Run(ctx *Context) []*Section {
	parent := &Section{
		CheckType: "consignation",
		Title:     "Cahier de consignation",
		Subtitle:  "Croisement avec les registres internes (sanctions passées, chiens mordeurs, incivilités).",
	}

	repeat := subRepeatOffenders(ctx)
	biting := subBitingDogsPresent(ctx)
	incivility := subIncivilityRegister(ctx)
	cumulative := subCumulativeAlerts(ctx)

	parent.Subsections = []*Section{repeat, biting, incivility, cumulative}
	parent.Severity = worstSeverity(
		repeat.Severity, biting.Severity, incivility.Severity, cumulative.Severity,
	)
	return []*Section{parent}
}

func subRepeatOffenders(ctx *Context) *Section {
	s := &Section{
		CheckType: TypeRepeatOffenders,
		Title:     "Récidivistes (≥ 2 entrées au cahier)",
		Columns:   []string{"Nom", "Prénom", "Licence", "Entrées", "Courses", "Nature dominante"},
		Severity:  SeverityError,
		EmptyText: "Aucun récidiviste parmi les inscrits.",
	}

	byPerson := map[string][]models.ConsignationEntry{}
	for _, e := range ctx.Consignation {
		byPerson[nameKey(e.Nom)+"|"+nameKey(e.Prenom)] = append(byPerson[nameKey(e.Nom)+"|"+nameKey(e.Prenom)], e)
	}
	byLicence := map[string][]models.ConsignationEntry{}
	for _, e := range ctx.Consignation {
		if e.Licence != "" {
			byLicence[strings.TrimSpace(e.Licence)] = append(byLicence[strings.TrimSpace(e.Licence)], e)
		}
	}

	// Regrouper les inscriptions par personne pour connaître les courses actuelles.
	courseByPerson := map[string]map[string]bool{}
	for _, in := range ctx.Inscriptions {
		k := nameKey(in.Nom) + "|" + nameKey(in.Prenom)
		if _, ok := courseByPerson[k]; !ok {
			courseByPerson[k] = map[string]bool{}
		}
		courseByPerson[k][courseLabel(ctx, in.CourseCode)] = true
	}

	seen := map[string]bool{}
	for _, in := range ctx.Inscriptions {
		k := nameKey(in.Nom) + "|" + nameKey(in.Prenom)
		if seen[k] {
			continue
		}
		entries := append([]models.ConsignationEntry{}, byPerson[k]...)
		if in.Licence != "" {
			entries = append(entries, byLicence[strings.TrimSpace(in.Licence)]...)
		}
		entries = dedupEntries(entries)
		if len(entries) < 2 {
			continue
		}
		seen[k] = true

		sort.SliceStable(entries, func(i, j int) bool {
			return entries[i].DateFait > entries[j].DateFait
		})
		natures := make([]string, 0, 3)
		for i := 0; i < len(entries) && i < 3; i++ {
			natures = append(natures, entries[i].Severite+" : "+entries[i].Nature)
		}
		cur := make([]string, 0, len(courseByPerson[k]))
		for c := range courseByPerson[k] {
			cur = append(cur, c)
		}
		sort.Strings(cur)

		s.Rows = append(s.Rows, Row{
			ItemKey: k + "|" + in.Licence,
			Cells: []string{
				in.Nom, in.Prenom, in.Licence,
				fmt.Sprintf("%d", len(entries)),
				strings.Join(cur, " · "),
				strings.Join(natures, " ; "),
			},
		})
	}
	sortRowsByFirstCells(s)
	return s
}

func subBitingDogsPresent(ctx *Context) *Section {
	s := &Section{
		CheckType: TypeBitingDogsPresent,
		Title:     "Chiens mordeurs présents",
		Columns:   []string{"Puce", "Chien", "Propriétaire", "Date constat", "Pénalité", "Course"},
		Severity:  SeverityError,
		EmptyText: "Aucun chien du registre des mordeurs parmi les inscrits.",
	}
	bitingByPuce := map[string]models.BitingDog{}
	for _, b := range ctx.BitingDogs {
		bitingByPuce[strings.TrimSpace(b.ChienPuce)] = b
	}
	for _, in := range ctx.Inscriptions {
		if in.ChienPuceNormalisee == "" {
			continue
		}
		b, ok := bitingByPuce[in.ChienPuceNormalisee]
		if !ok {
			continue
		}
		s.Rows = append(s.Rows, Row{
			ItemKey: in.ChienPuceNormalisee,
			Cells: []string{
				in.ChienPuceNormalisee,
				fmt.Sprintf("%s (dossard %d)", in.ChienNom, in.Dossard),
				proprietaire(in),
				b.DateConstat,
				b.Penalite,
				courseLabel(ctx, in.CourseCode),
			},
		})
	}
	sort.SliceStable(s.Rows, func(i, j int) bool {
		return s.Rows[i].ItemKey < s.Rows[j].ItemKey
	})
	return s
}

func subIncivilityRegister(ctx *Context) *Section {
	s := &Section{
		CheckType: TypeIncivilityRegister,
		Title:     "Incivilités et manquements graves",
		Columns:   []string{"Nom", "Prénom", "Licence", "Courses", "Nature", "Commentaires"},
		Severity:  SeverityError,
		EmptyText: "Aucune incivilité historique parmi les inscrits.",
	}
	graveSev := map[string]bool{"incivilite": true, "violence": true, "refus_controle": true}

	// Index des inscrits par (nom, prénom).
	inscrits := map[string][]models.Inscription{}
	for _, in := range ctx.Inscriptions {
		k := nameKey(in.Nom) + "|" + nameKey(in.Prenom)
		inscrits[k] = append(inscrits[k], in)
	}

	for _, e := range ctx.Consignation {
		if !graveSev[e.Severite] {
			continue
		}
		k := nameKey(e.Nom) + "|" + nameKey(e.Prenom)
		matches, ok := inscrits[k]
		if !ok {
			continue
		}
		courses := map[string]bool{}
		dossards := []int{}
		for _, in := range matches {
			courses[courseLabel(ctx, in.CourseCode)] = true
			dossards = append(dossards, in.Dossard)
		}
		sort.Ints(dossards)
		courseList := make([]string, 0, len(courses))
		for c := range courses {
			courseList = append(courseList, c)
		}
		sort.Strings(courseList)
		s.Rows = append(s.Rows, Row{
			ItemKey: fmt.Sprintf("%d|%d", e.ID, dossards[0]),
			Cells: []string{
				e.Nom, e.Prenom, e.Licence,
				strings.Join(courseList, " · "),
				e.Severite + " : " + e.Nature,
				e.Notes,
			},
		})
	}
	sortRowsByFirstCells(s)
	return s
}

func subCumulativeAlerts(ctx *Context) *Section {
	s := &Section{
		CheckType: TypeCumulativeAlerts,
		Title:     "Participants avec alertes cumulées (≥ 2)",
		Subtitle:  "Agrégation des alertes : consignation · mordeur · conflit horaire · licence invalide.",
		Columns:   []string{"Participant", "Dossards", "Alertes"},
		Severity:  SeverityWarn,
		EmptyText: "Personne ne cumule plusieurs alertes distinctes.",
	}

	// Index consignation par personne et par licence.
	consPerson := map[string]int{}
	consLicence := map[string]int{}
	for _, e := range ctx.Consignation {
		consPerson[nameKey(e.Nom)+"|"+nameKey(e.Prenom)]++
		if e.Licence != "" {
			consLicence[strings.TrimSpace(e.Licence)]++
		}
	}
	bitingByPuce := map[string]bool{}
	for _, b := range ctx.BitingDogs {
		bitingByPuce[strings.TrimSpace(b.ChienPuce)] = true
	}

	// Index des horaires pour détecter les conflits.
	timeByCourse := map[string]int{}
	for _, r := range ctx.Races {
		if r.StartTime != nil {
			timeByCourse[r.RaceCode] = parseHHMM(*r.StartTime)
		}
	}

	type agg struct {
		Nom, Prenom string
		Dossards    []int
		Alerts      map[string]bool
		Times       map[int]bool
		HasInvalid  bool
		HasBiting   bool
	}
	by := map[string]*agg{}

	for _, in := range ctx.Inscriptions {
		k := nameKey(in.Nom) + "|" + nameKey(in.Prenom)
		a, ok := by[k]
		if !ok {
			a = &agg{Nom: in.Nom, Prenom: in.Prenom, Alerts: map[string]bool{}, Times: map[int]bool{}}
			by[k] = a
		}
		a.Dossards = append(a.Dossards, in.Dossard)

		// Licence invalide : loisir ou non-FFSLC ou absente.
		if in.Federation != "FFSLC" || strings.HasPrefix(in.Licence, ctx.Rules.FFSLCLoisirPrefix) {
			a.HasInvalid = true
		}
		if in.LicenceValidee == 0 && in.CertificatMedicalValide == 0 {
			a.HasInvalid = true
		}
		// Chien mordeur.
		if in.ChienPuceNormalisee != "" && bitingByPuce[in.ChienPuceNormalisee] {
			a.HasBiting = true
		}
		// Conflit horaire (2+ courses même horaire).
		if t, ok := timeByCourse[in.CourseCode]; ok {
			if a.Times[t] {
				a.Alerts["conflit_horaire"] = true
			}
			a.Times[t] = true
		}
		if consPerson[k] > 0 || (in.Licence != "" && consLicence[strings.TrimSpace(in.Licence)] > 0) {
			a.Alerts["consignation"] = true
		}
	}

	for k, a := range by {
		if a.HasInvalid {
			a.Alerts["licence_invalide"] = true
		}
		if a.HasBiting {
			a.Alerts["chien_mordeur"] = true
		}
		if len(a.Alerts) < 2 {
			continue
		}
		sort.Ints(a.Dossards)
		labels := make([]string, 0, len(a.Alerts))
		for l := range a.Alerts {
			labels = append(labels, l)
		}
		sort.Strings(labels)
		doss := make([]string, 0, len(a.Dossards))
		for _, d := range a.Dossards {
			doss = append(doss, formatDossard(d))
		}
		s.Rows = append(s.Rows, Row{
			ItemKey: k,
			Cells: []string{
				a.Prenom + " " + a.Nom,
				strings.Join(doss, ", "),
				strings.Join(labels, " · "),
			},
		})
	}
	sort.SliceStable(s.Rows, func(i, j int) bool {
		return s.Rows[i].Cells[0] < s.Rows[j].Cells[0]
	})
	return s
}

func dedupEntries(in []models.ConsignationEntry) []models.ConsignationEntry {
	seen := map[int64]bool{}
	out := make([]models.ConsignationEntry, 0, len(in))
	for _, e := range in {
		if seen[e.ID] {
			continue
		}
		seen[e.ID] = true
		out = append(out, e)
	}
	return out
}

func sortRowsByFirstCells(s *Section) {
	sort.SliceStable(s.Rows, func(i, j int) bool {
		a, b := s.Rows[i].Cells, s.Rows[j].Cells
		for k := 0; k < len(a) && k < len(b); k++ {
			if a[k] != b[k] {
				return a[k] < b[k]
			}
		}
		return false
	})
}

func worstSeverity(severities ...Severity) Severity {
	rank := map[Severity]int{SeverityOK: 0, SeverityInfo: 1, SeverityWarn: 2, SeverityError: 3, "": 0}
	worst := Severity("")
	best := -1
	for _, s := range severities {
		if rank[s] > best {
			best = rank[s]
			worst = s
		}
	}
	if worst == "" {
		worst = SeverityInfo
	}
	return worst
}
