package models

import (
	"database/sql"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

type Inscription struct {
	ID                      int64      `json:"id"`
	EventID                 string     `json:"event_id"`
	Dossard                 int        `json:"dossard"`
	DossardTemporaire       int        `json:"dossard_temporaire"`
	Puce                    string     `json:"puce,omitempty"`
	Nom                     string     `json:"nom"`
	Prenom                  string     `json:"prenom"`
	Genre                   string     `json:"genre,omitempty"`
	CourseRaw               string     `json:"course_raw,omitempty"`
	CourseCode              string     `json:"course_code,omitempty"`
	DateNaissance           string     `json:"date_naissance,omitempty"`
	Categorie               string     `json:"categorie,omitempty"`
	CategorieHandisport     string     `json:"categorie_handisport,omitempty"`
	ChienNom                string     `json:"chien_nom,omitempty"`
	ChienRace               string     `json:"chien_race,omitempty"`
	ChienPuce               string     `json:"chien_puce,omitempty"`
	ChienPuceNormalisee     string     `json:"chien_puce_normalisee,omitempty"`
	ChienDateNaissance      string     `json:"chien_date_naissance,omitempty"`
	ChienSexe               string     `json:"chien_sexe,omitempty"`
	Club                    string     `json:"club,omitempty"`
	Region                  string     `json:"region,omitempty"`
	Regle                   int        `json:"regle"`
	Montant                 float64    `json:"montant,omitempty"`
	LicenceValidee          int        `json:"licence_validee"`
	CertificatMedicalValide int        `json:"certificat_medical_valide"`
	VaccinsValides          int        `json:"vaccins_valides"`
	Federation              string     `json:"federation,omitempty"`
	Licence                 string     `json:"licence,omitempty"`
	Adresse                 string     `json:"adresse,omitempty"`
	Additional              string     `json:"additional,omitempty"`
	CodePostal              string     `json:"code_postal,omitempty"`
	Ville                   string     `json:"ville,omitempty"`
	Pays                    string     `json:"pays,omitempty"`
	Telephone               string     `json:"telephone,omitempty"`
	Email                   string     `json:"email,omitempty"`
	Accompagnateur          string     `json:"accompagnateur,omitempty"`
	DateInscription         *time.Time `json:"date_inscription,omitempty"`
	FirstImportedAt         time.Time  `json:"first_imported_at"`
	LastImportedAt          time.Time  `json:"last_imported_at"`
	IsRemoved               int        `json:"is_removed"`
}

type InscriptionStore struct {
	db *sql.DB
}

func NewInscriptionStore(db *sql.DB) *InscriptionStore {
	return &InscriptionStore{db: db}
}

// ListByEvent renvoie les inscriptions d'un événement. Si includeRemoved est faux,
// les lignes soft-deleted (is_removed=1) sont exclues.
func (s *InscriptionStore) ListByEvent(eventID string, includeRemoved bool) ([]Inscription, error) {
	q := `SELECT id, event_id, dossard, COALESCE(puce,''), nom, prenom, COALESCE(genre,''),
		COALESCE(course_raw,''), COALESCE(course_code,''),
		COALESCE(date_naissance,''), COALESCE(categorie,''), COALESCE(categorie_handisport,''),
		COALESCE(chien_nom,''), COALESCE(chien_race,''), COALESCE(chien_puce,''),
		COALESCE(chien_puce_normalisee,''), COALESCE(chien_date_naissance,''), COALESCE(chien_sexe,''),
		COALESCE(club,''), COALESCE(region,''), regle, COALESCE(montant,0),
		licence_validee, certificat_medical_valide, vaccins_valides,
		COALESCE(federation,''), COALESCE(licence,''),
		COALESCE(adresse,''), COALESCE(additional,''), COALESCE(code_postal,''),
		COALESCE(ville,''), COALESCE(pays,''), COALESCE(telephone,''), COALESCE(email,''),
		COALESCE(accompagnateur,''), date_inscription, first_imported_at, last_imported_at, is_removed,
		dossard_temporaire
		FROM inscriptions WHERE event_id = ?`
	if !includeRemoved {
		q += ` AND is_removed = 0`
	}
	q += ` ORDER BY dossard ASC`

	rows, err := s.db.Query(q, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]Inscription, 0)
	for rows.Next() {
		var in Inscription
		var dateInscription sql.NullTime
		if err := rows.Scan(
			&in.ID, &in.EventID, &in.Dossard, &in.Puce, &in.Nom, &in.Prenom, &in.Genre,
			&in.CourseRaw, &in.CourseCode,
			&in.DateNaissance, &in.Categorie, &in.CategorieHandisport,
			&in.ChienNom, &in.ChienRace, &in.ChienPuce,
			&in.ChienPuceNormalisee, &in.ChienDateNaissance, &in.ChienSexe,
			&in.Club, &in.Region, &in.Regle, &in.Montant,
			&in.LicenceValidee, &in.CertificatMedicalValide, &in.VaccinsValides,
			&in.Federation, &in.Licence,
			&in.Adresse, &in.Additional, &in.CodePostal,
			&in.Ville, &in.Pays, &in.Telephone, &in.Email,
			&in.Accompagnateur, &dateInscription,
			&in.FirstImportedAt, &in.LastImportedAt, &in.IsRemoved, &in.DossardTemporaire,
		); err != nil {
			return nil, err
		}
		if dateInscription.Valid {
			t := dateInscription.Time
			in.DateInscription = &t
		}
		result = append(result, in)
	}
	return result, rows.Err()
}

// SearchByPerson — utilisé par l'export DPO art. 15. Renvoie toutes les
// inscriptions (cross-événement, y compris soft-deleted) où la personne
// apparaît comme participant, identifiée par licence ou (nom, prénom).
// La comparaison est case-insensitive ASCII (SQLite ne sait pas faire mieux
// nativement). Les valeurs vides ne sont pas utilisées dans le filtre.
func (s *InscriptionStore) SearchByPerson(licence, nom, prenom string) ([]Inscription, error) {
	licence = strings.TrimSpace(licence)
	nom = strings.TrimSpace(nom)
	prenom = strings.TrimSpace(prenom)
	if licence == "" && (nom == "" || prenom == "") {
		return nil, nil
	}
	var clauses []string
	var args []any
	if licence != "" {
		clauses = append(clauses, `LOWER(COALESCE(licence,'')) = LOWER(?)`)
		args = append(args, licence)
	}
	if nom != "" && prenom != "" {
		clauses = append(clauses, `(LOWER(nom) = LOWER(?) AND LOWER(prenom) = LOWER(?))`)
		args = append(args, nom, prenom)
	}
	return s.querySearch(`WHERE `+strings.Join(clauses, " OR ")+` ORDER BY event_id, dossard`, args)
}

// SearchAsAccompagnateur — renvoie les inscriptions où "nom prenom" apparaît
// dans le champ accompagnateur libre (n'importe quel ordre). Doit être inclus
// dans l'export DPO §7 du doc RGPD.
func (s *InscriptionStore) SearchAsAccompagnateur(nom, prenom string) ([]Inscription, error) {
	nom = strings.TrimSpace(nom)
	prenom = strings.TrimSpace(prenom)
	if nom == "" || prenom == "" {
		return nil, nil
	}
	q := `WHERE accompagnateur IS NOT NULL
		  AND LOWER(accompagnateur) LIKE LOWER('%' || ? || '%')
		  AND LOWER(accompagnateur) LIKE LOWER('%' || ? || '%')
		  ORDER BY event_id, dossard`
	return s.querySearch(q, []any{nom, prenom})
}

func (s *InscriptionStore) querySearch(whereOrder string, args []any) ([]Inscription, error) {
	q := `SELECT id, event_id, dossard, COALESCE(puce,''), nom, prenom, COALESCE(genre,''),
		COALESCE(course_raw,''), COALESCE(course_code,''),
		COALESCE(date_naissance,''), COALESCE(categorie,''), COALESCE(categorie_handisport,''),
		COALESCE(chien_nom,''), COALESCE(chien_race,''), COALESCE(chien_puce,''),
		COALESCE(chien_puce_normalisee,''), COALESCE(chien_date_naissance,''), COALESCE(chien_sexe,''),
		COALESCE(club,''), COALESCE(region,''), regle, COALESCE(montant,0),
		licence_validee, certificat_medical_valide, vaccins_valides,
		COALESCE(federation,''), COALESCE(licence,''),
		COALESCE(adresse,''), COALESCE(additional,''), COALESCE(code_postal,''),
		COALESCE(ville,''), COALESCE(pays,''), COALESCE(telephone,''), COALESCE(email,''),
		COALESCE(accompagnateur,''), date_inscription, first_imported_at, last_imported_at, is_removed,
		dossard_temporaire
		FROM inscriptions ` + whereOrder
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Inscription, 0)
	for rows.Next() {
		var in Inscription
		var dateInscription sql.NullTime
		if err := rows.Scan(
			&in.ID, &in.EventID, &in.Dossard, &in.Puce, &in.Nom, &in.Prenom, &in.Genre,
			&in.CourseRaw, &in.CourseCode,
			&in.DateNaissance, &in.Categorie, &in.CategorieHandisport,
			&in.ChienNom, &in.ChienRace, &in.ChienPuce,
			&in.ChienPuceNormalisee, &in.ChienDateNaissance, &in.ChienSexe,
			&in.Club, &in.Region, &in.Regle, &in.Montant,
			&in.LicenceValidee, &in.CertificatMedicalValide, &in.VaccinsValides,
			&in.Federation, &in.Licence,
			&in.Adresse, &in.Additional, &in.CodePostal,
			&in.Ville, &in.Pays, &in.Telephone, &in.Email,
			&in.Accompagnateur, &dateInscription,
			&in.FirstImportedAt, &in.LastImportedAt, &in.IsRemoved, &in.DossardTemporaire,
		); err != nil {
			return nil, err
		}
		if dateInscription.Valid {
			t := dateInscription.Time
			in.DateInscription = &t
		}
		out = append(out, in)
	}
	return out, rows.Err()
}

// GetByDossard renvoie l'inscription active (non soft-deleted) du dossard
// donné pour cet événement, ou sql.ErrNoRows si introuvable.
func (s *InscriptionStore) GetByDossard(eventID string, dossard int) (*Inscription, error) {
	q := `SELECT id, event_id, dossard, COALESCE(puce,''), nom, prenom, COALESCE(genre,''),
		COALESCE(course_raw,''), COALESCE(course_code,''),
		COALESCE(date_naissance,''), COALESCE(categorie,''), COALESCE(categorie_handisport,''),
		COALESCE(chien_nom,''), COALESCE(chien_race,''), COALESCE(chien_puce,''),
		COALESCE(chien_puce_normalisee,''), COALESCE(chien_date_naissance,''), COALESCE(chien_sexe,''),
		COALESCE(club,''), COALESCE(region,''), regle, COALESCE(montant,0),
		licence_validee, certificat_medical_valide, vaccins_valides,
		COALESCE(federation,''), COALESCE(licence,''),
		COALESCE(adresse,''), COALESCE(additional,''), COALESCE(code_postal,''),
		COALESCE(ville,''), COALESCE(pays,''), COALESCE(telephone,''), COALESCE(email,''),
		COALESCE(accompagnateur,''), date_inscription, first_imported_at, last_imported_at, is_removed,
		dossard_temporaire
		FROM inscriptions WHERE event_id = ? AND dossard = ? AND is_removed = 0`
	row := s.db.QueryRow(q, eventID, dossard)
	var in Inscription
	var dateInscription sql.NullTime
	if err := row.Scan(
		&in.ID, &in.EventID, &in.Dossard, &in.Puce, &in.Nom, &in.Prenom, &in.Genre,
		&in.CourseRaw, &in.CourseCode,
		&in.DateNaissance, &in.Categorie, &in.CategorieHandisport,
		&in.ChienNom, &in.ChienRace, &in.ChienPuce,
		&in.ChienPuceNormalisee, &in.ChienDateNaissance, &in.ChienSexe,
		&in.Club, &in.Region, &in.Regle, &in.Montant,
		&in.LicenceValidee, &in.CertificatMedicalValide, &in.VaccinsValides,
		&in.Federation, &in.Licence,
		&in.Adresse, &in.Additional, &in.CodePostal,
		&in.Ville, &in.Pays, &in.Telephone, &in.Email,
		&in.Accompagnateur, &dateInscription,
		&in.FirstImportedAt, &in.LastImportedAt, &in.IsRemoved, &in.DossardTemporaire,
	); err != nil {
		return nil, err
	}
	if dateInscription.Valid {
		t := dateInscription.Time
		in.DateInscription = &t
	}
	return &in, nil
}

// CountActive renvoie le nombre d'inscriptions non soft-deleted.
func (s *InscriptionStore) CountActive(eventID string) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM inscriptions WHERE event_id = ? AND is_removed = 0`, eventID).Scan(&n)
	return n, err
}

// InscriptionRef — résultat d'un match (event + ligne d'inscription).
type InscriptionRef struct {
	EventID       string
	InscriptionID int64
}

// MatchIndex — index en mémoire utilisé par l'import du cahier de consignation
// pour résoudre une ligne XLSX (personne ou chien) vers une inscription
// effectivement enregistrée dans le logiciel. Conforme RGPD §3 :
// aucune ligne ne peut être insérée sans match.
type MatchIndex struct {
	byLicence map[string]InscriptionRef
	byName    map[string]InscriptionRef
	byPuce    map[string]InscriptionRef
}

// BuildMatchIndex scanne toutes les inscriptions non removed de la base
// (cross-événement, c'est l'intérêt : détecter un récidiviste qui revient sur
// un autre canicross). Renvoie un index prêt pour Lookup.
func (s *InscriptionStore) BuildMatchIndex() (*MatchIndex, error) {
	rows, err := s.db.Query(`SELECT event_id, id, COALESCE(licence,''), nom, prenom, COALESCE(chien_puce_normalisee,'')
		FROM inscriptions WHERE is_removed = 0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	idx := &MatchIndex{
		byLicence: make(map[string]InscriptionRef),
		byName:    make(map[string]InscriptionRef),
		byPuce:    make(map[string]InscriptionRef),
	}
	for rows.Next() {
		var ref InscriptionRef
		var licence, nom, prenom, puce string
		if err := rows.Scan(&ref.EventID, &ref.InscriptionID, &licence, &nom, &prenom, &puce); err != nil {
			return nil, err
		}
		if lic := normalizeLicence(licence); lic != "" {
			if _, exists := idx.byLicence[lic]; !exists {
				idx.byLicence[lic] = ref
			}
		}
		if key := normalizePersonKey(nom, prenom); key != "" {
			if _, exists := idx.byName[key]; !exists {
				idx.byName[key] = ref
			}
		}
		if puce != "" {
			if _, exists := idx.byPuce[puce]; !exists {
				idx.byPuce[puce] = ref
			}
		}
	}
	return idx, rows.Err()
}

// Lookup tente de résoudre une ligne XLSX vers une inscription : licence
// d'abord (clé la plus stable), puis (nom, prénom), puis puce du chien.
func (m *MatchIndex) Lookup(licence, nom, prenom, puce string) (InscriptionRef, bool) {
	if lic := normalizeLicence(licence); lic != "" {
		if ref, ok := m.byLicence[lic]; ok {
			return ref, true
		}
	}
	if key := normalizePersonKey(nom, prenom); key != "" {
		if ref, ok := m.byName[key]; ok {
			return ref, true
		}
	}
	if puce != "" {
		if ref, ok := m.byPuce[puce]; ok {
			return ref, true
		}
	}
	return InscriptionRef{}, false
}

// Sizes — pour les tests et l'affichage.
func (m *MatchIndex) Sizes() (licences, names, puces int) {
	return len(m.byLicence), len(m.byName), len(m.byPuce)
}

func normalizeLicence(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	if s == "" || s == "NON LICENCIÉ" || s == "NON LICENCIE" {
		return ""
	}
	return s
}

func normalizePersonKey(nom, prenom string) string {
	n := stripAccentsLower(strings.TrimSpace(nom))
	p := stripAccentsLower(strings.TrimSpace(prenom))
	if n == "" || p == "" {
		return ""
	}
	return n + "|" + p
}

func stripAccentsLower(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, err := transform.String(t, s)
	if err != nil {
		return strings.ToLower(s)
	}
	return strings.ToLower(out)
}
