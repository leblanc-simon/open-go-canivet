package models

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var ErrReferentialNotFound = errors.New("entrée référentielle introuvable")

// ============================================================
// CategorizedBreed
// ============================================================

type CategorizedBreed struct {
	ID                 int64     `json:"id"`
	BreedPattern       string    `json:"breed_pattern"`
	Category           string    `json:"category"` // "1", "2", "1_ou_2"
	CategorizationText string    `json:"categorization_text,omitempty"`
	Notes              string    `json:"notes,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
}

type CategorizedBreedInput struct {
	BreedPattern       string
	Category           string
	CategorizationText string
	Notes              string
}

type BreedStore struct{ db *sql.DB }

func NewBreedStore(db *sql.DB) *BreedStore { return &BreedStore{db: db} }

func (s *BreedStore) List() ([]CategorizedBreed, error) {
	rows, err := s.db.Query(`SELECT id, breed_pattern, category, COALESCE(categorization_text,''), COALESCE(notes,''), created_at FROM categorized_breeds ORDER BY breed_pattern`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CategorizedBreed{}
	for rows.Next() {
		var b CategorizedBreed
		if err := rows.Scan(&b.ID, &b.BreedPattern, &b.Category, &b.CategorizationText, &b.Notes, &b.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *BreedStore) Create(in CategorizedBreedInput) (int64, error) {
	pattern := strings.ToLower(strings.TrimSpace(in.BreedPattern))
	if pattern == "" {
		return 0, errors.New("breed_pattern requis")
	}
	if in.Category != "1" && in.Category != "2" && in.Category != "1_ou_2" {
		return 0, errors.New("category doit être 1, 2 ou 1_ou_2")
	}
	res, err := s.db.Exec(
		`INSERT INTO categorized_breeds (breed_pattern, category, categorization_text, notes) VALUES (?, ?, ?, ?)`,
		pattern, in.Category, in.CategorizationText, in.Notes,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *BreedStore) Delete(id int64) error {
	res, err := s.db.Exec(`DELETE FROM categorized_breeds WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrReferentialNotFound
	}
	return nil
}

// ============================================================
// BitingDog
// ============================================================

type BitingDog struct {
	ID                  int64     `json:"id"`
	ChienPuce           string    `json:"chien_puce"`
	ChienNom            string    `json:"chien_nom,omitempty"`
	Proprietaire        string    `json:"proprietaire,omitempty"` // deprecated, conservé pour compat. UI legacy
	ProprietaireNom     string    `json:"proprietaire_nom,omitempty"`
	ProprietairePrenom  string    `json:"proprietaire_prenom,omitempty"`
	ProprietaireLicence string    `json:"proprietaire_licence,omitempty"`
	DateConstat         string    `json:"date_constat,omitempty"`
	Penalite            string    `json:"penalite,omitempty"`
	Notes               string    `json:"notes,omitempty"`
	EventIDOrigin       string    `json:"event_id_origin,omitempty"`
	InscriptionIDOrigin int64     `json:"inscription_id_origin,omitempty"`
	AuteurUserID        int64     `json:"auteur_user_id,omitempty"`
	CreatedAt           time.Time `json:"created_at"`
}

type BitingDogInput struct {
	ChienPuce           string
	ChienNom            string
	Proprietaire        string
	ProprietaireNom     string
	ProprietairePrenom  string
	ProprietaireLicence string
	DateConstat         string
	Penalite            string
	Notes               string
	EventIDOrigin       string
	InscriptionIDOrigin int64
	AuteurUserID        int64
}

type BitingDogStore struct{ db *sql.DB }

func NewBitingDogStore(db *sql.DB) *BitingDogStore { return &BitingDogStore{db: db} }

const bitingSelectCols = `id, chien_puce, COALESCE(chien_nom,''), COALESCE(proprietaire,''),
	COALESCE(proprietaire_nom,''), COALESCE(proprietaire_prenom,''), COALESCE(proprietaire_licence,''),
	COALESCE(date_constat,''), COALESCE(penalite,''), COALESCE(notes,''),
	COALESCE(event_id_origin,''), COALESCE(inscription_id_origin, 0), COALESCE(auteur_user_id, 0),
	created_at`

func scanBitingDog(rows *sql.Rows) (BitingDog, error) {
	var b BitingDog
	err := rows.Scan(&b.ID, &b.ChienPuce, &b.ChienNom, &b.Proprietaire,
		&b.ProprietaireNom, &b.ProprietairePrenom, &b.ProprietaireLicence,
		&b.DateConstat, &b.Penalite, &b.Notes,
		&b.EventIDOrigin, &b.InscriptionIDOrigin, &b.AuteurUserID,
		&b.CreatedAt)
	return b, err
}

func (s *BitingDogStore) List() ([]BitingDog, error) {
	rows, err := s.db.Query(`SELECT ` + bitingSelectCols + ` FROM biting_dogs ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BitingDog{}
	for rows.Next() {
		b, err := scanBitingDog(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *BitingDogStore) Create(in BitingDogInput) (int64, error) {
	puce := strings.TrimSpace(in.ChienPuce)
	if puce == "" {
		return 0, errors.New("chien_puce requis")
	}
	res, err := s.db.Exec(
		`INSERT INTO biting_dogs (chien_puce, chien_nom, proprietaire, date_constat, penalite, notes) VALUES (?, ?, ?, ?, ?, ?)`,
		puce, nullIfEmpty(in.ChienNom), nullIfEmpty(in.Proprietaire), nullIfEmpty(in.DateConstat), nullIfEmpty(in.Penalite), nullIfEmpty(in.Notes),
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// BulkImport — insère les chiens mordeurs résolus à une inscription.
// Refuse toute ligne sans EventIDOrigin (garde-fou RGPD §3, doc cahier-consignation-rgpd.md).
// Déduplique sur chien_puce (UNIQUE constraint) : doublons comptés mais pas réinsérés.
func (s *BitingDogStore) BulkImport(rows []BitingDogInput) (BulkImportResult, error) {
	var out BulkImportResult
	tx, err := s.db.Begin()
	if err != nil {
		return out, err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`INSERT INTO biting_dogs
		(chien_puce, chien_nom, proprietaire_nom, proprietaire_prenom, proprietaire_licence,
		 date_constat, penalite, notes, event_id_origin, inscription_id_origin, auteur_user_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(chien_puce) DO NOTHING`)
	if err != nil {
		return out, err
	}
	defer stmt.Close()

	for _, r := range rows {
		if strings.TrimSpace(r.EventIDOrigin) == "" {
			out.SkippedNoMatch++
			continue
		}
		puce := strings.TrimSpace(r.ChienPuce)
		if puce == "" {
			out.SkippedInvalid++
			continue
		}
		res, err := stmt.Exec(puce, nullIfEmpty(r.ChienNom),
			nullIfEmpty(r.ProprietaireNom), nullIfEmpty(r.ProprietairePrenom), nullIfEmpty(r.ProprietaireLicence),
			nullIfEmpty(r.DateConstat), nullIfEmpty(r.Penalite), nullIfEmpty(r.Notes),
			r.EventIDOrigin, nullIfZeroI64(r.InscriptionIDOrigin), nullIfZeroI64(r.AuteurUserID))
		if err != nil {
			return out, err
		}
		if n, _ := res.RowsAffected(); n == 1 {
			out.Inserted++
		} else {
			out.Duplicates++
		}
	}
	if err := tx.Commit(); err != nil {
		return out, err
	}
	return out, nil
}

// SearchByOwner — export DPO art. 15. Filtre sur (proprietaire_licence) ou
// (proprietaire_nom, proprietaire_prenom). Case-insensitive ASCII.
func (s *BitingDogStore) SearchByOwner(licence, nom, prenom string) ([]BitingDog, error) {
	licence = strings.TrimSpace(licence)
	nom = strings.TrimSpace(nom)
	prenom = strings.TrimSpace(prenom)
	if licence == "" && (nom == "" || prenom == "") {
		return nil, nil
	}
	var clauses []string
	var args []any
	if licence != "" {
		clauses = append(clauses, `LOWER(COALESCE(proprietaire_licence,'')) = LOWER(?)`)
		args = append(args, licence)
	}
	if nom != "" && prenom != "" {
		clauses = append(clauses,
			`(LOWER(COALESCE(proprietaire_nom,'')) = LOWER(?) AND LOWER(COALESCE(proprietaire_prenom,'')) = LOWER(?))`)
		args = append(args, nom, prenom)
	}
	q := `SELECT ` + bitingSelectCols + ` FROM biting_dogs WHERE ` +
		strings.Join(clauses, " OR ") + ` ORDER BY date_constat DESC, created_at DESC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BitingDog{}
	for rows.Next() {
		b, err := scanBitingDog(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *BitingDogStore) Delete(id int64) error {
	res, err := s.db.Exec(`DELETE FROM biting_dogs WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrReferentialNotFound
	}
	return nil
}

// ============================================================
// ConsignationEntry
// ============================================================

type ConsignationEntry struct {
	ID                  int64     `json:"id"`
	Nom                 string    `json:"nom"`
	Prenom              string    `json:"prenom"`
	Licence             string    `json:"licence,omitempty"`
	DateFait            string    `json:"date_fait,omitempty"`
	Severite            string    `json:"severite"`
	Nature              string    `json:"nature"`
	Evenement           string    `json:"evenement,omitempty"`
	Notes               string    `json:"notes,omitempty"`
	ChienNom            string    `json:"chien_nom,omitempty"`
	ChienPuceNormalisee string    `json:"chien_puce_normalisee,omitempty"`
	EventIDOrigin       string    `json:"event_id_origin,omitempty"`
	InscriptionIDOrigin int64     `json:"inscription_id_origin,omitempty"`
	AuteurUserID        int64     `json:"auteur_user_id,omitempty"`
	CreatedAt           time.Time `json:"created_at"`
}

type ConsignationInput struct {
	Nom                 string
	Prenom              string
	Licence             string
	DateFait            string
	Severite            string
	Nature              string
	Evenement           string
	Notes               string
	ChienNom            string
	ChienPuceNormalisee string
	EventIDOrigin       string
	InscriptionIDOrigin int64
	AuteurUserID        int64
}

type ConsignationStore struct{ db *sql.DB }

func NewConsignationStore(db *sql.DB) *ConsignationStore { return &ConsignationStore{db: db} }

var validSeverities = map[string]bool{
	"rappel":         true,
	"avertissement":  true,
	"dsq":            true,
	"incivilite":     true,
	"violence":       true,
	"refus_controle": true,
}

// ValidConsignationSeverity expose la table des sévérités acceptées (pour les parseurs).
func ValidConsignationSeverity(s string) bool { return validSeverities[s] }

const consignationSelectCols = `id, nom, prenom, COALESCE(licence,''), COALESCE(date_fait,''),
	severite, nature, COALESCE(evenement,''), COALESCE(notes,''),
	COALESCE(chien_nom,''), COALESCE(chien_puce_normalisee,''),
	COALESCE(event_id_origin,''), COALESCE(inscription_id_origin, 0), COALESCE(auteur_user_id, 0),
	created_at`

func scanConsignationEntry(rows *sql.Rows) (ConsignationEntry, error) {
	var e ConsignationEntry
	err := rows.Scan(&e.ID, &e.Nom, &e.Prenom, &e.Licence, &e.DateFait,
		&e.Severite, &e.Nature, &e.Evenement, &e.Notes,
		&e.ChienNom, &e.ChienPuceNormalisee,
		&e.EventIDOrigin, &e.InscriptionIDOrigin, &e.AuteurUserID,
		&e.CreatedAt)
	return e, err
}

func (s *ConsignationStore) List() ([]ConsignationEntry, error) {
	rows, err := s.db.Query(`SELECT ` + consignationSelectCols + ` FROM consignation_register ORDER BY date_fait DESC, created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ConsignationEntry{}
	for rows.Next() {
		e, err := scanConsignationEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *ConsignationStore) Create(in ConsignationInput) (int64, error) {
	if strings.TrimSpace(in.Nom) == "" || strings.TrimSpace(in.Prenom) == "" {
		return 0, errors.New("nom et prenom requis")
	}
	if !validSeverities[in.Severite] {
		return 0, errors.New("severite invalide (rappel/avertissement/dsq/incivilite/violence/refus_controle)")
	}
	if strings.TrimSpace(in.Nature) == "" {
		return 0, errors.New("nature requise")
	}
	res, err := s.db.Exec(
		`INSERT INTO consignation_register
			(nom, prenom, licence, date_fait, severite, nature, evenement, notes,
			 chien_nom, chien_puce_normalisee, event_id_origin, inscription_id_origin, auteur_user_id)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		strings.TrimSpace(in.Nom), strings.TrimSpace(in.Prenom), nullIfEmpty(in.Licence),
		nullIfEmpty(in.DateFait), in.Severite, in.Nature, nullIfEmpty(in.Evenement), nullIfEmpty(in.Notes),
		nullIfEmpty(in.ChienNom), nullIfEmpty(in.ChienPuceNormalisee),
		nullIfEmpty(in.EventIDOrigin), nullIfZeroI64(in.InscriptionIDOrigin), nullIfZeroI64(in.AuteurUserID),
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// BulkImport — insère les pénalités/incivilités résolues à une inscription.
// Refuse toute ligne sans EventIDOrigin (garde-fou RGPD §3).
// Déduplique sur (event_id_origin, nom, prenom, date_fait, severite, nature) en mémoire — pas de contrainte UNIQUE en base.
func (s *ConsignationStore) BulkImport(rows []ConsignationInput) (BulkImportResult, error) {
	var out BulkImportResult
	tx, err := s.db.Begin()
	if err != nil {
		return out, err
	}
	defer tx.Rollback()

	type dedupKey struct{ ev, nom, prenom, date, sev, nat string }
	seen := map[dedupKey]struct{}{}

	checkStmt, err := tx.Prepare(`SELECT 1 FROM consignation_register
		WHERE event_id_origin = ? AND nom = ? AND prenom = ?
		  AND COALESCE(date_fait,'') = ? AND severite = ? AND nature = ? LIMIT 1`)
	if err != nil {
		return out, err
	}
	defer checkStmt.Close()

	insStmt, err := tx.Prepare(`INSERT INTO consignation_register
		(nom, prenom, licence, date_fait, severite, nature, evenement, notes,
		 chien_nom, chien_puce_normalisee, event_id_origin, inscription_id_origin, auteur_user_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return out, err
	}
	defer insStmt.Close()

	for _, r := range rows {
		if strings.TrimSpace(r.EventIDOrigin) == "" {
			out.SkippedNoMatch++
			continue
		}
		nom := strings.TrimSpace(r.Nom)
		prenom := strings.TrimSpace(r.Prenom)
		if nom == "" || prenom == "" || !validSeverities[r.Severite] || strings.TrimSpace(r.Nature) == "" {
			out.SkippedInvalid++
			continue
		}
		k := dedupKey{r.EventIDOrigin, nom, prenom, r.DateFait, r.Severite, r.Nature}
		if _, dup := seen[k]; dup {
			out.Duplicates++
			continue
		}
		seen[k] = struct{}{}
		var dummy int
		if err := checkStmt.QueryRow(r.EventIDOrigin, nom, prenom, r.DateFait, r.Severite, r.Nature).Scan(&dummy); err == nil {
			out.Duplicates++
			continue
		} else if err != sql.ErrNoRows {
			return out, err
		}
		if _, err := insStmt.Exec(nom, prenom, nullIfEmpty(r.Licence), nullIfEmpty(r.DateFait),
			r.Severite, r.Nature, nullIfEmpty(r.Evenement), nullIfEmpty(r.Notes),
			nullIfEmpty(r.ChienNom), nullIfEmpty(r.ChienPuceNormalisee),
			r.EventIDOrigin, nullIfZeroI64(r.InscriptionIDOrigin), nullIfZeroI64(r.AuteurUserID)); err != nil {
			return out, err
		}
		out.Inserted++
	}
	if err := tx.Commit(); err != nil {
		return out, err
	}
	return out, nil
}

// SearchByPerson — export DPO art. 15. Filtre case-insensitive ASCII.
func (s *ConsignationStore) SearchByPerson(licence, nom, prenom string) ([]ConsignationEntry, error) {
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
	q := `SELECT ` + consignationSelectCols + ` FROM consignation_register WHERE ` +
		strings.Join(clauses, " OR ") + ` ORDER BY date_fait DESC, created_at DESC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ConsignationEntry{}
	for rows.Next() {
		e, err := scanConsignationEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *ConsignationStore) Delete(id int64) error {
	res, err := s.db.Exec(`DELETE FROM consignation_register WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrReferentialNotFound
	}
	return nil
}

// BulkImportResult — compteur partagé entre ConsignationStore et BitingDogStore.
type BulkImportResult struct {
	Inserted       int
	Duplicates     int
	SkippedNoMatch int // ligne XLSX sans correspondance dans inscriptions
	SkippedInvalid int // ligne XLSX mal formée (sévérité, puce…)
}

// PurgeResult — compteur de lignes effacées par la purge RGPD.
type PurgeResult struct {
	ConsignationBySeverity map[string]int `json:"consignation_by_severity"`
	BitingDogs             int            `json:"biting_dogs"`
	Now                    time.Time      `json:"now"`
}

// Total — somme de toutes les suppressions, pour les logs.
func (r PurgeResult) Total() int {
	t := r.BitingDogs
	for _, n := range r.ConsignationBySeverity {
		t += n
	}
	return t
}

// PurgeExpired supprime les fiches dont (date_fait + retention[sev]) < now.
// retention est une map sévérité → mois. Les sévérités absentes de la map sont
// ignorées (sécurité : pas de purge accidentelle si la règle métier n'est pas
// définie). Les fiches sans date_fait sont conservées (cas de saisie hors-
// contexte sans date connue — purger manuellement).
func (s *ConsignationStore) PurgeExpired(retention map[string]int) (map[string]int, error) {
	out := make(map[string]int, len(retention))
	if len(retention) == 0 {
		return out, nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	for sev, months := range retention {
		if months <= 0 || !validSeverities[sev] {
			continue
		}
		res, err := tx.Exec(
			`DELETE FROM consignation_register
			 WHERE severite = ?
			   AND date_fait IS NOT NULL AND date_fait != ''
			   AND date(date_fait, ?) < date('now')`,
			sev, fmt.Sprintf("+%d months", months),
		)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			out[sev] = int(n)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}

// PurgeExpired pour biting_dogs. months > 0 attendu.
func (s *BitingDogStore) PurgeExpired(months int) (int, error) {
	if months <= 0 {
		return 0, nil
	}
	res, err := s.db.Exec(
		`DELETE FROM biting_dogs
		 WHERE date_constat IS NOT NULL AND date_constat != ''
		   AND date(date_constat, ?) < date('now')`,
		fmt.Sprintf("+%d months", months),
	)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// ============================================================
// KnownLicensee
// ============================================================

type KnownLicensee struct {
	ID         int64  `json:"id"`
	Nom        string `json:"nom"`
	Prenom     string `json:"prenom"`
	Licence    string `json:"licence"`
	Federation string `json:"federation"`
	Statut     string `json:"statut"` // "loisir" ou "competition"
}

type LicenseeInput struct {
	Nom, Prenom, Licence, Federation, Statut string
}

type LicenseeStore struct{ db *sql.DB }

func NewLicenseeStore(db *sql.DB) *LicenseeStore { return &LicenseeStore{db: db} }

func (s *LicenseeStore) List(limit, offset int, search string) ([]KnownLicensee, int, error) {
	where := ""
	args := []any{}
	if search != "" {
		where = ` WHERE nom LIKE ? OR prenom LIKE ? OR licence LIKE ?`
		p := "%" + search + "%"
		args = append(args, p, p, p)
	}

	var total int
	countRow := s.db.QueryRow(`SELECT COUNT(*) FROM known_licensees`+where, args...)
	if err := countRow.Scan(&total); err != nil {
		return nil, 0, err
	}

	q := `SELECT id, nom, prenom, licence, federation, statut FROM known_licensees` + where + ` ORDER BY nom, prenom LIMIT ? OFFSET ?`
	args = append(args, limit, offset)
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []KnownLicensee{}
	for rows.Next() {
		var l KnownLicensee
		if err := rows.Scan(&l.ID, &l.Nom, &l.Prenom, &l.Licence, &l.Federation, &l.Statut); err != nil {
			return nil, 0, err
		}
		out = append(out, l)
	}
	return out, total, rows.Err()
}

// ListAll — utilisé par les checks pour charger la base en mémoire.
func (s *LicenseeStore) ListAll() ([]KnownLicensee, error) {
	rows, err := s.db.Query(`SELECT id, nom, prenom, licence, federation, statut FROM known_licensees`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []KnownLicensee{}
	for rows.Next() {
		var l KnownLicensee
		if err := rows.Scan(&l.ID, &l.Nom, &l.Prenom, &l.Licence, &l.Federation, &l.Statut); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *LicenseeStore) Create(in LicenseeInput) (int64, error) {
	nom := strings.TrimSpace(in.Nom)
	prenom := strings.TrimSpace(in.Prenom)
	licence := strings.TrimSpace(in.Licence)
	if nom == "" || prenom == "" || licence == "" {
		return 0, errors.New("nom, prenom et licence requis")
	}
	federation := defaultStr(in.Federation, "FFSLC")
	statut := in.Statut
	if statut != "loisir" && statut != "competition" {
		statut = "competition"
	}
	res, err := s.db.Exec(
		`INSERT INTO known_licensees (nom, prenom, licence, federation, statut) VALUES (?, ?, ?, ?, ?)`,
		nom, prenom, licence, federation, statut,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *LicenseeStore) Delete(id int64) error {
	res, err := s.db.Exec(`DELETE FROM known_licensees WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrReferentialNotFound
	}
	return nil
}

// BulkUpsert — utilisé par l'import CSV. Déduplique sur (nom, prenom, licence) :
// si l'enregistrement existe déjà, on conserve les champs non vides du CSV.
type BulkUpsertResult struct {
	Inserted int
	Updated  int
}

func (s *LicenseeStore) BulkUpsert(rows []LicenseeInput) (BulkUpsertResult, error) {
	var out BulkUpsertResult
	tx, err := s.db.Begin()
	if err != nil {
		return out, err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`INSERT INTO known_licensees (nom, prenom, licence, federation, statut) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(nom, prenom, licence) DO UPDATE SET federation = excluded.federation, statut = excluded.statut`)
	if err != nil {
		return out, err
	}
	defer stmt.Close()

	for _, r := range rows {
		nom := strings.TrimSpace(r.Nom)
		prenom := strings.TrimSpace(r.Prenom)
		licence := strings.TrimSpace(r.Licence)
		if nom == "" || prenom == "" || licence == "" {
			continue
		}
		federation := defaultStr(r.Federation, "FFSLC")
		statut := r.Statut
		if statut != "loisir" && statut != "competition" {
			statut = "competition"
		}
		res, err := stmt.Exec(nom, prenom, licence, federation, statut)
		if err != nil {
			return out, err
		}
		n, _ := res.RowsAffected()
		if n == 1 {
			out.Inserted++
		} else {
			out.Updated++
		}
	}
	if err := tx.Commit(); err != nil {
		return out, err
	}
	return out, nil
}

// ============================================================
// YouthCategory
// ============================================================

type YouthCategory struct {
	Code   string `json:"code"`
	Type   string `json:"type"`   // benjamin / minime / cadet
	Gender string `json:"gender"` // F / H
}

type YouthStore struct{ db *sql.DB }

func NewYouthStore(db *sql.DB) *YouthStore { return &YouthStore{db: db} }

func (s *YouthStore) List() ([]YouthCategory, error) {
	rows, err := s.db.Query(`SELECT code, type, gender FROM youth_categories ORDER BY type, gender, code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []YouthCategory{}
	for rows.Next() {
		var y YouthCategory
		if err := rows.Scan(&y.Code, &y.Type, &y.Gender); err != nil {
			return nil, err
		}
		out = append(out, y)
	}
	return out, rows.Err()
}

func (s *YouthStore) Upsert(y YouthCategory) error {
	if y.Code == "" || (y.Type != "benjamin" && y.Type != "minime" && y.Type != "cadet") || (y.Gender != "F" && y.Gender != "H") {
		return errors.New("code, type (benjamin/minime/cadet) et gender (F/H) requis")
	}
	_, err := s.db.Exec(`INSERT INTO youth_categories (code, type, gender) VALUES (?, ?, ?) ON CONFLICT(code) DO UPDATE SET type=excluded.type, gender=excluded.gender`,
		y.Code, y.Type, y.Gender)
	return err
}

func (s *YouthStore) Delete(code string) error {
	res, err := s.db.Exec(`DELETE FROM youth_categories WHERE code = ?`, code)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrReferentialNotFound
	}
	return nil
}

// ============================================================
// BusinessRule
// ============================================================

type BusinessRule struct {
	Key         string    `json:"key"`
	Value       string    `json:"value"`
	Description string    `json:"description,omitempty"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type BusinessRuleStore struct{ db *sql.DB }

func NewBusinessRuleStore(db *sql.DB) *BusinessRuleStore { return &BusinessRuleStore{db: db} }

func (s *BusinessRuleStore) List() ([]BusinessRule, error) {
	rows, err := s.db.Query(`SELECT key, value, COALESCE(description,''), updated_at FROM business_rules ORDER BY key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BusinessRule{}
	for rows.Next() {
		var r BusinessRule
		if err := rows.Scan(&r.Key, &r.Value, &r.Description, &r.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetInts lit plusieurs clés en une requête et renvoie les valeurs converties
// en int. Les clés absentes ou avec value non-numérique sont omises (au caller
// d'appliquer une valeur par défaut).
func (s *BusinessRuleStore) GetInts(keys ...string) (map[string]int, error) {
	out := make(map[string]int, len(keys))
	if len(keys) == 0 {
		return out, nil
	}
	placeholders := strings.Repeat("?,", len(keys))
	placeholders = placeholders[:len(placeholders)-1]
	args := make([]any, len(keys))
	for i, k := range keys {
		args[i] = k
	}
	rows, err := s.db.Query(`SELECT key, value FROM business_rules WHERE key IN (`+placeholders+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			out[k] = n
		}
	}
	return out, rows.Err()
}

func (s *BusinessRuleStore) Set(key, value string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return errors.New("key requis")
	}
	res, err := s.db.Exec(`UPDATE business_rules SET value = ?, updated_at = CURRENT_TIMESTAMP WHERE key = ?`, value, key)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrReferentialNotFound
	}
	return nil
}

// ============================================================
// AccompagnateurOverride
// ============================================================

type AccompagnateurOverride struct {
	ID            int64     `json:"id"`
	EventID       string    `json:"event_id"`
	Dossard       int       `json:"dossard"`
	LicenceManual string    `json:"licence_manual,omitempty"`
	Federation    string    `json:"federation,omitempty"`
	Statut        string    `json:"statut,omitempty"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type OverrideStore struct{ db *sql.DB }

func NewOverrideStore(db *sql.DB) *OverrideStore { return &OverrideStore{db: db} }

func (s *OverrideStore) ListByEvent(eventID string) ([]AccompagnateurOverride, error) {
	rows, err := s.db.Query(`SELECT id, event_id, dossard, COALESCE(licence_manual,''), COALESCE(federation,''), COALESCE(statut,''), updated_at FROM accompagnateur_overrides WHERE event_id = ?`, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AccompagnateurOverride{}
	for rows.Next() {
		var o AccompagnateurOverride
		if err := rows.Scan(&o.ID, &o.EventID, &o.Dossard, &o.LicenceManual, &o.Federation, &o.Statut, &o.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (s *OverrideStore) Upsert(eventID string, dossard int, licence, federation, statut string) error {
	if statut != "" && statut != "loisir" && statut != "competition" {
		return errors.New("statut doit être loisir ou competition")
	}
	_, err := s.db.Exec(
		`INSERT INTO accompagnateur_overrides (event_id, dossard, licence_manual, federation, statut, updated_at)
		 VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
		 ON CONFLICT(event_id, dossard) DO UPDATE SET
		   licence_manual = excluded.licence_manual,
		   federation = excluded.federation,
		   statut = excluded.statut,
		   updated_at = CURRENT_TIMESTAMP`,
		eventID, dossard, nullIfEmpty(licence), nullIfEmpty(federation), nullIfEmpty(statut),
	)
	return err
}

func (s *OverrideStore) Delete(eventID string, dossard int) error {
	res, err := s.db.Exec(`DELETE FROM accompagnateur_overrides WHERE event_id = ? AND dossard = ?`, eventID, dossard)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrReferentialNotFound
	}
	return nil
}

// ============================================================
// helpers internes
// ============================================================

func nullIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

func nullIfZeroI64(n int64) any {
	if n == 0 {
		return nil
	}
	return n
}

func defaultStr(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}
