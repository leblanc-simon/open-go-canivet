package checks

import (
	"regexp"
	"sort"
	"strings"
)

type CheckPuceFormat struct{}

var (
	puceCanonRe     = regexp.MustCompile(`^\d{15}$`)
	puceStripSpaces = regexp.MustCompile(`\s+`)
	puceNonDigitRe  = regexp.MustCompile(`\D`)
	countryCodeRe   = regexp.MustCompile(`\b[A-Z]{3}\b`)
)

// puceFormatIssue analyse une puce brute et retourne :
//   - severity: SeverityInfo si OK (pas à remonter), SeverityWarn si récupérable,
//     SeverityError sinon.
//   - reason: texte court pour le rapport.
func puceFormatIssue(raw string) (Severity, string) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return SeverityInfo, ""
	}
	if puceCanonRe.MatchString(s) {
		return SeverityInfo, ""
	}
	stripped := puceNonDigitRe.ReplaceAllString(s, "")
	if puceCanonRe.MatchString(stripped) {
		// Récupérable — on identifie le motif.
		return SeverityWarn, reasonFor(s)
	}
	// Non récupérable : trop court, trop long, ou lettres bloquantes.
	return SeverityError, reasonFor(s)
}

func reasonFor(raw string) string {
	var reasons []string
	if puceStripSpaces.MatchString(raw) {
		reasons = append(reasons, "Contient des espaces")
	}
	if codes := countryCodeRe.FindAllString(raw, -1); len(codes) > 0 {
		reasons = append(reasons, "Suffixe/préfixe pays "+strings.Join(codes, ", "))
	}
	nonDigits := strings.Builder{}
	seen := map[rune]bool{}
	for _, r := range raw {
		if (r < '0' || r > '9') && r != ' ' && !seen[r] {
			seen[r] = true
			nonDigits.WriteRune(r)
		}
	}
	if nonDigits.Len() > 0 {
		reasons = append(reasons, "Caractères non numériques : "+nonDigits.String())
	}
	stripped := puceNonDigitRe.ReplaceAllString(raw, "")
	switch {
	case len(stripped) < 15:
		reasons = append(reasons, "Trop court après strip ("+itoa(len(stripped))+" chiffres)")
	case len(stripped) > 15:
		reasons = append(reasons, "Trop long après strip ("+itoa(len(stripped))+" chiffres)")
	}
	if len(reasons) == 0 {
		return "Format inattendu"
	}
	return strings.Join(reasons, " · ")
}

func (CheckPuceFormat) Run(ctx *Context) []*Section {
	section := &Section{
		CheckType: TypePuceFormat,
		Title:     "Format des puces à contrôler",
		Subtitle:  "Attendu : 15 chiffres. Warning = récupérable après suppression des séparateurs.",
		Columns:   []string{"Dossard", "Puce saisie", "Chien", "Raison", "Propriétaire", "Course"},
		Severity:  SeverityWarn,
		EmptyText: "Toutes les puces renseignées sont au format canonique.",
	}
	for _, in := range ctx.Inscriptions {
		sev, reason := puceFormatIssue(in.ChienPuce)
		if sev == SeverityInfo {
			continue
		}
		section.Rows = append(section.Rows, Row{
			ItemKey:  formatDossard(in.Dossard),
			Severity: sev,
			Cells: []string{
				formatDossard(in.Dossard),
				in.ChienPuce,
				in.ChienNom,
				reason,
				proprietaire(in),
				courseLabel(ctx, in.CourseCode),
			},
		})
	}
	// Erreurs avant warnings, puis tri par dossard.
	sort.SliceStable(section.Rows, func(i, j int) bool {
		a, b := section.Rows[i], section.Rows[j]
		if a.Severity != b.Severity {
			return a.Severity == SeverityError
		}
		return a.ItemKey < b.ItemKey
	})
	return []*Section{section}
}
