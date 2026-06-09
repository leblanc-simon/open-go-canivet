package http

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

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
	LastResult    *xlsxparser.MergeResult
	HasSchedule   bool
	UnscheduledN  int
	CoursesTotalN int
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

	data := eventShowData{
		Title:         ev.Name,
		Event:         ev,
		Flash:         r.URL.Query().Get("flash"),
		Error:         r.URL.Query().Get("error"),
		InscriptionsN: nInsc,
		HasSchedule:   len(races) > 0,
		UnscheduledN:  unscheduled,
		CoursesTotalN: len(races),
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
	msg := fmt.Sprintf("Import OK : %d inscriptions (+%d / ~%d / soft-%d), %d nouvelles courses",
		result.Total, result.Inserted, result.Updated, result.SoftDeleted, result.CoursesAdded)
	http.Redirect(w, r, fmt.Sprintf("/events/%s?flash=%s", ev.ID, urlEncode(msg)), http.StatusSeeOther)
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

func (s *Server) runImport(r *http.Request, eventID string) (*xlsxparser.MergeResult, error) {
	r.Body = http.MaxBytesReader(nil, r.Body, maxUploadBytes)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		return nil, fmt.Errorf("upload invalide : %w", err)
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		return nil, errors.New("champ 'file' manquant")
	}
	defer file.Close()
	_ = header

	data, err := io.ReadAll(file)
	if err != nil {
		return nil, fmt.Errorf("lecture du fichier : %w", err)
	}

	parsed, err := xlsxparser.Parse(data)
	if err != nil {
		return nil, err
	}
	res, err := xlsxparser.Merge(s.db, eventID, parsed)
	if err != nil {
		return nil, err
	}
	return &res, nil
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

var _ = json.Marshal
