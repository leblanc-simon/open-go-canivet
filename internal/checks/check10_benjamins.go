package checks

import (
	"regexp"
	"sort"
	"strings"

	"github.com/sleblanc/open-go-canivet/internal/models"
	"github.com/sleblanc/open-go-canivet/internal/xlsxparser"
)

// youthAccompCheck est un check paramétrique : selon youthType ("benjamin" ou
// "minime"), il liste les inscriptions de la catégorie correspondante avec
// leur accompagnateur et son statut. La résolution se fait dans cet ordre :
//
//  1. Override manuel saisi depuis le rapport.
//  2. Lookup parmi les autres inscrits de la même course (priorité métier
//     2026-05-02 — l'accompagnateur doit être présent et avoir licence
//     validée OU certificat médical).
//  3. Lookup en référentiel global (known_licensees) — utile mais signale
//     que la personne n'est pas inscrite ce jour.
type youthAccompCheck struct {
	youthType string // "benjamin" ou "minime"
	checkType string // TypeBenjaminAccomp ou TypeMinimeAccomp
	title     string
	subtitle  string
	emptyText string
}

type CheckBenjamins struct{}

func (CheckBenjamins) Run(ctx *Context) []*Section {
	return youthAccompCheck{
		youthType: "benjamin",
		checkType: TypeBenjaminAccomp,
		title:     "Benjamins — accompagnateur",
		subtitle:  "Lookup prioritaire dans la course (licence validée ou certificat médical).",
		emptyText: "Aucun benjamin inscrit.",
	}.run(ctx)
}

type CheckMinimeAccomp struct{}

func (CheckMinimeAccomp) Run(ctx *Context) []*Section {
	return youthAccompCheck{
		youthType: "minime",
		checkType: TypeMinimeAccomp,
		title:     "Minimes — accompagnateur",
		subtitle:  "Lookup prioritaire dans la course (licence validée ou certificat médical).",
		emptyText: "Aucun minime inscrit.",
	}.run(ctx)
}

// accompagnateurSuffix nettoie les parenthèses en fin de chaîne
// ("Lefebvre Mathieu (None)" → "Lefebvre Mathieu").
var accompagnateurSuffix = regexp.MustCompile(`\s*\([^)]*\)\s*$`)

// parseAccompagnateur extrait (nom, prénom) d'une cellule libre.
// Convention observée dans la fixture : "Nom Prénom" (parfois suivi de "(statut)").
// On tolère l'ordre inverse : le lookup essaye aussi (prénom, nom).
func parseAccompagnateur(raw string) (string, string) {
	s := accompagnateurSuffix.ReplaceAllString(strings.TrimSpace(raw), "")
	if s == "" {
		return "", ""
	}
	fields := strings.Fields(s)
	if len(fields) < 2 {
		return s, ""
	}
	return fields[0], strings.Join(fields[1:], " ")
}

type accompStatus struct {
	label   string
	sev     Severity
	licence string
	fed     string
}

func (c youthAccompCheck) run(ctx *Context) []*Section {
	section := &Section{
		CheckType: c.checkType,
		Title:     c.title,
		Subtitle:  c.subtitle,
		Columns:   []string{"Dossard", c.titleCaseYouth(), "Chien", "Accompagnateur", "Licence", "Statut"},
		Severity:  SeverityWarn,
		EmptyText: c.emptyText,
	}

	youthCodes := map[string]bool{}
	for _, y := range ctx.Youth {
		if y.Type == c.youthType {
			youthCodes[y.Code] = true
		}
	}

	// Index des autres inscrits par course pour le lookup prioritaire.
	inscriptionsByCourse := map[string][]models.Inscription{}
	for _, in := range ctx.Inscriptions {
		inscriptionsByCourse[in.CourseCode] = append(inscriptionsByCourse[in.CourseCode], in)
	}

	// Index du référentiel global par paire (nom, prénom) normalisée + ordre inverse.
	licByPair := map[string]models.KnownLicensee{}
	for _, l := range ctx.Licensees {
		k1 := nameKey(l.Nom) + "|" + nameKey(l.Prenom)
		k2 := nameKey(l.Prenom) + "|" + nameKey(l.Nom)
		if _, ok := licByPair[k1]; !ok {
			licByPair[k1] = l
		}
		if _, ok := licByPair[k2]; !ok {
			licByPair[k2] = l
		}
	}

	anyWarn := false
	for _, in := range ctx.Inscriptions {
		if !youthCodes[in.Categorie] {
			continue
		}
		status := resolveAccompagnateur(ctx, in, licByPair, inscriptionsByCourse)
		if status.sev == SeverityWarn || status.sev == SeverityError {
			anyWarn = true
		}
		section.Rows = append(section.Rows, Row{
			ItemKey:  formatDossard(in.Dossard),
			Severity: status.sev,
			Cells: []string{
				formatDossard(in.Dossard),
				in.Prenom + " " + in.Nom,
				in.ChienNom,
				in.Accompagnateur,
				strings.TrimSpace(status.licence + " " + status.fed),
				status.label,
			},
		})
	}
	sort.SliceStable(section.Rows, func(i, j int) bool {
		return section.Rows[i].ItemKey < section.Rows[j].ItemKey
	})

	if !anyWarn && len(section.Rows) > 0 {
		section.Severity = SeverityOK
	}
	return []*Section{section}
}

func (c youthAccompCheck) titleCaseYouth() string {
	if c.youthType == "" {
		return ""
	}
	return strings.ToUpper(c.youthType[:1]) + c.youthType[1:]
}

func resolveAccompagnateur(
	ctx *Context,
	in models.Inscription,
	licByPair map[string]models.KnownLicensee,
	inscriptionsByCourse map[string][]models.Inscription,
) accompStatus {
	// 1. Override manuel saisi depuis le rapport.
	if o, ok := ctx.OverrideByDoss[in.Dossard]; ok {
		sev := SeverityInfo
		label := "Saisi manuellement"
		if strings.HasPrefix(o.LicenceManual, ctx.Rules.FFSLCLoisirPrefix) && o.Federation == "FFSLC" {
			sev = SeverityError
			label = "Licence loisir saisie"
		}
		if o.Statut == "loisir" {
			sev = SeverityError
		}
		return accompStatus{label: label, sev: sev, licence: o.LicenceManual, fed: o.Federation}
	}

	nom, prenom := parseAccompagnateur(in.Accompagnateur)
	if nom == "" && prenom == "" {
		return accompStatus{label: "À vérifier (accompagnateur vide)", sev: SeverityWarn}
	}

	target := nameKey(nom) + "|" + nameKey(prenom)
	targetReverse := nameKey(prenom) + "|" + nameKey(nom)

	// 2. Lookup prioritaire parmi les autres inscrits de la même course.
	for _, mate := range inscriptionsByCourse[in.CourseCode] {
		if mate.Dossard == in.Dossard {
			continue
		}
		k := nameKey(mate.Nom) + "|" + nameKey(mate.Prenom)
		if k != target && k != targetReverse {
			continue
		}
		switch {
		case mate.LicenceValidee == 1:
			return accompStatus{
				label:   "OK (en course, licence validée)",
				sev:     SeverityOK,
				licence: mate.Licence,
				fed:     mate.Federation,
			}
		case mate.CertificatMedicalValide == 1:
			return accompStatus{
				label:   "OK (en course, certificat médical)",
				sev:     SeverityOK,
				licence: mate.Licence,
				fed:     mate.Federation,
			}
		default:
			return accompStatus{
				label:   "Accompagnateur en course mais sans licence ni CM",
				sev:     SeverityWarn,
				licence: mate.Licence,
				fed:     mate.Federation,
			}
		}
	}

	// 3. Fallback : référentiel global. Si trouvé hors course, on le signale
	//    en warning (l'accompagnateur cité n'est pas inscrit ce jour).
	if l, ok := licByPair[target]; ok {
		switch {
		case l.Federation == "FFSLC" && strings.HasPrefix(l.Licence, ctx.Rules.FFSLCLoisirPrefix):
			return accompStatus{label: "Licence loisir (interdit)", sev: SeverityError, licence: l.Licence, fed: l.Federation}
		case l.Statut == "loisir":
			return accompStatus{label: "Licence loisir (interdit)", sev: SeverityError, licence: l.Licence, fed: l.Federation}
		default:
			return accompStatus{label: "Trouvé en référentiel mais hors course", sev: SeverityWarn, licence: l.Licence, fed: l.Federation}
		}
	}
	return accompStatus{label: "À vérifier (non trouvé)", sev: SeverityWarn}
}

// nameKey normalise un nom pour le lookup : lower + strip accents + trim +
// collapse whitespace. Cf. spec §15.5 Q4.
func nameKey(s string) string {
	s = xlsxparser.StripAccents(strings.TrimSpace(s))
	return strings.Join(strings.Fields(s), " ")
}
