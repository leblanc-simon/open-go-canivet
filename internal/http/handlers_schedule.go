package http

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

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

// handleRacesBulkUpdate enregistre les horaires de toutes les courses en une
// seule requête. Les champs race_code et start_time arrivent sous forme de
// tableaux parallèles (ordre du DOM). Un champ "only" limite l'enregistrement à
// une seule course : c'est le bouton par ligne, qui partage le même formulaire.
func (s *Server) handleRacesBulkUpdate(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	codes := r.PostForm["race_code"]
	times := r.PostForm["start_time"]
	if len(codes) != len(times) {
		s.redirectSchedule(w, r, id, "", "Formulaire incohérent, rechargez la page")
		return
	}
	only := r.PostForm.Get("only")

	races, err := s.races.ListByEvent(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	current := make(map[string]string, len(races))
	for _, race := range races {
		if race.StartTime != nil {
			current[race.RaceCode] = *race.StartTime
		} else {
			current[race.RaceCode] = ""
		}
	}

	// Tout valider avant d'écrire : une saisie invalide ne doit pas laisser la
	// moitié des horaires enregistrés.
	type change struct{ code, startTime string }
	changes := make([]change, 0, len(codes))
	for i, code := range codes {
		if only != "" && code != only {
			continue
		}
		prev, known := current[code]
		if !known {
			s.redirectSchedule(w, r, id, "", fmt.Sprintf("Course inconnue : %s", code))
			return
		}
		startTime := strings.TrimSpace(times[i])
		if startTime != "" && !models.IsValidHHMM(startTime) {
			s.redirectSchedule(w, r, id, "", fmt.Sprintf("Horaire invalide pour %s : %s", code, startTime))
			return
		}
		if startTime == prev {
			continue
		}
		changes = append(changes, change{code: code, startTime: startTime})
	}

	for _, c := range changes {
		if err := s.races.SetStartTime(id, c.code, c.startTime); err != nil {
			s.redirectSchedule(w, r, id, "", err.Error())
			return
		}
		s.hub.Broadcast(id, WSMessage{
			Type:    "race_schedule_updated",
			Payload: map[string]string{"race_code": c.code, "start_time": c.startTime},
		})
	}

	if len(changes) == 0 {
		s.redirectSchedule(w, r, id, "Aucun horaire modifié", "")
		return
	}
	s.invalidateEventReport(id)
	msg := fmt.Sprintf("%d horaires enregistrés", len(changes))
	if len(changes) == 1 {
		msg = "Horaire enregistré"
	}
	s.redirectSchedule(w, r, id, msg, "")
}

func (s *Server) redirectSchedule(w http.ResponseWriter, r *http.Request, eventID, flash, errMsg string) {
	key, msg := "flash", flash
	if errMsg != "" {
		key, msg = "error", errMsg
	}
	http.Redirect(w, r, fmt.Sprintf("/events/%s/schedule?%s=%s", eventID, key, urlEncode(msg)), http.StatusSeeOther)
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
