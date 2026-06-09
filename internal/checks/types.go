package checks

import (
	"time"

	"github.com/sleblanc/open-go-canivet/internal/models"
)

// CheckType — identifiants stables utilisés dans report_item_states.check_type.
const (
	TypeOldDogs            = "old_dogs"
	TypeYoungDogs          = "young_dogs"
	TypeDoubleLongCourse   = "double_long_course"
	TypeCadetWatch         = "cadet_watch"
	TypeCategorizedBreeds  = "categorized_breeds"
	TypeMixedBreeds        = "mixed_breeds"
	TypePuceFormat         = "puce_format"
	TypeSharedDogs         = "shared_dogs"
	TypeMultiRacePerson    = "multi_race_person"
	TypeFFSLCLoisir        = "ffslc_loisir"
	TypeNonFFSLC           = "non_ffslc"
	TypeNoLicenseNoMedical = "no_license_no_medical"
	TypeBenjaminAccomp     = "benjamin_accompagnateur"
	TypeMinimeWatchlist    = "minime_watchlist"
	TypeMinimeAccomp       = "minime_accompagnateur"
	TypeRepeatOffenders    = "repeat_offenders"
	TypeBitingDogsPresent  = "biting_dogs_present"
	TypeIncivilityRegister = "incivility_register"
	TypeCumulativeAlerts   = "cumulative_alerts"
)

// Severity — classe visuelle de la section / ligne.
type Severity string

const (
	SeverityInfo  Severity = "info"
	SeverityWarn  Severity = "warn"
	SeverityError Severity = "error"
	SeverityOK    Severity = "ok"
)

// Report — résultat complet des contrôles pour un événement.
type Report struct {
	Event       *models.Event     `json:"event"`
	GeneratedAt time.Time         `json:"generated_at"`
	Sections    []*Section        `json:"sections"`
	Rules       map[string]string `json:"rules"`
}

// Section — une sous-partie du rapport (un check peut produire une ou plusieurs sections).
type Section struct {
	CheckType   string     `json:"check_type"`
	Title       string     `json:"title"`
	Subtitle    string     `json:"subtitle,omitempty"`
	Note        string     `json:"note,omitempty"` // info textuelle affichée sous le titre
	Columns     []string   `json:"columns"`
	Rows        []Row      `json:"rows"`
	Severity    Severity   `json:"severity"`
	EmptyText   string     `json:"empty_text,omitempty"` // texte affiché si 0 ligne
	Subsections []*Section `json:"subsections,omitempty"`
}

// Row — une ligne signalée par un check. ItemKey sert à retrouver l'état
// (coché / commenté) persisté dans report_item_states.
type Row struct {
	ItemKey  string   `json:"item_key"`
	Cells    []string `json:"cells"`
	Severity Severity `json:"severity,omitempty"` // override ponctuel (ex: #4 warning vs error)
	Checked  bool     `json:"checked,omitempty"`
	Comment  string   `json:"comment,omitempty"`
}

// Count renvoie le nombre total de lignes (y compris sous-sections).
func (s *Section) Count() int {
	n := len(s.Rows)
	for _, sub := range s.Subsections {
		n += sub.Count()
	}
	return n
}
