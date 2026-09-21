package xlsxparser

import (
	"database/sql"
	"fmt"
	"strconv"
	"strings"
)

// DefaultTempDossardStart est le premier numéro attribué quand la règle
// métier temp_dossard_start est absente.
const DefaultTempDossardStart = 9001

// TempDossardResult résume une attribution.
type TempDossardResult struct {
	Assigned int // numéros nouvellement alloués
	Reused   int // numéros retrouvés d'un import précédent
}

// AssignTempDossards attribue un dossard provisoire à chaque inscription qui
// n'en porte pas. L'association identité → numéro est persistée dans
// temp_dossards afin qu'un ré-import réattribue le même numéro : c'est ce qui
// garde les item_key du rapport stables (cases cochées, commentaires).
//
// À appeler entre ParseWithOptions(TempDossards: true) et Merge.
func AssignTempDossards(db *sql.DB, eventID string, f *ParsedFile) (TempDossardResult, error) {
	var res TempDossardResult

	needs := false
	for i := range f.Inscriptions {
		if f.Inscriptions[i].Dossard == 0 {
			needs = true
			break
		}
	}
	if !needs {
		return res, nil
	}

	tx, err := db.Begin()
	if err != nil {
		return res, err
	}
	defer tx.Rollback()

	known := map[string]int{}
	rows, err := tx.Query(`SELECT identity_key, dossard FROM temp_dossards WHERE event_id = ?`, eventID)
	if err != nil {
		return res, fmt.Errorf("lecture temp_dossards: %w", err)
	}
	for rows.Next() {
		var k string
		var d int
		if err := rows.Scan(&k, &d); err != nil {
			rows.Close()
			return res, err
		}
		known[k] = d
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return res, err
	}

	next, err := nextTempDossard(tx, eventID, known)
	if err != nil {
		return res, err
	}

	used := map[int]bool{}
	for _, d := range known {
		used[d] = true
	}
	for _, in := range f.Inscriptions {
		if in.Dossard > 0 {
			used[in.Dossard] = true
		}
	}

	insert, err := tx.Prepare(`INSERT INTO temp_dossards (event_id, identity_key, dossard) VALUES (?, ?, ?)`)
	if err != nil {
		return res, err
	}
	defer insert.Close()

	seenKeys := map[string]int{}
	for i := range f.Inscriptions {
		in := &f.Inscriptions[i]
		if in.Dossard > 0 {
			continue
		}
		key := identityKey(*in)
		// Deux lignes identiques sur tous les critères : on les distingue par
		// un suffixe d'ordre, stable tant que le fichier garde le même contenu.
		seenKeys[key]++
		if n := seenKeys[key]; n > 1 {
			key = fmt.Sprintf("%s#%d", key, n)
		}

		if d, ok := known[key]; ok {
			in.Dossard = d
			in.DossardTemporaire = true
			res.Reused++
			continue
		}
		for used[next] {
			next++
		}
		if _, err := insert.Exec(eventID, key, next); err != nil {
			return res, fmt.Errorf("attribution dossard provisoire: %w", err)
		}
		in.Dossard = next
		in.DossardTemporaire = true
		used[next] = true
		known[key] = next
		res.Assigned++
	}

	if err := tx.Commit(); err != nil {
		return res, err
	}
	return res, nil
}

// nextTempDossard choisit le point de départ : la règle métier
// temp_dossard_start, relevée au-delà des numéros déjà attribués ou occupés.
func nextTempDossard(tx *sql.Tx, eventID string, known map[string]int) (int, error) {
	start := DefaultTempDossardStart
	var raw string
	err := tx.QueryRow(`SELECT value FROM business_rules WHERE key = 'temp_dossard_start'`).Scan(&raw)
	switch {
	case err == nil:
		if v, convErr := strconv.Atoi(strings.TrimSpace(raw)); convErr == nil && v > 0 {
			start = v
		}
	case err != sql.ErrNoRows:
		return 0, err
	}

	for _, d := range known {
		if d >= start {
			start = d + 1
		}
	}

	var maxExisting sql.NullInt64
	if err := tx.QueryRow(`SELECT MAX(dossard) FROM inscriptions WHERE event_id = ?`, eventID).Scan(&maxExisting); err != nil {
		return 0, err
	}
	if maxExisting.Valid && int(maxExisting.Int64) >= start {
		start = int(maxExisting.Int64) + 1
	}
	return start, nil
}

// identityKey construit la clé d'identité d'une inscription sans dossard.
// La licence prime ; à défaut on retombe sur nom + prénom. La course et le
// chien complètent la clé car une même personne peut courir plusieurs
// épreuves, éventuellement avec des chiens différents.
func identityKey(in ParsedInscription) string {
	ident := slugify(in.Licence)
	if ident == "" {
		ident = slugify(in.Nom + " " + in.Prenom)
	}
	dog := in.ChienPuceNormalisee
	if dog == "" {
		dog = slugify(in.ChienNom)
	}
	return strings.Join([]string{ident, slugify(in.CourseCode), dog}, "|")
}

// PurgeTempDossards efface les attributions d'un événement : à utiliser quand
// les vrais dossards arrivent, pour que le prochain import reparte à zéro.
func PurgeTempDossards(db *sql.DB, eventID string) error {
	_, err := db.Exec(`DELETE FROM temp_dossards WHERE event_id = ?`, eventID)
	return err
}
