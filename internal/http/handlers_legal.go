package http

import (
	"net/http"
)

type legalPageData struct {
	Title string
}

func (s *Server) handleLegalPage(w http.ResponseWriter, r *http.Request) {
	s.renderPage(w, "legal.html", legalPageData{Title: "Informations RGPD"})
}
