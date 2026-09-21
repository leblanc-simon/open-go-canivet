package xlsxparser

import (
	"database/sql"
	"fmt"
)

// MergeResult résume l'effet d'un import sur la DB.
type MergeResult struct {
	Inserted        int
	Updated         int
	SoftDeleted     int
	ReactivatedSoft int
	CoursesAdded    int
	Total           int
}

// Merge applique un ParsedFile à l'événement donné :
//   - upsert des inscriptions par (event_id, dossard)
//   - soft-delete des inscriptions absentes du nouveau fichier
//   - insertion des race_schedules nouvelles (sans toucher aux start_time existants)
//
// Le tout dans une seule transaction SQLite.
func Merge(db *sql.DB, eventID string, f *ParsedFile) (MergeResult, error) {
	res := MergeResult{Total: len(f.Inscriptions)}

	tx, err := db.Begin()
	if err != nil {
		return res, err
	}
	defer tx.Rollback()

	// 1. Inventaire existant.
	existing := map[int]int{} // dossard -> is_removed
	rows, err := tx.Query(`SELECT dossard, is_removed FROM inscriptions WHERE event_id = ?`, eventID)
	if err != nil {
		return res, fmt.Errorf("query existing: %w", err)
	}
	for rows.Next() {
		var d, removed int
		if err := rows.Scan(&d, &removed); err != nil {
			rows.Close()
			return res, err
		}
		existing[d] = removed
	}
	rows.Close()

	// 2. Upsert des nouvelles inscriptions.
	updateStmt, err := tx.Prepare(`UPDATE inscriptions SET
		puce=?, nom=?, prenom=?, genre=?, course_raw=?, course_code=?,
		date_naissance=?, categorie=?, categorie_handisport=?,
		chien_nom=?, chien_race=?, chien_puce=?, chien_puce_normalisee=?,
		chien_date_naissance=?, chien_sexe=?,
		club=?, region=?, regle=?, montant=?,
		licence_validee=?, certificat_medical_valide=?, vaccins_valides=?,
		federation=?, licence=?,
		adresse=?, additional=?, code_postal=?, ville=?, pays=?,
		telephone=?, email=?, accompagnateur=?, date_inscription=?,
		dossard_temporaire=?,
		last_imported_at=CURRENT_TIMESTAMP, is_removed=0
		WHERE event_id=? AND dossard=?`)
	if err != nil {
		return res, err
	}
	defer updateStmt.Close()

	insertStmt, err := tx.Prepare(`INSERT INTO inscriptions
		(event_id, dossard, puce, nom, prenom, genre, course_raw, course_code,
		date_naissance, categorie, categorie_handisport,
		chien_nom, chien_race, chien_puce, chien_puce_normalisee,
		chien_date_naissance, chien_sexe,
		club, region, regle, montant,
		licence_validee, certificat_medical_valide, vaccins_valides,
		federation, licence,
		adresse, additional, code_postal, ville, pays,
		telephone, email, accompagnateur, date_inscription, dossard_temporaire)
		VALUES (?,?,?,?,?,?,?,?, ?,?,?, ?,?,?,?, ?,?, ?,?,?,?, ?,?,?, ?,?, ?,?,?,?,?, ?,?,?,?, ?)`)
	if err != nil {
		return res, err
	}
	defer insertStmt.Close()

	seen := make(map[int]bool, len(f.Inscriptions))
	for _, in := range f.Inscriptions {
		seen[in.Dossard] = true

		var dateInsc any
		if !in.DateInscription.IsZero() {
			dateInsc = in.DateInscription.UTC()
		}

		if prevRemoved, ok := existing[in.Dossard]; ok {
			_, err := updateStmt.Exec(
				nullIfEmpty(in.Puce), in.Nom, in.Prenom, nullIfEmpty(in.Genre),
				nullIfEmpty(in.CourseRaw), nullIfEmpty(in.CourseCode),
				nullIfEmpty(in.DateNaissance), nullIfEmpty(in.Categorie), nullIfEmpty(in.CategorieHandisport),
				nullIfEmpty(in.ChienNom), nullIfEmpty(in.ChienRace), nullIfEmpty(in.ChienPuce), nullIfEmpty(in.ChienPuceNormalisee),
				nullIfEmpty(in.ChienDateNaissance), nullIfEmpty(in.ChienSexe),
				nullIfEmpty(in.Club), nullIfEmpty(in.Region), in.Regle, in.Montant,
				in.LicenceValidee, in.CertificatMedicalValide, in.VaccinsValides,
				nullIfEmpty(in.Federation), nullIfEmpty(in.Licence),
				nullIfEmpty(in.Adresse), nullIfEmpty(in.Additional), nullIfEmpty(in.CodePostal),
				nullIfEmpty(in.Ville), nullIfEmpty(in.Pays),
				nullIfEmpty(in.Telephone), nullIfEmpty(in.Email), nullIfEmpty(in.Accompagnateur),
				dateInsc, boolToInt(in.DossardTemporaire),
				eventID, in.Dossard,
			)
			if err != nil {
				return res, fmt.Errorf("update dossard %d: %w", in.Dossard, err)
			}
			res.Updated++
			if prevRemoved == 1 {
				res.ReactivatedSoft++
			}
		} else {
			_, err := insertStmt.Exec(
				eventID, in.Dossard, nullIfEmpty(in.Puce), in.Nom, in.Prenom, nullIfEmpty(in.Genre),
				nullIfEmpty(in.CourseRaw), nullIfEmpty(in.CourseCode),
				nullIfEmpty(in.DateNaissance), nullIfEmpty(in.Categorie), nullIfEmpty(in.CategorieHandisport),
				nullIfEmpty(in.ChienNom), nullIfEmpty(in.ChienRace), nullIfEmpty(in.ChienPuce), nullIfEmpty(in.ChienPuceNormalisee),
				nullIfEmpty(in.ChienDateNaissance), nullIfEmpty(in.ChienSexe),
				nullIfEmpty(in.Club), nullIfEmpty(in.Region), in.Regle, in.Montant,
				in.LicenceValidee, in.CertificatMedicalValide, in.VaccinsValides,
				nullIfEmpty(in.Federation), nullIfEmpty(in.Licence),
				nullIfEmpty(in.Adresse), nullIfEmpty(in.Additional), nullIfEmpty(in.CodePostal),
				nullIfEmpty(in.Ville), nullIfEmpty(in.Pays),
				nullIfEmpty(in.Telephone), nullIfEmpty(in.Email), nullIfEmpty(in.Accompagnateur),
				dateInsc, boolToInt(in.DossardTemporaire),
			)
			if err != nil {
				return res, fmt.Errorf("insert dossard %d: %w", in.Dossard, err)
			}
			res.Inserted++
		}
	}

	// 3. Soft-delete des dossards absents.
	for dossard, removed := range existing {
		if seen[dossard] || removed == 1 {
			continue
		}
		if _, err := tx.Exec(`UPDATE inscriptions SET is_removed=1 WHERE event_id=? AND dossard=?`, eventID, dossard); err != nil {
			return res, fmt.Errorf("soft-delete dossard %d: %w", dossard, err)
		}
		res.SoftDeleted++
	}

	// 4. Upsert des races (sans écraser start_time existant).
	for i, c := range f.Courses {
		r, err := tx.Exec(`INSERT OR IGNORE INTO race_schedules
			(event_id, race_code, race_label, race_label_full, position)
			VALUES (?, ?, ?, ?, ?)`,
			eventID, c.Code, c.Label, c.LabelFull, i,
		)
		if err != nil {
			return res, fmt.Errorf("insert race %s: %w", c.Code, err)
		}
		if n, _ := r.RowsAffected(); n > 0 {
			res.CoursesAdded++
		}
	}

	if _, err := tx.Exec(`UPDATE events SET updated_at=CURRENT_TIMESTAMP WHERE id=?`, eventID); err != nil {
		return res, err
	}

	if err := tx.Commit(); err != nil {
		return res, err
	}
	return res, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
