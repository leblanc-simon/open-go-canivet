package checks

import (
	"database/sql"
	"time"

	"github.com/sleblanc/open-go-canivet/internal/models"
)

// Check — interface d'un contrôle. Chaque implémentation renvoie 0..N sections.
type Check interface {
	Run(ctx *Context) []*Section
}

// Runner — pipeline d'exécution.
type Runner struct {
	db     *sql.DB
	checks []Check
}

// NewRunner construit un Runner avec les 9 checks de l'étape 3 dans l'ordre du spec.
func NewRunner(db *sql.DB) *Runner {
	return &Runner{
		db: db,
		checks: []Check{
			CheckOldDogs{},
			CheckYoungDogs{},
			CheckCategorizedBreeds{},
			CheckMixedBreeds{},
			CheckPuceFormat{},
			CheckSharedDogs{},
			CheckDoubleLongCourse{},
			CheckMultiRacePerson{},
			CheckFFSLCLoisir{},
			CheckNonFFSLC{},
			CheckNoLicenseNoMedical{},
			CheckBenjamins{},
			CheckMinimeAccomp{},
			CheckMinimes{},
			CheckCadetWatch{},
			CheckConsignation{},
		},
	}
}

// RunForEvent charge le contexte puis exécute les checks en série.
func (r *Runner) RunForEvent(event *models.Event) (*Report, error) {
	ctx, err := LoadContext(r.db, event)
	if err != nil {
		return nil, err
	}
	sections := make([]*Section, 0)
	for _, c := range r.checks {
		sections = append(sections, c.Run(ctx)...)
	}
	applyStates(sections, r.loadStates(event.ID))
	return &Report{
		Event:       event,
		GeneratedAt: time.Now().UTC(),
		Sections:    sections,
		Rules:       ctx.RawRules,
	}, nil
}

// loadStates — index (check_type,item_key) → state. Un échec de lecture n'empêche
// pas le rendu du rapport, les états seront simplement vides.
func (r *Runner) loadStates(eventID string) map[string]models.ReportItemState {
	idx := map[string]models.ReportItemState{}
	store := models.NewReportStateStore(r.db)
	states, err := store.ListByEvent(eventID)
	if err != nil {
		return idx
	}
	for _, st := range states {
		idx[st.CheckType+"|"+st.ItemKey] = st
	}
	return idx
}

func applyStates(sections []*Section, idx map[string]models.ReportItemState) {
	for _, sec := range sections {
		for i := range sec.Rows {
			if st, ok := idx[sec.CheckType+"|"+sec.Rows[i].ItemKey]; ok {
				sec.Rows[i].Checked = st.Checked
				sec.Rows[i].Comment = st.Comment
			}
		}
		applyStates(sec.Subsections, idx)
	}
}
