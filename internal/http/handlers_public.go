package http

import (
	"encoding/base64"
	"errors"
	"html/template"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"rsc.io/qr"

	"github.com/sleblanc/open-go-canivet/internal/checks"
	"github.com/sleblanc/open-go-canivet/internal/models"
)

type publicReportData struct {
	Title    string
	Event    *models.Event
	Report   *checks.Report
	Summary  []reportSummaryRow
	IsPublic bool
	Token    string
}

type eventShareData struct {
	Title     string
	Event     *models.Event
	PublicURL string
	QRDataURL template.URL
}

func (s *Server) handlePublicReport(w http.ResponseWriter, r *http.Request) {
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
	report, err := s.runner.RunForEvent(ev)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	summary := make([]reportSummaryRow, 0, len(report.Sections))
	for _, sec := range report.Sections {
		summary = append(summary, reportSummaryRow{
			CheckType: sec.CheckType,
			Title:     sec.Title,
			Count:     sec.Count(),
			Severity:  sec.Severity,
			Anchor:    "sec-" + sec.CheckType,
		})
	}
	s.renderPage(w, "public_report.html", publicReportData{
		Title:    ev.Name + " — Rapport public",
		Event:    ev,
		Report:   report,
		Summary:  summary,
		IsPublic: true,
		Token:    token,
	})
}

func (s *Server) apiPublicReport(w http.ResponseWriter, r *http.Request) {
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
	report, err := s.runner.RunForEvent(ev)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handleEventShare(w http.ResponseWriter, r *http.Request) {
	ev, err := s.events.Get(chi.URLParam(r, "id"))
	if err != nil {
		if errors.Is(err, models.ErrEventNotFound) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	base := strings.TrimRight(s.cfg.BaseURL, "/")
	publicURL := base + "/public/" + ev.PublicToken
	qrData := template.URL("")
	if code, err := qr.Encode(publicURL, qr.M); err == nil {
		qrData = template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(code.PNG()))
	}
	s.renderPage(w, "event_share.html", eventShareData{
		Title:     ev.Name + " — Partage",
		Event:     ev,
		PublicURL: publicURL,
		QRDataURL: qrData,
	})
}
