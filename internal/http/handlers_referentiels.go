package http

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/sleblanc/open-go-canivet/internal/models"
	"github.com/sleblanc/open-go-canivet/internal/xlsxparser"
)

// ============================================================
// Races catégorisées
// ============================================================

type breedsPageData struct {
	Title  string
	Breeds []models.CategorizedBreed
	Flash  string
	Error  string
}

func (s *Server) handleBreedsPage(w http.ResponseWriter, r *http.Request) {
	list, err := s.breeds.List()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.renderPage(w, "ref_breeds.html", breedsPageData{
		Title:  "Races catégorisées",
		Breeds: list,
		Flash:  r.URL.Query().Get("flash"),
		Error:  r.URL.Query().Get("error"),
	})
}

func (s *Server) handleBreedsCreate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		redirectWithError(w, r, "/referentiels/breeds", err)
		return
	}
	_, err := s.breeds.Create(models.CategorizedBreedInput{
		BreedPattern:       r.PostForm.Get("breed_pattern"),
		Category:           r.PostForm.Get("category"),
		CategorizationText: r.PostForm.Get("categorization_text"),
		Notes:              r.PostForm.Get("notes"),
	})
	if err != nil {
		redirectWithError(w, r, "/referentiels/breeds", err)
		return
	}
	s.invalidateAllReports()
	redirectWithFlash(w, r, "/referentiels/breeds", "Race ajoutée")
}

func (s *Server) handleBreedsDelete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err := s.breeds.Delete(id); err != nil {
		redirectWithError(w, r, "/referentiels/breeds", err)
		return
	}
	s.invalidateAllReports()
	redirectWithFlash(w, r, "/referentiels/breeds", "Race supprimée")
}

// ============================================================
// Chiens mordeurs
// ============================================================

type bitingPageData struct {
	Title string
	Items []models.BitingDog
	Flash string
	Error string
}

func (s *Server) handleBitingPage(w http.ResponseWriter, r *http.Request) {
	list, err := s.biting.List()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.renderPage(w, "ref_biting.html", bitingPageData{
		Title: "Chiens mordeurs",
		Items: list,
		Flash: r.URL.Query().Get("flash"),
		Error: r.URL.Query().Get("error"),
	})
}

func (s *Server) handleBitingCreate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		redirectWithError(w, r, "/referentiels/biting-dogs", err)
		return
	}
	_, err := s.biting.Create(models.BitingDogInput{
		ChienPuce:    r.PostForm.Get("chien_puce"),
		ChienNom:     r.PostForm.Get("chien_nom"),
		Proprietaire: r.PostForm.Get("proprietaire"),
		DateConstat:  r.PostForm.Get("date_constat"),
		Penalite:     r.PostForm.Get("penalite"),
		Notes:        r.PostForm.Get("notes"),
	})
	if err != nil {
		redirectWithError(w, r, "/referentiels/biting-dogs", err)
		return
	}
	s.invalidateAllReports()
	redirectWithFlash(w, r, "/referentiels/biting-dogs", "Chien ajouté")
}

func (s *Server) handleBitingDelete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err := s.biting.Delete(id); err != nil {
		redirectWithError(w, r, "/referentiels/biting-dogs", err)
		return
	}
	s.invalidateAllReports()
	redirectWithFlash(w, r, "/referentiels/biting-dogs", "Chien supprimé")
}

// ============================================================
// Cahier de consignation
// ============================================================

type consignationPageData struct {
	Title string
	Items []models.ConsignationEntry
	Flash string
	Error string
}

func (s *Server) handleConsignationPage(w http.ResponseWriter, r *http.Request) {
	list, err := s.consignation.List()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.renderPage(w, "ref_consignation.html", consignationPageData{
		Title: "Cahier de consignation",
		Items: list,
		Flash: r.URL.Query().Get("flash"),
		Error: r.URL.Query().Get("error"),
	})
}

// handleConsignationCreate — saisie hors-contexte (admin uniquement, route déjà
// protégée). Contourne le garde-fou RGPD §3.3 : aucune liaison event/inscription
// n'est créée. Exige une confirmation explicite + une justification, et trace
// l'opération avec la mention "freeform" dans l'audit log.
func (s *Server) handleConsignationCreate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		redirectWithError(w, r, "/referentiels/consignation", err)
		return
	}
	if r.PostForm.Get("confirm_bypass") != "1" {
		redirectWithError(w, r, "/referentiels/consignation",
			errors.New("confirmation requise : la saisie hors-contexte doit être explicitement acceptée"))
		return
	}
	justification := strings.TrimSpace(r.PostForm.Get("justification"))
	if justification == "" {
		redirectWithError(w, r, "/referentiels/consignation",
			errors.New("justification obligatoire pour une saisie hors-contexte"))
		return
	}
	user := userFromCtx(r)
	var auteurID int64
	if user != nil {
		auteurID = user.ID
	}

	nom := r.PostForm.Get("nom")
	prenom := r.PostForm.Get("prenom")
	severite := r.PostForm.Get("severite")
	id, err := s.consignation.Create(models.ConsignationInput{
		Nom:          nom,
		Prenom:       prenom,
		Licence:      r.PostForm.Get("licence"),
		DateFait:     r.PostForm.Get("date_fait"),
		Severite:     severite,
		Nature:       r.PostForm.Get("nature"),
		Evenement:    r.PostForm.Get("evenement"),
		Notes:        r.PostForm.Get("notes"),
		AuteurUserID: auteurID,
		// EventIDOrigin et InscriptionIDOrigin volontairement vides : c'est ce qui
		// marque la fiche comme "freeform" dans la table.
	})
	if err != nil {
		redirectWithError(w, r, "/referentiels/consignation", err)
		return
	}
	s.audit(r, user, "consignation_create_freeform", fmt.Sprintf("entry=%d", id),
		fmt.Sprintf("nom=%q prenom=%q severite=%s justification=%q", nom, prenom, severite, justification))
	s.invalidateAllReports()
	redirectWithFlash(w, r, "/referentiels/consignation", "Entrée ajoutée (hors-contexte, audit log marqué)")
}

func (s *Server) handleConsignationDelete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err := s.consignation.Delete(id); err != nil {
		redirectWithError(w, r, "/referentiels/consignation", err)
		return
	}
	s.invalidateAllReports()
	redirectWithFlash(w, r, "/referentiels/consignation", "Entrée supprimée")
}

// handleConsignationImportXLSX — import du Cahier de consignation FFSLC.
// Implémente le principe RGPD §3 de specs/cahier-consignation-rgpd.md :
// seules les lignes correspondant à une inscription existante chez nous sont
// insérées. Les autres sont comptées et ignorées (jamais persistées).
// dry_run=1 → parse + match + stats, sans insertion.
func (s *Server) handleConsignationImportXLSX(w http.ResponseWriter, r *http.Request) {
	const maxUpload = 10 << 20
	r.Body = http.MaxBytesReader(nil, r.Body, maxUpload)
	if err := r.ParseMultipartForm(maxUpload); err != nil {
		redirectWithError(w, r, "/referentiels/consignation", err)
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		redirectWithError(w, r, "/referentiels/consignation", errors.New("champ 'file' requis"))
		return
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		redirectWithError(w, r, "/referentiels/consignation", err)
		return
	}
	parsed, err := xlsxparser.ParseCahierConsignation(data)
	if err != nil {
		redirectWithError(w, r, "/referentiels/consignation", fmt.Errorf("XLSX invalide : %w", err))
		return
	}

	idx, err := s.inscriptions.BuildMatchIndex()
	if err != nil {
		redirectWithError(w, r, "/referentiels/consignation", err)
		return
	}

	user := userFromCtx(r)
	var auteurID int64
	if user != nil {
		auteurID = user.ID
	}

	consignations, droppedC := resolveConsignations(parsed.Penalties, idx, auteurID)
	incivilites, droppedI := resolveConsignations(parsed.Incivilites, idx, auteurID)
	biting, droppedB := resolveBiting(parsed.Biting, idx, auteurID)

	dryRun := r.PostForm.Get("dry_run") == "1"
	if dryRun {
		msg := fmt.Sprintf(
			"Aperçu (aucune insertion) — Pénalités : %d matchées / %d ignorées · Incivilités : %d matchées / %d ignorées · Chiens mordeurs : %d matchées / %d ignorées",
			len(consignations), droppedC,
			len(incivilites), droppedI,
			len(biting), droppedB,
		)
		s.audit(r, user, "consignation_import_preview", "consignation",
			fmt.Sprintf("penal_match=%d penal_drop=%d inciv_match=%d inciv_drop=%d biting_match=%d biting_drop=%d",
				len(consignations), droppedC, len(incivilites), droppedI, len(biting), droppedB))
		redirectWithFlash(w, r, "/referentiels/consignation", msg)
		return
	}

	resC, err := s.consignation.BulkImport(consignations)
	if err != nil {
		redirectWithError(w, r, "/referentiels/consignation", err)
		return
	}
	resI, err := s.consignation.BulkImport(incivilites)
	if err != nil {
		redirectWithError(w, r, "/referentiels/consignation", err)
		return
	}
	resB, err := s.biting.BulkImport(biting)
	if err != nil {
		redirectWithError(w, r, "/referentiels/consignation", err)
		return
	}

	s.invalidateAllReports()
	s.audit(r, user, "consignation_import_commit", "consignation",
		fmt.Sprintf("penal_ins=%d penal_dup=%d penal_drop=%d inciv_ins=%d inciv_dup=%d inciv_drop=%d biting_ins=%d biting_dup=%d biting_drop=%d",
			resC.Inserted, resC.Duplicates, droppedC+resC.SkippedNoMatch+resC.SkippedInvalid,
			resI.Inserted, resI.Duplicates, droppedI+resI.SkippedNoMatch+resI.SkippedInvalid,
			resB.Inserted, resB.Duplicates, droppedB+resB.SkippedNoMatch+resB.SkippedInvalid))

	msg := fmt.Sprintf(
		"Import : Pénalités %d ajoutées / %d doublons / %d hors course · Incivilités %d / %d / %d · Chiens mordeurs %d / %d / %d",
		resC.Inserted, resC.Duplicates, droppedC,
		resI.Inserted, resI.Duplicates, droppedI,
		resB.Inserted, resB.Duplicates, droppedB,
	)
	redirectWithFlash(w, r, "/referentiels/consignation", msg)
}

// resolveConsignations applique le filtre §3 : ne garde que les lignes dont
// (licence) ou (nom,prenom) ou (puce chien) matche une inscription existante.
func resolveConsignations(rows []xlsxparser.ConsignationRow, idx *models.MatchIndex, auteur int64) ([]models.ConsignationInput, int) {
	out := make([]models.ConsignationInput, 0, len(rows))
	dropped := 0
	for _, r := range rows {
		ref, ok := idx.Lookup(r.Licence, r.Nom, r.Prenom, r.ChienPuce)
		if !ok {
			dropped++
			continue
		}
		out = append(out, models.ConsignationInput{
			Nom: r.Nom, Prenom: r.Prenom, Licence: r.Licence,
			DateFait: r.DateFait, Severite: r.Severite, Nature: r.Nature,
			Evenement: r.Evenement, Notes: r.Notes,
			ChienNom: r.ChienNom, ChienPuceNormalisee: xlsxparser.NormalizePuce(r.ChienPuce),
			EventIDOrigin: ref.EventID, InscriptionIDOrigin: ref.InscriptionID,
			AuteurUserID: auteur,
		})
	}
	return out, dropped
}

func resolveBiting(rows []xlsxparser.BitingDogRow, idx *models.MatchIndex, auteur int64) ([]models.BitingDogInput, int) {
	out := make([]models.BitingDogInput, 0, len(rows))
	dropped := 0
	for _, r := range rows {
		ref, ok := idx.Lookup(r.Licence, r.ProprietaireNom, r.ProprietairePrenom, r.ChienPuce)
		if !ok {
			dropped++
			continue
		}
		out = append(out, models.BitingDogInput{
			ChienPuce:           r.ChienPuce,
			ChienNom:            r.ChienNom,
			ProprietaireNom:     r.ProprietaireNom,
			ProprietairePrenom:  r.ProprietairePrenom,
			ProprietaireLicence: r.Licence,
			DateConstat:         r.DateConstat,
			Penalite:            r.Penalite,
			Notes:               r.Notes,
			EventIDOrigin:       ref.EventID, InscriptionIDOrigin: ref.InscriptionID,
			AuteurUserID: auteur,
		})
	}
	return out, dropped
}

// ============================================================
// Licenciés connus
// ============================================================

type licenseesPageData struct {
	Title     string
	Items     []models.KnownLicensee
	Total     int
	Page      int
	PageSize  int
	PageCount int
	Search    string
	Flash     string
	Error     string
}

const licenseesPageSize = 50

func (s *Server) handleLicenseesPage(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	search := r.URL.Query().Get("q")
	list, total, err := s.licensees.List(licenseesPageSize, (page-1)*licenseesPageSize, search)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	pc := (total + licenseesPageSize - 1) / licenseesPageSize
	if pc == 0 {
		pc = 1
	}
	s.renderPage(w, "ref_licensees.html", licenseesPageData{
		Title: "Licenciés connus", Items: list,
		Total: total, Page: page, PageSize: licenseesPageSize, PageCount: pc,
		Search: search,
		Flash:  r.URL.Query().Get("flash"),
		Error:  r.URL.Query().Get("error"),
	})
}

func (s *Server) handleLicenseesCreate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		redirectWithError(w, r, "/referentiels/licensees", err)
		return
	}
	_, err := s.licensees.Create(models.LicenseeInput{
		Nom:        r.PostForm.Get("nom"),
		Prenom:     r.PostForm.Get("prenom"),
		Licence:    r.PostForm.Get("licence"),
		Federation: r.PostForm.Get("federation"),
		Statut:     r.PostForm.Get("statut"),
	})
	if err != nil {
		redirectWithError(w, r, "/referentiels/licensees", err)
		return
	}
	s.invalidateAllReports()
	redirectWithFlash(w, r, "/referentiels/licensees", "Licencié ajouté")
}

func (s *Server) handleLicenseesDelete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err := s.licensees.Delete(id); err != nil {
		redirectWithError(w, r, "/referentiels/licensees", err)
		return
	}
	s.invalidateAllReports()
	redirectWithFlash(w, r, "/referentiels/licensees", "Licencié supprimé")
}

func (s *Server) handleLicenseesImportCSV(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(nil, r.Body, 5<<20)
	if err := r.ParseMultipartForm(5 << 20); err != nil {
		redirectWithError(w, r, "/referentiels/licensees", err)
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		redirectWithError(w, r, "/referentiels/licensees", errors.New("champ 'file' requis"))
		return
	}
	defer file.Close()

	reader := csv.NewReader(file)
	reader.FieldsPerRecord = -1
	rows, err := reader.ReadAll()
	if err != nil {
		redirectWithError(w, r, "/referentiels/licensees", fmt.Errorf("CSV invalide : %w", err))
		return
	}
	if len(rows) < 2 {
		redirectWithError(w, r, "/referentiels/licensees", errors.New("CSV vide (header + 1 ligne minimum)"))
		return
	}
	header := rows[0]
	idx := map[string]int{}
	for i, h := range header {
		idx[h] = i
	}
	required := []string{"nom", "prenom", "licence", "federation", "statut"}
	for _, k := range required {
		if _, ok := idx[k]; !ok {
			redirectWithError(w, r, "/referentiels/licensees", fmt.Errorf("header CSV : colonne %q manquante", k))
			return
		}
	}

	records := make([]models.LicenseeInput, 0, len(rows)-1)
	for _, row := range rows[1:] {
		get := func(k string) string {
			i, ok := idx[k]
			if !ok || i >= len(row) {
				return ""
			}
			return row[i]
		}
		records = append(records, models.LicenseeInput{
			Nom:        get("nom"),
			Prenom:     get("prenom"),
			Licence:    get("licence"),
			Federation: get("federation"),
			Statut:     get("statut"),
		})
	}
	res, err := s.licensees.BulkUpsert(records)
	if err != nil {
		redirectWithError(w, r, "/referentiels/licensees", err)
		return
	}
	s.invalidateAllReports()
	redirectWithFlash(w, r, "/referentiels/licensees", fmt.Sprintf("Import CSV : %d ajoutés · %d mis à jour", res.Inserted, res.Updated))
}

// ============================================================
// Catégories jeunes
// ============================================================

type youthPageData struct {
	Title string
	Items []models.YouthCategory
	Flash string
	Error string
}

func (s *Server) handleYouthPage(w http.ResponseWriter, r *http.Request) {
	list, err := s.youth.List()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.renderPage(w, "ref_youth.html", youthPageData{
		Title: "Catégories jeunes",
		Items: list,
		Flash: r.URL.Query().Get("flash"),
		Error: r.URL.Query().Get("error"),
	})
}

func (s *Server) handleYouthUpsert(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		redirectWithError(w, r, "/referentiels/youth-categories", err)
		return
	}
	err := s.youth.Upsert(models.YouthCategory{
		Code:   r.PostForm.Get("code"),
		Type:   r.PostForm.Get("type"),
		Gender: r.PostForm.Get("gender"),
	})
	if err != nil {
		redirectWithError(w, r, "/referentiels/youth-categories", err)
		return
	}
	s.invalidateAllReports()
	redirectWithFlash(w, r, "/referentiels/youth-categories", "Catégorie enregistrée")
}

func (s *Server) handleYouthDelete(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")
	if err := s.youth.Delete(code); err != nil {
		redirectWithError(w, r, "/referentiels/youth-categories", err)
		return
	}
	s.invalidateAllReports()
	redirectWithFlash(w, r, "/referentiels/youth-categories", "Catégorie supprimée")
}

// ============================================================
// Règles métier
// ============================================================

type businessRulesPageData struct {
	Title string
	Rules []models.BusinessRule
	Flash string
	Error string
}

func (s *Server) handleBusinessRulesPage(w http.ResponseWriter, r *http.Request) {
	list, err := s.rules.List()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.renderPage(w, "business_rules.html", businessRulesPageData{
		Title: "Règles métier",
		Rules: list,
		Flash: r.URL.Query().Get("flash"),
		Error: r.URL.Query().Get("error"),
	})
}

func (s *Server) handleBusinessRuleUpdate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		redirectWithError(w, r, "/business-rules", err)
		return
	}
	key := chi.URLParam(r, "key")
	if err := s.rules.Set(key, r.PostForm.Get("value")); err != nil {
		redirectWithError(w, r, "/business-rules", err)
		return
	}
	s.invalidateAllReports()
	redirectWithFlash(w, r, "/business-rules", "Règle mise à jour")
}

func (s *Server) apiBusinessRulesList(w http.ResponseWriter, r *http.Request) {
	list, err := s.rules.List()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) apiBusinessRuleUpdate(w http.ResponseWriter, r *http.Request) {
	key := chi.URLParam(r, "key")
	var body struct {
		Value string `json:"value"`
	}
	if err := parseJSON(r, &body); err != nil {
		writeJSONError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.rules.Set(key, body.Value); err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, models.ErrReferentialNotFound) {
			status = http.StatusNotFound
		}
		writeJSONError(w, status, err)
		return
	}
	s.invalidateAllReports()
	w.WriteHeader(http.StatusNoContent)
}

// ============================================================
// Accompagnateur override
// ============================================================

func (s *Server) handleAccompagnateurOverride(w http.ResponseWriter, r *http.Request) {
	evID := chi.URLParam(r, "id")
	dossard, err := strconv.Atoi(chi.URLParam(r, "dossard"))
	if err != nil {
		http.Error(w, "dossard invalide", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		redirectWithError(w, r, fmt.Sprintf("/events/%s/report", evID), err)
		return
	}
	licence := r.PostForm.Get("licence")
	federation := r.PostForm.Get("federation")
	statut := r.PostForm.Get("statut")

	if licence == "" && statut == "" && federation == "" {
		if err := s.overrides.Delete(evID, dossard); err != nil && !errors.Is(err, models.ErrReferentialNotFound) {
			redirectWithError(w, r, fmt.Sprintf("/events/%s/report", evID), err)
			return
		}
	} else if err := s.overrides.Upsert(evID, dossard, licence, federation, statut); err != nil {
		redirectWithError(w, r, fmt.Sprintf("/events/%s/report", evID), err)
		return
	}
	s.invalidateEventReport(evID)
	redirectWithFlash(w, r, fmt.Sprintf("/events/%s/report", evID), "Accompagnateur mis à jour")
}

func (s *Server) apiAccompagnateurOverride(w http.ResponseWriter, r *http.Request) {
	evID := chi.URLParam(r, "id")
	dossard, err := strconv.Atoi(chi.URLParam(r, "dossard"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err)
		return
	}
	var body struct {
		Licence    string `json:"licence"`
		Federation string `json:"federation"`
		Statut     string `json:"statut"`
	}
	if err := parseJSON(r, &body); err != nil {
		writeJSONError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.overrides.Upsert(evID, dossard, body.Licence, body.Federation, body.Statut); err != nil {
		writeJSONError(w, http.StatusBadRequest, err)
		return
	}
	s.invalidateEventReport(evID)
	w.WriteHeader(http.StatusNoContent)
}

// ============================================================
// helpers (redirects)
// ============================================================

func redirectWithFlash(w http.ResponseWriter, r *http.Request, base, msg string) {
	http.Redirect(w, r, base+"?flash="+urlEncode(msg), http.StatusSeeOther)
}

func redirectWithError(w http.ResponseWriter, r *http.Request, base string, err error) {
	http.Redirect(w, r, base+"?error="+urlEncode(err.Error()), http.StatusSeeOther)
}

// invalidateAllReports — broadcast "report_invalidated" à tous les clients WS
// connectés, pour qu'ils rechargent leur rapport après modification d'un
// référentiel global ou d'une règle métier.
func (s *Server) invalidateAllReports() {
	s.hub.BroadcastAll(WSMessage{Type: "report_invalidated"})
}

// invalidateEventReport — version ciblée : après import ou override d'un seul
// événement, seuls ses clients doivent recharger.
func (s *Server) invalidateEventReport(eventID string) {
	s.hub.Broadcast(eventID, WSMessage{Type: "report_invalidated"})
}
