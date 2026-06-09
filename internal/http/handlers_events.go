package http

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/sleblanc/open-go-canivet/internal/models"
)

type indexData struct {
	Title  string
	Events []models.Event
	Flash  string
}

type eventNewData struct {
	Title       string
	Error       string
	FormName    string
	FormEdition string
	FormDate    string
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	events, err := s.events.List()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	data := indexData{
		Title:  "Événements",
		Events: events,
		Flash:  r.URL.Query().Get("flash"),
	}
	s.renderPage(w, "index.html", data)
}

func (s *Server) handleEventNewForm(w http.ResponseWriter, r *http.Request) {
	data := eventNewData{Title: "Nouvel événement"}
	s.renderPage(w, "event_new.html", data)
}

func (s *Server) handleEventCreate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}

	input, formErr := parseEventForm(r.PostForm.Get("name"), r.PostForm.Get("edition_number"), r.PostForm.Get("event_date"))

	render := func(msg string) {
		s.renderPage(w, "event_new.html", eventNewData{
			Title:       "Nouvel événement",
			Error:       msg,
			FormName:    r.PostForm.Get("name"),
			FormEdition: r.PostForm.Get("edition_number"),
			FormDate:    r.PostForm.Get("event_date"),
		})
	}

	if formErr != nil {
		render(formErr.Error())
		return
	}

	if _, err := s.events.Create(input); err != nil {
		render(err.Error())
		return
	}
	http.Redirect(w, r, "/?flash=Événement+créé", http.StatusSeeOther)
}

func (s *Server) handleEventDelete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.events.Delete(id); err != nil {
		if errors.Is(err, models.ErrEventNotFound) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/?flash=Événement+supprimé", http.StatusSeeOther)
}

// --- API JSON ---

func (s *Server) apiEventsList(w http.ResponseWriter, r *http.Request) {
	events, err := s.events.List()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, events)
}

func (s *Server) apiEventsCreate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name          string `json:"name"`
		EditionNumber *int   `json:"edition_number"`
		EventDate     string `json:"event_date"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, err)
		return
	}
	ev, err := s.events.Create(models.EventInput{
		Name:          body.Name,
		EditionNumber: body.EditionNumber,
		EventDate:     body.EventDate,
	})
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, ev)
}

func (s *Server) apiEventsGet(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	ev, err := s.events.Get(id)
	if err != nil {
		if errors.Is(err, models.ErrEventNotFound) {
			writeJSONError(w, http.StatusNotFound, err)
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, ev)
}

func (s *Server) apiEventsDelete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.events.Delete(id); err != nil {
		if errors.Is(err, models.ErrEventNotFound) {
			writeJSONError(w, http.StatusNotFound, err)
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- helpers ---

func (s *Server) renderPage(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.render.Render(w, name, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func parseEventForm(name, edition, date string) (models.EventInput, error) {
	in := models.EventInput{
		Name:      strings.TrimSpace(name),
		EventDate: strings.TrimSpace(date),
	}
	if edition = strings.TrimSpace(edition); edition != "" {
		n, err := strconv.Atoi(edition)
		if err != nil {
			return in, errors.New("le numéro d'édition doit être un entier")
		}
		in.EditionNumber = &n
	}
	return in, nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func parseJSON(r *http.Request, dst any) error {
	return json.NewDecoder(r.Body).Decode(dst)
}
