package checks

import (
	"fmt"
	"strings"
	"time"

	"github.com/sleblanc/open-go-canivet/internal/models"
	"github.com/sleblanc/open-go-canivet/internal/xlsxparser"
)

// dogDOB parse "YYYY-MM-DD" en time.Time, renvoie false si invalide.
func dogDOB(s string) (time.Time, bool) {
	if len(s) < 10 {
		return time.Time{}, false
	}
	t, err := time.Parse("2006-01-02", s[:10])
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

// ageAt renvoie (années, mois) entiers entre naissance et reference.
// Exemple : né 2015-06-03, ref 2026-04-19 → 10 ans 10 mois.
func ageAt(birth, ref time.Time) (int, int) {
	y := ref.Year() - birth.Year()
	m := int(ref.Month()) - int(birth.Month())
	d := ref.Day() - birth.Day()
	if d < 0 {
		m--
	}
	if m < 0 {
		y--
		m += 12
	}
	return y, m
}

func ageLabel(birth, ref time.Time) string {
	y, m := ageAt(birth, ref)
	return fmt.Sprintf("%d an%s %d mois", y, sIfPlural(y), m)
}

func sIfPlural(n int) string {
	if n > 1 {
		return "s"
	}
	return ""
}

// proprietaire renvoie "Nom Prénom" (non modifié, pour affichage).
func proprietaire(in models.Inscription) string {
	return strings.TrimSpace(in.Nom + " " + in.Prenom)
}

// personKey normalise une personne pour dédoublonnage (lower + strip accents + trim).
// Utilisée par le check #6 et #12.
func personKey(in models.Inscription) string {
	nom := xlsxparser.StripAccents(strings.TrimSpace(in.Nom))
	prenom := xlsxparser.StripAccents(strings.TrimSpace(in.Prenom))
	licence := strings.TrimSpace(in.Licence)
	return fmt.Sprintf("%s|%s|%s", nom, prenom, licence)
}

// courseLabel retourne le libellé court d'une course depuis le contexte,
// ou le code brut si la course n'est pas connue.
func courseLabel(ctx *Context, code string) string {
	if r, ok := ctx.RaceByCode[code]; ok {
		return r.RaceLabel
	}
	return code
}

// startMinutes renvoie l'horaire de départ d'une course en minutes depuis 00:00,
// ou -1 si non saisi.
func startMinutes(ctx *Context, code string) int {
	r, ok := ctx.RaceByCode[code]
	if !ok || r.StartTime == nil {
		return -1
	}
	return parseHHMM(*r.StartTime)
}

func parseHHMM(s string) int {
	if len(s) != 5 || s[2] != ':' {
		return -1
	}
	h := int(s[0]-'0')*10 + int(s[1]-'0')
	m := int(s[3]-'0')*10 + int(s[4]-'0')
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return -1
	}
	return h*60 + m
}

func courseStartLabel(ctx *Context, code string) string {
	m := startMinutes(ctx, code)
	if m < 0 {
		return "?"
	}
	return fmt.Sprintf("%02d:%02d", m/60, m%60)
}

func formatDossard(d int) string {
	return fmt.Sprintf("%d", d)
}
