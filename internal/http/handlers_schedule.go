package http

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/sleblanc/open-go-canivet/internal/models"
)

type eventScheduleData struct {
	Title string
	Event *models.Event
	Races []models.RaceSchedule
	Flash string
	Error string
}

func (s *Server) handleEventSchedule(w http.ResponseWriter, r *http.Request) {
	ev, err := s.events.Get(chi.URLParam(r, "id"))
	if err != nil {
		if errors.Is(err, models.ErrEventNotFound) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	races, err := s.races.ListByEvent(ev.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.renderPage(w, "event_schedule.html", eventScheduleData{
		Title: ev.Name + " — Horaires",
		Event: ev,
		Races: races,
		Flash: r.URL.Query().Get("flash"),
		Error: r.URL.Query().Get("error"),
	})
}

func (s *Server) handleRaceUpdate(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	code := chi.URLParam(r, "code")
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	if err := s.races.SetStartTime(id, code, r.PostForm.Get("start_time")); err != nil {
		http.Redirect(w, r, fmt.Sprintf("/events/%s/schedule?error=%s", id, urlEncode(err.Error())), http.StatusSeeOther)
		return
	}
	s.hub.Broadcast(id, WSMessage{
		Type:    "race_schedule_updated",
		Payload: map[string]string{"race_code": code, "start_time": r.PostForm.Get("start_time")},
	})
	s.invalidateEventReport(id)
	http.Redirect(w, r, fmt.Sprintf("/events/%s/schedule?flash=%s", id, urlEncode("Horaire enregistré")), http.StatusSeeOther)
}

func (s *Server) apiRacesList(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	races, err := s.races.ListByEvent(id)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, races)
}

// handleRaceOptionToggle gère la bascule des options "longue course" et
// "surveillance cadet" depuis le formulaire HTML de la page horaires.
// kind = "long" ou "cadet".
func (s *Server) handleRaceOptionToggle(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		code := chi.URLParam(r, "code")
		if err := r.ParseForm(); err != nil {
			http.Error(w, "invalid form", http.StatusBadRequest)
			return
		}
		v := r.PostForm.Get("value") == "1"
		var err error
		switch kind {
		case "long":
			err = s.races.SetLongCourse(id, code, v)
		case "cadet":
			err = s.races.SetCadetWatch(id, code, v)
		}
		if err != nil {
			http.Redirect(w, r, fmt.Sprintf("/events/%s/schedule?error=%s", id, urlEncode(err.Error())), http.StatusSeeOther)
			return
		}
		s.invalidateEventReport(id)
		http.Redirect(w, r, fmt.Sprintf("/events/%s/schedule?flash=%s", id, urlEncode("Option mise à jour")), http.StatusSeeOther)
	}
}

func (s *Server) apiRaceLongCourse(w http.ResponseWriter, r *http.Request) {
	s.apiRaceOptionUpdate(w, r, "long")
}

func (s *Server) apiRaceCadetWatch(w http.ResponseWriter, r *http.Request) {
	s.apiRaceOptionUpdate(w, r, "cadet")
}

func (s *Server) apiRaceOptionUpdate(w http.ResponseWriter, r *http.Request, kind string) {
	id := chi.URLParam(r, "id")
	code := chi.URLParam(r, "code")
	var body struct {
		Value bool `json:"value"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, err)
		return
	}
	var err error
	switch kind {
	case "long":
		err = s.races.SetLongCourse(id, code, body.Value)
	case "cadet":
		err = s.races.SetCadetWatch(id, code, body.Value)
	}
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, models.ErrRaceNotFound) {
			status = http.StatusNotFound
		}
		writeJSONError(w, status, err)
		return
	}
	s.invalidateEventReport(id)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) apiRaceUpdate(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	code := chi.URLParam(r, "code")
	var body struct {
		StartTime string `json:"start_time"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.races.SetStartTime(id, code, body.StartTime); err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, models.ErrRaceNotFound) {
			status = http.StatusNotFound
		}
		writeJSONError(w, status, err)
		return
	}
	s.hub.Broadcast(id, WSMessage{
		Type:    "race_schedule_updated",
		Payload: map[string]string{"race_code": code, "start_time": body.StartTime},
	})
	s.invalidateEventReport(id)
	w.WriteHeader(http.StatusNoContent)
}
