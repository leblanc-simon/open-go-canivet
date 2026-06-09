package http

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/sleblanc/open-go-canivet/internal/models"
)

// handlers_dpo.go — droit d'accès RGPD art. 15 (cf. specs/cahier-consignation-rgpd.md §7).
// Agrège, pour une personne identifiée par licence ou (nom, prénom), tout ce
// que le logiciel sait sur elle : inscriptions, accompagnements, consignation,
// chiens mordeurs déclarés. Strictement admin, journalisé dans l'audit log.

type dpoQuery struct {
	Licence string `json:"licence,omitempty"`
	Nom     string `json:"nom,omitempty"`
	Prenom  string `json:"prenom,omitempty"`
}

type dpoExport struct {
	Query            dpoQuery                   `json:"query"`
	GeneratedAt      time.Time                  `json:"generated_at"`
	Inscriptions     []models.Inscription       `json:"inscriptions"`
	AsAccompagnateur []models.Inscription       `json:"as_accompagnateur"`
	Consignation     []models.ConsignationEntry `json:"consignation_register"`
	BitingDogs       []models.BitingDog         `json:"biting_dogs"`
	Counts           dpoCounts                  `json:"counts"`
	Notes            []string                   `json:"notes,omitempty"`
}

type dpoCounts struct {
	Inscriptions     int `json:"inscriptions"`
	AsAccompagnateur int `json:"as_accompagnateur"`
	Consignation     int `json:"consignation_register"`
	BitingDogs       int `json:"biting_dogs"`
}

// runDPOExport est partagé entre l'API JSON et la page admin.
func (s *Server) runDPOExport(q dpoQuery) (*dpoExport, error) {
	q.Licence = strings.TrimSpace(q.Licence)
	q.Nom = strings.TrimSpace(q.Nom)
	q.Prenom = strings.TrimSpace(q.Prenom)
	if q.Licence == "" && (q.Nom == "" || q.Prenom == "") {
		return nil, errors.New("fournir licence OU (nom + prenom)")
	}

	ins, err := s.inscriptions.SearchByPerson(q.Licence, q.Nom, q.Prenom)
	if err != nil {
		return nil, fmt.Errorf("inscriptions: %w", err)
	}
	var accomp []models.Inscription
	if q.Nom != "" && q.Prenom != "" {
		accomp, err = s.inscriptions.SearchAsAccompagnateur(q.Nom, q.Prenom)
		if err != nil {
			return nil, fmt.Errorf("as_accompagnateur: %w", err)
		}
	}
	consign, err := s.consignation.SearchByPerson(q.Licence, q.Nom, q.Prenom)
	if err != nil {
		return nil, fmt.Errorf("consignation: %w", err)
	}
	biting, err := s.biting.SearchByOwner(q.Licence, q.Nom, q.Prenom)
	if err != nil {
		return nil, fmt.Errorf("biting_dogs: %w", err)
	}

	notes := []string{
		"Comparaison case-insensitive ASCII : les diacritiques (é, è, ç…) doivent correspondre à l'orthographe enregistrée. Réessayer avec/sans accent en cas d'absence de résultats.",
		"Le champ accompagnateur étant un texte libre, le filtre y opère par substring. De faux positifs sont possibles si deux personnes partagent le même nom et prénom.",
	}
	if q.Licence == "" {
		notes = append(notes, "Aucune licence fournie : seul le match (nom, prénom) a été utilisé. Une recherche par licence est plus fiable quand elle est connue.")
	}

	return &dpoExport{
		Query:            q,
		GeneratedAt:      time.Now().UTC(),
		Inscriptions:     ins,
		AsAccompagnateur: accomp,
		Consignation:     consign,
		BitingDogs:       biting,
		Counts: dpoCounts{
			Inscriptions:     len(ins),
			AsAccompagnateur: len(accomp),
			Consignation:     len(consign),
			BitingDogs:       len(biting),
		},
		Notes: notes,
	}, nil
}

// apiDPOExport — GET /api/dpo/export?licence=… ou ?nom=…&prenom=… (admin only).
// Renvoie le résultat brut en JSON.
func (s *Server) apiDPOExport(w http.ResponseWriter, r *http.Request) {
	q := dpoQuery{
		Licence: r.URL.Query().Get("licence"),
		Nom:     r.URL.Query().Get("nom"),
		Prenom:  r.URL.Query().Get("prenom"),
	}
	res, err := s.runDPOExport(q)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err)
		return
	}
	user := userFromCtx(r)
	s.audit(r, user, "dpo_export", "rgpd",
		fmt.Sprintf("licence=%q nom=%q prenom=%q hits=%d/%d/%d/%d",
			q.Licence, q.Nom, q.Prenom,
			res.Counts.Inscriptions, res.Counts.AsAccompagnateur,
			res.Counts.Consignation, res.Counts.BitingDogs))
	writeJSON(w, http.StatusOK, res)
}

// handleDPOExportPage — UI admin pour formuler la requête et afficher le résultat.
func (s *Server) handleDPOExportPage(w http.ResponseWriter, r *http.Request) {
	q := dpoQuery{
		Licence: strings.TrimSpace(r.URL.Query().Get("licence")),
		Nom:     strings.TrimSpace(r.URL.Query().Get("nom")),
		Prenom:  strings.TrimSpace(r.URL.Query().Get("prenom")),
	}
	data := struct {
		Title  string
		Query  dpoQuery
		Result *dpoExport
		JSON   string
		Error  string
	}{
		Title: "Export RGPD (droit d'accès art. 15)",
		Query: q,
	}
	hasInput := q.Licence != "" || (q.Nom != "" && q.Prenom != "")
	if hasInput {
		res, err := s.runDPOExport(q)
		if err != nil {
			data.Error = err.Error()
		} else {
			data.Result = res
			if raw, err := json.MarshalIndent(res, "", "  "); err == nil {
				data.JSON = string(raw)
			}
			user := userFromCtx(r)
			s.audit(r, user, "dpo_export_ui", "rgpd",
				fmt.Sprintf("licence=%q nom=%q prenom=%q hits=%d/%d/%d/%d",
					q.Licence, q.Nom, q.Prenom,
					res.Counts.Inscriptions, res.Counts.AsAccompagnateur,
					res.Counts.Consignation, res.Counts.BitingDogs))
		}
	}
	s.renderPage(w, "admin_dpo_export.html", data)
}
