package http

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/sleblanc/open-go-canivet/internal/models"
)

func (s *Server) handleWSAdmin(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if _, err := s.events.Get(id); err != nil {
		if errors.Is(err, models.ErrEventNotFound) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.hub.ServeWS(w, r, id)
}

func (s *Server) handleWSPublic(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	ev, err := s.events.GetByPublicToken(token)
	if err != nil {
		if errors.Is(err, models.ErrEventNotFound) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.hub.ServeWS(w, r, ev.ID)
}
