package xlsxparser

import (
	"regexp"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

var (
	nonDigitRe  = regexp.MustCompile(`\D`)
	puceValidRe = regexp.MustCompile(`^\d{15}$`)
	slugStripRe = regexp.MustCompile(`[^a-z0-9]+`)
)

// StripAccents retire les diacritiques et met en minuscules.
func StripAccents(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, err := transform.String(t, s)
	if err != nil {
		return strings.ToLower(s)
	}
	return strings.ToLower(out)
}

// TitleCasePays normalise un pays : trim + first-letter-upper rest-lower par mot.
func TitleCasePays(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	parts := strings.Fields(s)
	for i, p := range parts {
		runes := []rune(strings.ToLower(p))
		if len(runes) > 0 {
			runes[0] = unicode.ToUpper(runes[0])
		}
		parts[i] = string(runes)
	}
	return strings.Join(parts, " ")
}

// NormalizeBool renvoie 1 si la cellule contient "X" (casse ignorée), 0 sinon.
func NormalizeBool(s string) int {
	if strings.EqualFold(strings.TrimSpace(s), "X") {
		return 1
	}
	return 0
}

// NormalizePuce retourne la puce à 15 chiffres si elle l'est après strip des non-digits,
// sinon chaîne vide. La valeur brute doit être conservée séparément par l'appelant.
func NormalizePuce(raw string) string {
	stripped := nonDigitRe.ReplaceAllString(raw, "")
	if puceValidRe.MatchString(stripped) {
		return stripped
	}
	return ""
}

// raceMapping décrit une course connue via un mot-clé présent dans le slug du label brut.
// Ordre = priorité : la première correspondance gagne.
type raceMapping struct {
	match string
	code  string
	label string
}

var knownRaces = []raceMapping{
	{"canicross_long_femmes", "canicross_long_f", "Long Femmes"},
	{"canicross_long_hommes", "canicross_long_h", "Long Hommes"},
	{"canicross_cadet", "canicross_cadet", "Cadet"},
	{"canicross_minime", "canicross_minime", "Minime"},
	{"canicross_benjamin", "canicross_benjamin", "Benjamin"},
	{"canicourt", "canicourt", "Canicourt"},
	{"canimarche", "canimarche", "Canimarche"},
	{"canipedicycle", "canipedicycle", "Cani Pédicycle"},
	{"canitrott", "canitrott", "Cani Trott"},
	{"canivtt", "canivtt", "Cani VTT"},
}

// ParseCourse découpe la cellule "Catégorie: Nom de la course" et renvoie
// (code_slug, label_court, raw). Gère les cas sans ":" en retombant sur la valeur brute.
func ParseCourse(raw string) (code, label, full string) {
	full = strings.TrimSpace(raw)
	if full == "" {
		return "", "", ""
	}

	name := full
	if idx := strings.Index(full, ":"); idx >= 0 {
		name = strings.TrimSpace(full[idx+1:])
	}

	slug := slugify(full)
	compact := strings.ReplaceAll(slug, "_", "")
	for _, m := range knownRaces {
		if strings.Contains(slug, m.match) || strings.Contains(compact, m.match) {
			return m.code, m.label, full
		}
	}
	return slugify(name), name, full
}

func slugify(s string) string {
	s = StripAccents(s)
	s = slugStripRe.ReplaceAllString(s, "_")
	s = strings.Trim(s, "_")
	return s
}

// ParseDogDOB accepte "DD/MM/YYYY" ou ISO "YYYY-MM-DD" et renvoie ISO, sinon l'entrée trimée.
func ParseDogDOB(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	for _, layout := range []string{"02/01/2006", "2/1/2006", "2006-01-02"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return raw
}

// ParseInscriptionDate accepte des formats RFC3339 / dates simples et renvoie
// un time.Time en UTC. Retourne le zero-value si parsing échoue.
func ParseInscriptionDate(raw string) time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}
	}
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999-07:00",
		"2006-01-02 15:04:05.999999Z07:00",
		"2006-01-02 15:04:05-07:00",
		"2006-01-02T15:04:05.999999",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"02/01/2006 15:04:05",
		"02/01/2006 15:04",
		"02/01/2006",
		"2006-01-02",
	} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

// NormalizeSheetName lowercase + strip spaces, pour comparer "Inscriptions" / " inscriptions " etc.
func NormalizeSheetName(s string) string {
	return strings.ToLower(strings.ReplaceAll(s, " ", ""))
}
