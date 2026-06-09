package http

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/sleblanc/open-go-canivet/internal/checks"
	"github.com/sleblanc/open-go-canivet/internal/models"
)

type eventReportData struct {
	Title    string
	Event    *models.Event
	Report   *checks.Report
	Summary  []reportSummaryRow
	Severity checks.Severity
}

type reportSummaryRow struct {
	CheckType string
	Title     string
	Count     int
	Severity  checks.Severity
	Anchor    string
}

func (s *Server) handleEventReport(w http.ResponseWriter, r *http.Request) {
	ev, err := s.events.Get(chi.URLParam(r, "id"))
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

	s.renderPage(w, "event_report.html", eventReportData{
		Title:   ev.Name + " — Rapport",
		Event:   ev,
		Report:  report,
		Summary: summary,
	})
}

func (s *Server) apiEventReport(w http.ResponseWriter, r *http.Request) {
	ev, err := s.events.Get(chi.URLParam(r, "id"))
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
