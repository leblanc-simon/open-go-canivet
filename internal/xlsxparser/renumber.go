package xlsxparser

import (
	"database/sql"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// RenumberPair rattache une inscription à dossard provisoire au numéro
// définitif porté par la ligne correspondante du nouveau fichier.
type RenumberPair struct {
	From      int    `json:"from"`
	To        int    `json:"to"`
	Nom       string `json:"nom"`
	Prenom    string `json:"prenom"`
	Course    string `json:"course"`
	ChienNom  string `json:"chien_nom"`
	Licence   string `json:"licence"`
	MatchedBy string `json:"matched_by"` // "identite" | "nom_chien"
}

// RenumberIssue décrit un cas que le rapprochement n'a pas su trancher.
type RenumberIssue struct {
	Dossard  int    `json:"dossard,omitempty"` // renseigné côté inscription existante
	Row      int    `json:"row,omitempty"`     // renseigné côté fichier
	Nom      string `json:"nom"`
	Prenom   string `json:"prenom"`
	Course   string `json:"course"`
	ChienNom string `json:"chien_nom"`
	Reason   string `json:"reason"`
}

// RenumberPlan est le résultat d'un rapprochement à blanc : rien n'est écrit.
type RenumberPlan struct {
	Pairs     []RenumberPair  `json:"pairs"`
	Unmatched []RenumberIssue `json:"unmatched"` // lignes du fichier sans correspondance
	Orphans   []RenumberIssue `json:"orphans"`   // inscriptions provisoires sans ligne
	Conflicts []RenumberIssue `json:"conflicts"` // numéro cible déjà pris, ambiguïtés
	Provisory int             `json:"provisory"` // inscriptions provisoires de l'événement
}

// Applicable signale qu'il y a quelque chose à renuméroter.
func (p RenumberPlan) Applicable() bool { return len(p.Pairs) > 0 }

type existingInscription struct {
	Dossard             int
	Nom                 string
	Prenom              string
	CourseCode          string
	ChienNom            string
	ChienPuceNormalisee string
	Licence             string
	Temporaire          bool
}

// PlanRenumber rapproche les lignes du fichier des inscriptions à dossard
// provisoire de l'événement, sans rien écrire.
//
// Deux passes : la clé d'identité complète (licence sinon nom+prénom, plus
// course et chien), puis, pour les restants, nom+prénom+course+nom du chien.
// La seconde passe rattrape le cas courant où le numéro de licence, absent de
// l'export provisoire, apparaît dans l'export définitif.
func PlanRenumber(db *sql.DB, eventID string, f *ParsedFile) (RenumberPlan, error) {
	var plan RenumberPlan

	existing, err := loadInscriptions(db, eventID)
	if err != nil {
		return plan, err
	}

	provisory := make([]existingInscription, 0)
	takenByFinal := map[int]existingInscription{}
	for _, in := range existing {
		if in.Temporaire {
			provisory = append(provisory, in)
			continue
		}
		takenByFinal[in.Dossard] = in
	}
	plan.Provisory = len(provisory)
	if len(provisory) == 0 {
		return plan, nil
	}

	// Seules les lignes portant un vrai dossard peuvent renuméroter.
	incoming := make([]ParsedInscription, 0, len(f.Inscriptions))
	for _, in := range f.Inscriptions {
		if in.Dossard > 0 && !in.DossardTemporaire {
			incoming = append(incoming, in)
		}
	}
	if len(incoming) == 0 {
		return plan, nil
	}

	matchedExisting := map[int]bool{}
	matchedIncoming := map[int]bool{}

	passes := []struct {
		label string
		keyOf func(existingInscription) string
	}{
		{"identite", identityKeyOfExisting},
		{"nom_chien", nameKeyOfExisting},
	}
	for _, pass := range passes {
		keyOf := pass.keyOf
		incomingKey := incomingKeyFor(keyOf)
		byKey := map[string][]int{} // clé -> index dans provisory
		for i, in := range provisory {
			if matchedExisting[in.Dossard] {
				continue
			}
			k := keyOf(in)
			byKey[k] = append(byKey[k], i)
		}

		for i, row := range incoming {
			if matchedIncoming[i] {
				continue
			}
			k := incomingKey(row)
			candidates := byKey[k]
			if len(candidates) == 0 {
				continue
			}
			if len(candidates) > 1 {
				plan.Conflicts = append(plan.Conflicts, RenumberIssue{
					Row: row.SourceRow, Nom: row.Nom, Prenom: row.Prenom,
					Course: row.CourseLabel, ChienNom: row.ChienNom,
					Reason: "plusieurs inscriptions provisoires correspondent",
				})
				delete(byKey, k)
				continue
			}
			cand := provisory[candidates[0]]
			if other, clash := takenByFinal[row.Dossard]; clash {
				plan.Conflicts = append(plan.Conflicts, RenumberIssue{
					Row: row.SourceRow, Nom: row.Nom, Prenom: row.Prenom,
					Course: row.CourseLabel, ChienNom: row.ChienNom,
					Reason: fmt.Sprintf("le dossard %d est déjà porté par %s %s", row.Dossard, other.Nom, other.Prenom),
				})
				// Numéro cible pris : inutile de retenter cette ligne à la
				// passe suivante, aucun candidat ne changera le verdict.
				matchedIncoming[i] = true
				continue
			}
			matchedExisting[cand.Dossard] = true
			matchedIncoming[i] = true
			delete(byKey, k)

			plan.Pairs = append(plan.Pairs, RenumberPair{
				From: cand.Dossard, To: row.Dossard,
				Nom: row.Nom, Prenom: row.Prenom, Course: row.CourseLabel,
				ChienNom: row.ChienNom, Licence: row.Licence,
				MatchedBy: pass.label,
			})
		}
	}

	// Deux lignes du fichier ne doivent pas viser le même numéro.
	seenTarget := map[int]int{}
	kept := plan.Pairs[:0]
	for _, p := range plan.Pairs {
		if first, dup := seenTarget[p.To]; dup {
			plan.Conflicts = append(plan.Conflicts, RenumberIssue{
				Dossard: p.From, Nom: p.Nom, Prenom: p.Prenom, Course: p.Course, ChienNom: p.ChienNom,
				Reason: fmt.Sprintf("le dossard %d est déjà visé par l'inscription provisoire %d", p.To, first),
			})
			matchedExisting[p.From] = false
			continue
		}
		seenTarget[p.To] = p.From
		kept = append(kept, p)
	}
	plan.Pairs = kept

	for i, row := range incoming {
		if !matchedIncoming[i] {
			plan.Unmatched = append(plan.Unmatched, RenumberIssue{
				Row: row.SourceRow, Nom: row.Nom, Prenom: row.Prenom,
				Course: row.CourseLabel, ChienNom: row.ChienNom,
				Reason: "aucune inscription provisoire correspondante",
			})
		}
	}
	for _, in := range provisory {
		if !matchedExisting[in.Dossard] {
			plan.Orphans = append(plan.Orphans, RenumberIssue{
				Dossard: in.Dossard, Nom: in.Nom, Prenom: in.Prenom,
				Course: in.CourseCode, ChienNom: in.ChienNom,
				Reason: "absente du nouveau fichier — sera retirée du rapport",
			})
		}
	}

	sort.Slice(plan.Pairs, func(i, j int) bool { return plan.Pairs[i].To < plan.Pairs[j].To })
	return plan, nil
}

// RenumberResult résume une application.
type RenumberResult struct {
	Renumbered  int `json:"renumbered"`
	StatesMoved int `json:"states_moved"`
}

// ApplyRenumber renumérote les inscriptions et déplace les états du rapport
// (cases cochées, commentaires) vers les nouvelles clés. Tout ou rien.
//
// À appeler avant Merge : les inscriptions portent alors déjà leur numéro
// définitif, et le merge les met simplement à jour.
func ApplyRenumber(db *sql.DB, eventID string, pairs []RenumberPair) (RenumberResult, error) {
	var res RenumberResult
	if len(pairs) == 0 {
		return res, nil
	}

	tx, err := db.Begin()
	if err != nil {
		return res, err
	}
	defer tx.Rollback()

	mapping := make(map[int]int, len(pairs))
	for _, p := range pairs {
		if p.From <= 0 || p.To <= 0 {
			return res, fmt.Errorf("rattachement invalide : %d → %d", p.From, p.To)
		}
		if _, dup := mapping[p.From]; dup {
			return res, fmt.Errorf("le dossard provisoire %d est rattaché deux fois", p.From)
		}
		mapping[p.From] = p.To
	}
	targets := map[int]bool{}
	for _, to := range mapping {
		if targets[to] {
			return res, fmt.Errorf("le dossard %d est visé par deux rattachements", to)
		}
		targets[to] = true
	}

	for from, to := range mapping {
		var temporaire int
		err := tx.QueryRow(`SELECT dossard_temporaire FROM inscriptions WHERE event_id = ? AND dossard = ?`,
			eventID, from).Scan(&temporaire)
		if err == sql.ErrNoRows {
			return res, fmt.Errorf("dossard provisoire %d introuvable", from)
		}
		if err != nil {
			return res, err
		}
		if temporaire != 1 {
			return res, fmt.Errorf("le dossard %d n'est pas provisoire", from)
		}
		var occupied int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM inscriptions WHERE event_id = ? AND dossard = ? AND dossard_temporaire = 0`,
			eventID, to).Scan(&occupied); err != nil {
			return res, err
		}
		if occupied > 0 {
			return res, fmt.Errorf("le dossard %d est déjà attribué", to)
		}
	}

	// Deux phases : les numéros source et cible peuvent se chevaucher, et
	// UNIQUE(event_id, dossard) est vérifié à chaque ligne. On gare d'abord
	// les lignes sur des numéros négatifs, libres par construction.
	parking := map[int]int{}
	park := -1
	for from := range mapping {
		parking[from] = park
		if _, err := tx.Exec(`UPDATE inscriptions SET dossard = ? WHERE event_id = ? AND dossard = ?`,
			park, eventID, from); err != nil {
			return res, fmt.Errorf("renumérotation (phase 1) du dossard %d : %w", from, err)
		}
		park--
	}
	for from, to := range mapping {
		r, err := tx.Exec(`UPDATE inscriptions SET dossard = ?, dossard_temporaire = 0
			WHERE event_id = ? AND dossard = ?`, to, eventID, parking[from])
		if err != nil {
			return res, fmt.Errorf("renumérotation (phase 2) du dossard %d → %d : %w", from, to, err)
		}
		if n, _ := r.RowsAffected(); n > 0 {
			res.Renumbered++
		}
	}

	moved, err := remapReportStates(tx, eventID, mapping)
	if err != nil {
		return res, err
	}
	res.StatesMoved = moved

	for from := range mapping {
		if _, err := tx.Exec(`DELETE FROM temp_dossards WHERE event_id = ? AND dossard = ?`, eventID, from); err != nil {
			return res, err
		}
	}

	if err := tx.Commit(); err != nil {
		return res, err
	}
	return res, nil
}

// remapReportStates réécrit les item_key qui référencent un dossard renuméroté.
// Passe par une clé de garage pour la même raison que les dossards : la
// contrainte UNIQUE(event_id, check_type, item_key) est vérifiée ligne à ligne.
func remapReportStates(tx *sql.Tx, eventID string, mapping map[int]int) (int, error) {
	rows, err := tx.Query(`SELECT id, check_type, item_key FROM report_item_states WHERE event_id = ?`, eventID)
	if err != nil {
		return 0, err
	}
	type change struct {
		id        int64
		checkType string
		newKey    string
	}
	var changes []change
	for rows.Next() {
		var id int64
		var checkType, key string
		if err := rows.Scan(&id, &checkType, &key); err != nil {
			rows.Close()
			return 0, err
		}
		if newKey, ok := RemapItemKey(key, mapping); ok {
			changes = append(changes, change{id, checkType, newKey})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(changes) == 0 {
		return 0, nil
	}

	for _, c := range changes {
		if _, err := tx.Exec(`UPDATE report_item_states SET item_key = ? WHERE id = ?`,
			parkedKey(c.id), c.id); err != nil {
			return 0, err
		}
	}
	for _, c := range changes {
		var conflict int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM report_item_states
			WHERE event_id = ? AND check_type = ? AND item_key = ?`,
			eventID, c.checkType, c.newKey).Scan(&conflict); err != nil {
			return 0, err
		}
		if conflict > 0 {
			return 0, fmt.Errorf("état de rapport déjà présent pour %s / %s — renumérotation annulée", c.checkType, c.newKey)
		}
		if _, err := tx.Exec(`UPDATE report_item_states SET item_key = ? WHERE id = ?`, c.newKey, c.id); err != nil {
			return 0, err
		}
	}
	return len(changes), nil
}

func parkedKey(id int64) string { return fmt.Sprintf("\x00renumber:%d", id) }

// RemapItemKey réécrit une clé d'état de rapport en fonction des dossards
// renumérotés. La reconnaissance se fait sur la FORME de la clé, pas sur le
// check_type, pour ne pas dépendre de la liste des contrôles :
//
//	"9001"       → "42"        (majorité des contrôles)
//	"9001-9105"  → "42-58"     (multi_race_person, re-trié comme le contrôle)
//	"12|9001"    → "12|42"     (incivility_register : id de fiche | dossard)
//
// Les clés bâties sur une puce ou un nom (shared_dogs, repeat_offenders,
// cumulative_alerts…) ne contiennent aucun dossard connu et passent intactes :
// une puce à 15 chiffres ne peut pas figurer dans le mapping, dont les clés
// sont des numéros de dossard provisoires.
func RemapItemKey(key string, mapping map[int]int) (string, bool) {
	if len(mapping) == 0 || key == "" {
		return key, false
	}

	if n, err := strconv.Atoi(key); err == nil {
		if to, ok := mapping[n]; ok {
			return strconv.Itoa(to), true
		}
		return key, false
	}

	if parts := strings.Split(key, "-"); len(parts) > 1 {
		out := make([]string, len(parts))
		changed := false
		for i, p := range parts {
			n, err := strconv.Atoi(p)
			if err != nil {
				return key, false // pas une liste de dossards
			}
			out[i] = p
			if to, ok := mapping[n]; ok {
				out[i] = strconv.Itoa(to)
				changed = true
			}
		}
		if !changed {
			return key, false
		}
		sort.Strings(out) // le contrôle trie les dossards comme des chaînes
		return strings.Join(out, "-"), true
	}

	if i := strings.LastIndex(key, "|"); i >= 0 {
		head, tail := key[:i], key[i+1:]
		if _, err := strconv.Atoi(head); err != nil {
			return key, false // partie gauche non numérique : clé nom/licence
		}
		n, err := strconv.Atoi(tail)
		if err != nil {
			return key, false
		}
		if to, ok := mapping[n]; ok {
			return head + "|" + strconv.Itoa(to), true
		}
	}
	return key, false
}

func loadInscriptions(db *sql.DB, eventID string) ([]existingInscription, error) {
	rows, err := db.Query(`SELECT dossard, nom, prenom, COALESCE(course_code,''),
		COALESCE(chien_nom,''), COALESCE(chien_puce_normalisee,''), COALESCE(licence,''), dossard_temporaire
		FROM inscriptions WHERE event_id = ? AND is_removed = 0`, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []existingInscription
	for rows.Next() {
		var in existingInscription
		var temp int
		if err := rows.Scan(&in.Dossard, &in.Nom, &in.Prenom, &in.CourseCode,
			&in.ChienNom, &in.ChienPuceNormalisee, &in.Licence, &temp); err != nil {
			return nil, err
		}
		in.Temporaire = temp == 1
		out = append(out, in)
	}
	return out, rows.Err()
}

func identityKeyOfExisting(in existingInscription) string {
	return identityKey(ParsedInscription{
		Licence: in.Licence, Nom: in.Nom, Prenom: in.Prenom,
		CourseCode: in.CourseCode, ChienNom: in.ChienNom,
		ChienPuceNormalisee: in.ChienPuceNormalisee,
	})
}

func nameKeyOfExisting(in existingInscription) string {
	return nameCourseDogKey(in.Nom, in.Prenom, in.CourseCode, in.ChienNom)
}

// incomingKeyFor dérive, pour une fonction de clé côté base, son équivalent
// côté fichier — les deux doivent produire la même chaîne pour la même personne.
func incomingKeyFor(keyOf func(existingInscription) string) func(ParsedInscription) string {
	return func(row ParsedInscription) string {
		return keyOf(existingInscription{
			Nom: row.Nom, Prenom: row.Prenom, CourseCode: row.CourseCode,
			ChienNom: row.ChienNom, ChienPuceNormalisee: row.ChienPuceNormalisee,
			Licence: row.Licence,
		})
	}
}

func nameCourseDogKey(nom, prenom, courseCode, chienNom string) string {
	return strings.Join([]string{
		slugify(nom), slugify(prenom), slugify(courseCode), slugify(chienNom),
	}, "|")
}
