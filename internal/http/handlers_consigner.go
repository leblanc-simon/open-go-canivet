package http

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/sleblanc/open-go-canivet/internal/models"
	"github.com/sleblanc/open-go-canivet/internal/xlsxparser"
)

// handlers_consigner.go — saisie contextuelle d'une fiche du Cahier de
// consignation depuis une ligne d'inscription. Implémente le principe RGPD §3
// de specs/cahier-consignation-rgpd.md : impossible de créer une entrée pour
// une personne qui n'a pas couru chez nous, parce que ce handler exige une
// inscription existante (event_id, dossard) — résolue côté serveur, jamais
// fournie librement par le client.

type consignerPageData struct {
	Title       string
	Event       *models.Event
	Inscription *models.Inscription
	CourseLabel string
	Today       string
	Flash       string
	Error       string
	// Champs préservés en cas d'erreur de validation (pour ne pas perdre la saisie).
	FormSeverite string
	FormNature   string
	FormDateFait string
	FormNotes    string
}

func (s *Server) handleConsignerGET(w http.ResponseWriter, r *http.Request) {
	ev, dossard, ins, ok := s.loadConsignerContext(w, r)
	if !ok {
		return
	}
	label := ins.CourseRaw
	if races, _ := s.races.ListByEvent(ev.ID); len(races) > 0 {
		for _, rc := range races {
			if rc.RaceCode == ins.CourseCode && rc.RaceLabel != "" {
				label = rc.RaceLabel
				break
			}
		}
	}
	s.renderPage(w, "event_consigner.html", consignerPageData{
		Title:        fmt.Sprintf("Consigner dossard %d — %s", dossard, ev.Name),
		Event:        ev,
		Inscription:  ins,
		CourseLabel:  label,
		Today:        time.Now().Format("2006-01-02"),
		Flash:        r.URL.Query().Get("flash"),
		Error:        r.URL.Query().Get("error"),
		FormSeverite: r.URL.Query().Get("severite"),
		FormDateFait: r.URL.Query().Get("date_fait"),
	})
}

func (s *Server) handleConsignerPOST(w http.ResponseWriter, r *http.Request) {
	ev, _, ins, ok := s.loadConsignerContext(w, r)
	if !ok {
		return
	}
	backURL := fmt.Sprintf("/events/%s/inscriptions/%d/consigner", ev.ID, ins.Dossard)
	if err := r.ParseForm(); err != nil {
		redirectWithError(w, r, backURL, err)
		return
	}

	severite := r.PostForm.Get("severite")
	nature := strings.TrimSpace(r.PostForm.Get("nature"))
	dateFait := r.PostForm.Get("date_fait")
	notes := strings.TrimSpace(r.PostForm.Get("notes"))
	includeDog := r.PostForm.Get("include_dog") == "1"

	if !models.ValidConsignationSeverity(severite) {
		redirectWithError(w, r, backURL, errors.New("sévérité invalide"))
		return
	}
	if nature == "" {
		redirectWithError(w, r, backURL, errors.New("nature requise"))
		return
	}

	user := userFromCtx(r)
	var auteurID int64
	if user != nil {
		auteurID = user.ID
	}

	in := models.ConsignationInput{
		Nom:                 ins.Nom,
		Prenom:              ins.Prenom,
		Licence:             ins.Licence,
		DateFait:            dateFait,
		Severite:            severite,
		Nature:              nature,
		Evenement:           ev.Name,
		Notes:               notes,
		EventIDOrigin:       ev.ID,
		InscriptionIDOrigin: ins.ID,
		AuteurUserID:        auteurID,
	}
	if includeDog {
		in.ChienNom = ins.ChienNom
		in.ChienPuceNormalisee = xlsxparser.NormalizePuce(ins.ChienPuceNormalisee)
		if in.ChienPuceNormalisee == "" {
			in.ChienPuceNormalisee = xlsxparser.NormalizePuce(ins.ChienPuce)
		}
	}

	if _, err := s.consignation.Create(in); err != nil {
		redirectWithError(w, r, backURL, err)
		return
	}

	s.audit(r, user, "consignation_create", fmt.Sprintf("event=%s dossard=%d", ev.ID, ins.Dossard),
		fmt.Sprintf("severite=%s nature=%q", severite, nature))
	s.invalidateAllReports()
	redirectWithFlash(w, r, fmt.Sprintf("/events/%s/report", ev.ID),
		fmt.Sprintf("Fiche consignée pour %s %s (dossard %d)", ins.Nom, ins.Prenom, ins.Dossard))
}

// loadConsignerContext résout (event, dossard) → inscription. Renvoie ok=false
// et a déjà répondu si quelque chose manque ou est invalide.
func (s *Server) loadConsignerContext(w http.ResponseWriter, r *http.Request) (*models.Event, int, *models.Inscription, bool) {
	ev, err := s.events.Get(chi.URLParam(r, "id"))
	if err != nil {
		if errors.Is(err, models.ErrEventNotFound) {
			http.NotFound(w, r)
			return nil, 0, nil, false
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return nil, 0, nil, false
	}
	dossard, err := strconv.Atoi(chi.URLParam(r, "dossard"))
	if err != nil || dossard <= 0 {
		http.Error(w, "dossard invalide", http.StatusBadRequest)
		return nil, 0, nil, false
	}
	ins, err := s.inscriptions.GetByDossard(ev.ID, dossard)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return nil, 0, nil, false
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return nil, 0, nil, false
	}
	return ev, dossard, ins, true
}
