package http

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/sleblanc/open-go-canivet/internal/models"
)

type eventInscriptionsData struct {
	Title         string
	Event         *models.Event
	InscriptionsN int
	// PayloadJSON est sérialisé en data-attribute ; html/template échappe pour
	// le contexte attribut, le client lit via .dataset.payload + JSON.parse.
	PayloadJSON string
}

func (s *Server) handleEventInscriptions(w http.ResponseWriter, r *http.Request) {
	ev, err := s.events.Get(chi.URLParam(r, "id"))
	if err != nil {
		if errors.Is(err, models.ErrEventNotFound) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	items, err := s.inscriptions.ListByEvent(ev.ID, false)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	races, err := s.races.ListByEvent(ev.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	raceLabels := make(map[string]string, len(races))
	for _, rc := range races {
		raceLabels[rc.RaceCode] = rc.RaceLabel
	}

	payload := struct {
		Inscriptions []models.Inscription `json:"inscriptions"`
		RaceLabels   map[string]string    `json:"race_labels"`
	}{Inscriptions: items, RaceLabels: raceLabels}

	raw, err := json.Marshal(payload)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	s.renderPage(w, "event_inscriptions.html", eventInscriptionsData{
		Title:         ev.Name + " — Inscriptions",
		Event:         ev,
		InscriptionsN: len(items),
		PayloadJSON:   string(raw),
	})
}
