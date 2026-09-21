package http

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/sleblanc/open-go-canivet/internal/models"
	"github.com/sleblanc/open-go-canivet/internal/xlsxparser"
)

const maxUploadBytes = 25 << 20 // 25 Mo

type eventShowData struct {
	Title         string
	Event         *models.Event
	Flash         string
	Error         string
	InscriptionsN int
	LastResult    *ImportResult
	HasSchedule   bool
	UnscheduledN  int
	CoursesTotalN int
	TempDossardsN int
}

// ImportResult enrichit le résultat du merge des informations propres à
// l'import : mapping retenu, dossards provisoires, lignes écartées.
type ImportResult struct {
	xlsxparser.MergeResult
	MappingSource  xlsxparser.DetectionSource `json:"mapping_source"`
	Mapping        map[string]int             `json:"mapping"`
	TempAssigned   int                        `json:"temp_dossards_assigned"`
	TempReused     int                        `json:"temp_dossards_reused"`
	SkippedRows    []xlsxparser.SkippedRow    `json:"skipped_rows,omitempty"`
	SkippedRowsN   int                        `json:"skipped_rows_count"`
	MissingDossard int                        `json:"missing_dossard"`
	Renumbered     int                        `json:"renumbered"`
	StatesMoved    int                        `json:"report_states_moved"`
}

func (s *Server) handleEventShow(w http.ResponseWriter, r *http.Request) {
	ev, err := s.events.Get(chi.URLParam(r, "id"))
	if err != nil {
		if errors.Is(err, models.ErrEventNotFound) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	nInsc, _ := s.inscriptions.CountActive(ev.ID)
	races, _ := s.races.ListByEvent(ev.ID)
	unscheduled := 0
	for _, rc := range races {
		if rc.StartTime == nil {
			unscheduled++
		}
	}

	nTemp := 0
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM inscriptions WHERE event_id = ? AND is_removed = 0 AND dossard_temporaire = 1`, ev.ID).Scan(&nTemp)

	data := eventShowData{
		Title:         ev.Name,
		Event:         ev,
		Flash:         r.URL.Query().Get("flash"),
		Error:         r.URL.Query().Get("error"),
		InscriptionsN: nInsc,
		HasSchedule:   len(races) > 0,
		UnscheduledN:  unscheduled,
		CoursesTotalN: len(races),
		TempDossardsN: nTemp,
	}
	s.renderPage(w, "event_import.html", data)
}

func (s *Server) handleEventImport(w http.ResponseWriter, r *http.Request) {
	ev, err := s.events.Get(chi.URLParam(r, "id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}

	result, err := s.runImport(r, ev.ID)
	if err != nil {
		http.Redirect(w, r, fmt.Sprintf("/events/%s?error=%s", ev.ID, urlEncode(err.Error())), http.StatusSeeOther)
		return
	}
	s.invalidateEventReport(ev.ID)

	var b strings.Builder
	fmt.Fprintf(&b, "Import OK : %d inscriptions (+%d / ~%d / soft-%d), %d nouvelles courses",
		result.Total, result.Inserted, result.Updated, result.SoftDeleted, result.CoursesAdded)
	if result.Renumbered > 0 {
		fmt.Fprintf(&b, " · %d dossard(s) provisoire(s) rattaché(s)", result.Renumbered)
		if result.StatesMoved > 0 {
			fmt.Fprintf(&b, " (%d case(s)/commentaire(s) conservé(s))", result.StatesMoved)
		}
	}
	if n := result.TempAssigned + result.TempReused; n > 0 {
		fmt.Fprintf(&b, " · %d dossard(s) provisoire(s) (%d nouveaux, %d repris)", n, result.TempAssigned, result.TempReused)
	}
	if result.SkippedRowsN > 0 {
		fmt.Fprintf(&b, " · %d ligne(s) écartée(s)", result.SkippedRowsN)
	}
	http.Redirect(w, r, fmt.Sprintf("/events/%s?flash=%s", ev.ID, urlEncode(b.String())), http.StatusSeeOther)
}

// handleEventImportInspect lit le fichier uploadé sans rien écrire et renvoie
// les colonnes détectées : sert à alimenter l'écran de correspondance.
func (s *Server) handleEventImportInspect(w http.ResponseWriter, r *http.Request) {
	if _, err := s.events.Get(chi.URLParam(r, "id")); err != nil {
		writeJSONError(w, http.StatusNotFound, err)
		return
	}
	data, err := readUploadedFile(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err)
		return
	}
	override, err := parseMappingFieldLoose(r.FormValue("mapping"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err)
		return
	}
	ins, err := xlsxparser.Inspect(data, override)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, ins)
}

// handleEventImportRenumberPlan rapproche à blanc les lignes du fichier des
// inscriptions à dossard provisoire : rien n'est écrit, l'écran d'import
// affiche le plan et l'utilisateur le valide avant application.
func (s *Server) handleEventImportRenumberPlan(w http.ResponseWriter, r *http.Request) {
	ev, err := s.events.Get(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusNotFound, err)
		return
	}
	data, err := readUploadedFile(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err)
		return
	}
	mapping, err := parseMappingFieldLoose(r.FormValue("mapping"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err)
		return
	}
	parsed, err := xlsxparser.ParseWithOptions(data, xlsxparser.Options{Mapping: mapping})
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err)
		return
	}
	plan, err := xlsxparser.PlanRenumber(s.db, ev.ID, parsed)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

func (s *Server) apiEventsImport(w http.ResponseWriter, r *http.Request) {
	ev, err := s.events.Get(chi.URLParam(r, "id"))
	if err != nil {
		if errors.Is(err, models.ErrEventNotFound) {
			writeJSONError(w, http.StatusNotFound, err)
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err)
		return
	}
	result, err := s.runImport(r, ev.ID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err)
		return
	}
	s.invalidateEventReport(ev.ID)
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) runImport(r *http.Request, eventID string) (*ImportResult, error) {
	data, err := readUploadedFile(r)
	if err != nil {
		return nil, err
	}

	mapping, err := parseMappingField(r.FormValue("mapping"))
	if err != nil {
		return nil, err
	}
	tempDossards := isChecked(r.FormValue("temp_dossards"))

	parsed, err := xlsxparser.ParseWithOptions(data, xlsxparser.Options{
		Mapping:      mapping,
		TempDossards: tempDossards,
	})
	if err != nil {
		return nil, err
	}

	// Le rattachement précède le merge : les inscriptions provisoires portent
	// alors déjà leur numéro définitif et le merge se contente de les mettre à
	// jour, au lieu d'insérer des doublons et de soft-supprimer les anciennes.
	pairs, err := parseRenumberPairs(r.FormValue("renumber_pairs"))
	if err != nil {
		return nil, err
	}
	renum, err := xlsxparser.ApplyRenumber(s.db, eventID, pairs)
	if err != nil {
		return nil, err
	}

	var temp xlsxparser.TempDossardResult
	if tempDossards {
		temp, err = xlsxparser.AssignTempDossards(s.db, eventID, parsed)
		if err != nil {
			return nil, err
		}
	}

	merged, err := xlsxparser.Merge(s.db, eventID, parsed)
	if err != nil {
		return nil, err
	}

	res := &ImportResult{
		MergeResult:    merged,
		MappingSource:  parsed.MappingSource,
		Mapping:        mappingToJSON(parsed.Mapping),
		TempAssigned:   temp.Assigned,
		TempReused:     temp.Reused,
		SkippedRows:    truncateSkipped(parsed.SkippedRows),
		SkippedRowsN:   len(parsed.SkippedRows),
		MissingDossard: parsed.MissingDossard,
		Renumbered:     renum.Renumbered,
		StatesMoved:    renum.StatesMoved,
	}

	s.audit(r, userFromCtx(r), "inscriptions_import", "event="+eventID,
		fmt.Sprintf("total=%d inserted=%d updated=%d soft_deleted=%d mapping=%s temp_assigned=%d temp_reused=%d skipped=%d renumbered=%d states_moved=%d",
			res.Total, res.Inserted, res.Updated, res.SoftDeleted, res.MappingSource, res.TempAssigned, res.TempReused,
			res.SkippedRowsN, res.Renumbered, res.StatesMoved))

	return res, nil
}

func readUploadedFile(r *http.Request) ([]byte, error) {
	r.Body = http.MaxBytesReader(nil, r.Body, maxUploadBytes)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		return nil, fmt.Errorf("upload invalide : %w", err)
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		return nil, errors.New("champ 'file' manquant")
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		return nil, fmt.Errorf("lecture du fichier : %w", err)
	}
	return data, nil
}

// parseMappingField décode le mapping transmis par l'écran de correspondance.
// Vide = détection automatique.
func parseMappingField(raw string) (xlsxparser.ColumnMapping, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var m map[string]int
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return nil, fmt.Errorf("correspondance des colonnes illisible : %w", err)
	}
	out := make(xlsxparser.ColumnMapping, len(m))
	var unknown []string
	for k, v := range m {
		key := xlsxparser.FieldKey(k)
		if _, ok := xlsxparser.FieldByKey(key); !ok {
			unknown = append(unknown, k)
			continue
		}
		if v < 0 {
			continue
		}
		out[key] = v
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return nil, fmt.Errorf("champ inconnu dans la correspondance : %s", strings.Join(unknown, ", "))
	}
	if err := out.Validate(); err != nil {
		return nil, err
	}
	return out, nil
}

// parseMappingFieldLoose décode un mapping sans exiger qu'il soit complet :
// l'écran de correspondance doit pouvoir montrer l'aperçu d'un mapping encore
// incomplet, c'est le rôle de l'écran de le signaler.
func parseMappingFieldLoose(raw string) (xlsxparser.ColumnMapping, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var m map[string]int
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return nil, fmt.Errorf("correspondance des colonnes illisible : %w", err)
	}
	out := make(xlsxparser.ColumnMapping, len(m))
	for k, v := range m {
		key := xlsxparser.FieldKey(k)
		if _, ok := xlsxparser.FieldByKey(key); !ok || v < 0 {
			continue
		}
		out[key] = v
	}
	return out, nil
}

// parseRenumberPairs décode les rattachements validés sur l'écran d'import.
func parseRenumberPairs(raw string) ([]xlsxparser.RenumberPair, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var pairs []xlsxparser.RenumberPair
	if err := json.Unmarshal([]byte(raw), &pairs); err != nil {
		return nil, fmt.Errorf("rattachement des dossards illisible : %w", err)
	}
	return pairs, nil
}

func mappingToJSON(m xlsxparser.ColumnMapping) map[string]int {
	out := make(map[string]int, len(m))
	for k, v := range m {
		out[string(k)] = v
	}
	return out
}

const maxSkippedReported = 20

func truncateSkipped(rows []xlsxparser.SkippedRow) []xlsxparser.SkippedRow {
	if len(rows) <= maxSkippedReported {
		return rows
	}
	return rows[:maxSkippedReported]
}

func isChecked(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "on", "true", "yes", "oui":
		return true
	}
	return false
}

func (s *Server) apiInscriptionsList(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	includeRemoved := r.URL.Query().Get("include_removed") == "true"
	items, err := s.inscriptions.ListByEvent(id, includeRemoved)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func urlEncode(s string) string {
	var buf []byte
	for _, c := range []byte(s) {
		switch {
		case c == ' ':
			buf = append(buf, '+')
		case isUnreserved(c):
			buf = append(buf, c)
		default:
			const hex = "0123456789ABCDEF"
			buf = append(buf, '%', hex[c>>4], hex[c&0x0F])
		}
	}
	return string(buf)
}

func isUnreserved(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
		c == '-' || c == '_' || c == '.' || c == '~'
}

// handleTempDossardsReset efface les attributions de dossards provisoires de
// l'événement : le prochain import repartira d'une numérotation neuve. À
// utiliser une fois les vrais dossards connus, pas avant — les item_key du
// rapport sont indexés sur le numéro.
func (s *Server) handleTempDossardsReset(w http.ResponseWriter, r *http.Request) {
	ev, err := s.events.Get(chi.URLParam(r, "id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := xlsxparser.PurgeTempDossards(s.db, ev.ID); err != nil {
		http.Redirect(w, r, fmt.Sprintf("/events/%s?error=%s", ev.ID, urlEncode(err.Error())), http.StatusSeeOther)
		return
	}
	s.audit(r, userFromCtx(r), "temp_dossards_reset", "event="+ev.ID, "")
	http.Redirect(w, r, fmt.Sprintf("/events/%s?flash=%s", ev.ID,
		urlEncode("Attributions de dossards provisoires effacées. Le prochain import renumérotera.")), http.StatusSeeOther)
}
