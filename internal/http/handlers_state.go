package http

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/sleblanc/open-go-canivet/internal/models"
)

type reportStateBody struct {
	CheckType string `json:"check_type"`
	ItemKey   string `json:"item_key"`
	Checked   bool   `json:"checked"`
	Comment   string `json:"comment"`
}

func (s *Server) handleReportStateAdmin(w http.ResponseWriter, r *http.Request) {
	evID := chi.URLParam(r, "id")
	ev, err := s.events.Get(evID)
	if err != nil {
		if errors.Is(err, models.ErrEventNotFound) {
			writeJSONError(w, http.StatusNotFound, err)
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err)
		return
	}
	s.applyReportState(w, r, ev)
}

func (s *Server) handleReportStatePublic(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	ev, err := s.events.GetByPublicToken(token)
	if err != nil {
		if errors.Is(err, models.ErrEventNotFound) {
			writeJSONError(w, http.StatusNotFound, err)
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err)
		return
	}
	s.applyReportState(w, r, ev)
}

func (s *Server) applyReportState(w http.ResponseWriter, r *http.Request, ev *models.Event) {
	var body reportStateBody
	if err := parseJSON(r, &body); err != nil {
		writeJSONError(w, http.StatusBadRequest, err)
		return
	}
	st, err := s.states.Upsert(ev.ID, body.CheckType, body.ItemKey, body.Checked, body.Comment)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err)
		return
	}
	s.hub.Broadcast(ev.ID, WSMessage{
		Type:    "state_updated",
		Payload: st,
	})
	writeJSON(w, http.StatusOK, st)
}
