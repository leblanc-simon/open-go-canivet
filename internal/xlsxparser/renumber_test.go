package xlsxparser

import (
	"database/sql"
	"fmt"
	"testing"
)

// seedProvisory importe trois inscriptions sans dossard, leur attribue des
// numéros provisoires et pose quelques états de rapport dessus.
func seedProvisory(t *testing.T, conn *sql.DB) *ParsedFile {
	t.Helper()
	f := fileWithoutDossards()
	if _, err := AssignTempDossards(conn, "ev", f); err != nil {
		t.Fatalf("assign: %v", err)
	}
	if _, err := Merge(conn, "ev", f); err != nil {
		t.Fatalf("merge: %v", err)
	}
	return f
}

func seedState(t *testing.T, conn *sql.DB, checkType, itemKey, comment string) {
	t.Helper()
	if _, err := conn.Exec(`INSERT INTO report_item_states (event_id, check_type, item_key, checked, comment)
		VALUES ('ev', ?, ?, 1, ?)`, checkType, itemKey, comment); err != nil {
		t.Fatalf("seed state: %v", err)
	}
}

func stateComment(t *testing.T, conn *sql.DB, checkType, itemKey string) string {
	t.Helper()
	var c string
	err := conn.QueryRow(`SELECT COALESCE(comment,'') FROM report_item_states
		WHERE event_id='ev' AND check_type=? AND item_key=?`, checkType, itemKey).Scan(&c)
	if err == sql.ErrNoRows {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// finalFile reprend les mêmes participants avec leurs dossards définitifs.
func finalFile() *ParsedFile {
	items := []ParsedInscription{
		{Dossard: 12, SourceRow: 3, Nom: "Dupont", Prenom: "Marie", Licence: "C001234", CourseCode: "canicourt", ChienPuceNormalisee: "756098100771592"},
		{Dossard: 13, SourceRow: 4, Nom: "Dupont", Prenom: "Marie", Licence: "C001234", CourseCode: "canivtt", ChienPuceNormalisee: "756098100771592"},
		{Dossard: 14, SourceRow: 5, Nom: "Martin", Prenom: "Jean", CourseCode: "canicourt", ChienNom: "Medor"},
	}
	return &ParsedFile{Inscriptions: items, Courses: buildCourses(items)}
}

func TestPlanRenumber_RapprocheTout(t *testing.T) {
	conn := newEventDB(t)
	before := seedProvisory(t, conn)

	plan, err := PlanRenumber(conn, "ev", finalFile())
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if plan.Provisory != 3 || len(plan.Pairs) != 3 {
		t.Fatalf("provisoires=%d paires=%d", plan.Provisory, len(plan.Pairs))
	}
	if len(plan.Unmatched) != 0 || len(plan.Orphans) != 0 || len(plan.Conflicts) != 0 {
		t.Errorf("cas non résolus: unmatched=%v orphans=%v conflicts=%v", plan.Unmatched, plan.Orphans, plan.Conflicts)
	}

	want := map[int]int{} // ancien → nouveau, d'après l'ordre des deux fichiers
	final := finalFile()
	for i := range before.Inscriptions {
		want[before.Inscriptions[i].Dossard] = final.Inscriptions[i].Dossard
	}
	for _, p := range plan.Pairs {
		if want[p.From] != p.To {
			t.Errorf("paire %d → %d, attendu → %d", p.From, p.To, want[p.From])
		}
		if p.MatchedBy != "identite" {
			t.Errorf("paire %d rapprochée par %q", p.From, p.MatchedBy)
		}
	}
}

// Cas courant : la licence est absente de l'export provisoire et présente dans
// l'export définitif. La clé d'identité change, la seconde passe rattrape.
func TestPlanRenumber_LicenceApparueEntreDeuxExports(t *testing.T) {
	conn := newEventDB(t)
	sans := &ParsedFile{Inscriptions: []ParsedInscription{
		{Nom: "Leroy", Prenom: "Alice", CourseCode: "canivtt", ChienNom: "Nala"},
	}}
	sans.Courses = buildCourses(sans.Inscriptions)
	if _, err := AssignTempDossards(conn, "ev", sans); err != nil {
		t.Fatalf("assign: %v", err)
	}
	if _, err := Merge(conn, "ev", sans); err != nil {
		t.Fatalf("merge: %v", err)
	}

	avec := &ParsedFile{Inscriptions: []ParsedInscription{
		{Dossard: 7, SourceRow: 3, Nom: "Leroy", Prenom: "Alice", Licence: "C009999", CourseCode: "canivtt", ChienNom: "Nala"},
	}}
	plan, err := PlanRenumber(conn, "ev", avec)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if len(plan.Pairs) != 1 {
		t.Fatalf("paires = %d, want 1 (plan: %+v)", len(plan.Pairs), plan)
	}
	if plan.Pairs[0].To != 7 || plan.Pairs[0].MatchedBy != "nom_chien" {
		t.Errorf("paire = %+v", plan.Pairs[0])
	}
}

func TestPlanRenumber_OrphelinsEtNouveaux(t *testing.T) {
	conn := newEventDB(t)
	seedProvisory(t, conn)

	partiel := &ParsedFile{Inscriptions: []ParsedInscription{
		{Dossard: 12, SourceRow: 3, Nom: "Dupont", Prenom: "Marie", Licence: "C001234", CourseCode: "canicourt", ChienPuceNormalisee: "756098100771592"},
		{Dossard: 99, SourceRow: 4, Nom: "Nouveau", Prenom: "Venu", CourseCode: "canivtt", ChienNom: "Rex"},
	}}
	plan, err := PlanRenumber(conn, "ev", partiel)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if len(plan.Pairs) != 1 {
		t.Fatalf("paires = %d, want 1", len(plan.Pairs))
	}
	if len(plan.Unmatched) != 1 || plan.Unmatched[0].Nom != "Nouveau" {
		t.Errorf("unmatched = %+v", plan.Unmatched)
	}
	if len(plan.Orphans) != 2 {
		t.Errorf("orphelins = %+v", plan.Orphans)
	}
}

func TestPlanRenumber_DossardDejaAttribue(t *testing.T) {
	conn := newEventDB(t)
	seedProvisory(t, conn)

	// Une inscription définitive occupe déjà le numéro 12. Insertion directe :
	// passer par Merge soft-supprimerait les provisoires, absentes de ce fichier.
	if _, err := conn.Exec(`INSERT INTO inscriptions (event_id, dossard, nom, prenom, course_code)
		VALUES ('ev', 12, 'Occupant', 'Déjà', 'canicourt')`); err != nil {
		t.Fatalf("seed occupant: %v", err)
	}

	plan, err := PlanRenumber(conn, "ev", finalFile())
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if len(plan.Conflicts) != 1 {
		t.Fatalf("conflits = %+v", plan.Conflicts)
	}
	for _, p := range plan.Pairs {
		if p.To == 12 {
			t.Errorf("le numéro 12 ne devrait pas être proposé : %+v", p)
		}
	}
}

func TestApplyRenumber_ConserveLesEtatsDuRapport(t *testing.T) {
	conn := newEventDB(t)
	before := seedProvisory(t, conn)
	d0 := before.Inscriptions[0].Dossard // Dupont / canicourt
	d1 := before.Inscriptions[1].Dossard // Dupont / canivtt
	d2 := before.Inscriptions[2].Dossard // Martin / canicourt

	seedState(t, conn, "old_dogs", itoa(d0), "chien vu par le vétérinaire")
	seedState(t, conn, "multi_race_person", itoa(d0)+"-"+itoa(d1), "repos suffisant")
	seedState(t, conn, "incivility_register", "7|"+itoa(d2), "avertissement notifié")
	seedState(t, conn, "shared_dogs", "756098100771592", "même propriétaire")

	plan, err := PlanRenumber(conn, "ev", finalFile())
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	res, err := ApplyRenumber(conn, "ev", plan.Pairs)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if res.Renumbered != 3 {
		t.Errorf("renumérotées = %d, want 3", res.Renumbered)
	}
	if res.StatesMoved != 3 {
		t.Errorf("états déplacés = %d, want 3", res.StatesMoved)
	}

	mapping := map[int]int{}
	for _, p := range plan.Pairs {
		mapping[p.From] = p.To
	}
	if got := stateComment(t, conn, "old_dogs", itoa(mapping[d0])); got != "chien vu par le vétérinaire" {
		t.Errorf("état old_dogs perdu : %q", got)
	}
	newKey := sortedPair(itoa(mapping[d0]), itoa(mapping[d1]))
	if got := stateComment(t, conn, "multi_race_person", newKey); got != "repos suffisant" {
		t.Errorf("état multi_race_person perdu (clé %s) : %q", newKey, got)
	}
	if got := stateComment(t, conn, "incivility_register", "7|"+itoa(mapping[d2])); got != "avertissement notifié" {
		t.Errorf("état incivility_register perdu : %q", got)
	}
	if got := stateComment(t, conn, "shared_dogs", "756098100771592"); got != "même propriétaire" {
		t.Errorf("état sur puce modifié à tort : %q", got)
	}

	// Les inscriptions portent leur numéro définitif et ne sont plus provisoires.
	var temp, n int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM inscriptions WHERE event_id='ev' AND dossard IN (12,13,14)`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Errorf("%d inscriptions renumérotées en base, want 3", n)
	}
	if err := conn.QueryRow(`SELECT COUNT(*) FROM inscriptions WHERE event_id='ev' AND dossard_temporaire=1`).Scan(&temp); err != nil {
		t.Fatal(err)
	}
	if temp != 0 {
		t.Errorf("%d inscriptions encore marquées provisoires", temp)
	}
	var leftover int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM temp_dossards WHERE event_id='ev'`).Scan(&leftover); err != nil {
		t.Fatal(err)
	}
	if leftover != 0 {
		t.Errorf("%d attributions provisoires non purgées", leftover)
	}
}

// Après rattachement, le merge du fichier définitif doit se contenter de mettre
// à jour : aucune insertion, aucun soft-delete.
func TestApplyRenumber_PuisMergeSansDoublon(t *testing.T) {
	conn := newEventDB(t)
	seedProvisory(t, conn)

	final := finalFile()
	plan, err := PlanRenumber(conn, "ev", final)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if _, err := ApplyRenumber(conn, "ev", plan.Pairs); err != nil {
		t.Fatalf("apply: %v", err)
	}
	res, err := Merge(conn, "ev", final)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if res.Inserted != 0 || res.Updated != 3 || res.SoftDeleted != 0 {
		t.Errorf("merge après rattachement : +%d ~%d soft-%d", res.Inserted, res.Updated, res.SoftDeleted)
	}
}

// Les numéros définitifs peuvent recouvrir des numéros provisoires en cours de
// déplacement : la renumérotation passe par des valeurs de garage.
func TestApplyRenumber_CiblesQuiSeChevauchent(t *testing.T) {
	conn := newEventDB(t)
	f := &ParsedFile{Inscriptions: []ParsedInscription{
		{Dossard: 1, Nom: "A", Prenom: "A", CourseCode: "canicourt"},
		{Dossard: 2, Nom: "B", Prenom: "B", CourseCode: "canicourt"},
	}}
	f.Courses = buildCourses(f.Inscriptions)
	if _, err := conn.Exec(`UPDATE business_rules SET value='1' WHERE key='temp_dossard_start'`); err != nil {
		t.Fatal(err)
	}
	for i := range f.Inscriptions {
		f.Inscriptions[i].Dossard = 0
	}
	if _, err := AssignTempDossards(conn, "ev", f); err != nil {
		t.Fatalf("assign: %v", err)
	}
	if _, err := Merge(conn, "ev", f); err != nil {
		t.Fatalf("merge: %v", err)
	}
	a, b := f.Inscriptions[0].Dossard, f.Inscriptions[1].Dossard

	// Échange croisé : a → b et b → a.
	pairs := []RenumberPair{{From: a, To: b}, {From: b, To: a}}
	if _, err := ApplyRenumber(conn, "ev", pairs); err != nil {
		t.Fatalf("apply: %v", err)
	}
	var nom string
	if err := conn.QueryRow(`SELECT nom FROM inscriptions WHERE event_id='ev' AND dossard=?`, b).Scan(&nom); err != nil {
		t.Fatal(err)
	}
	if nom != "A" {
		t.Errorf("dossard %d porté par %q, attendu A", b, nom)
	}
}

func TestApplyRenumber_RefuseUnDossardNonProvisoire(t *testing.T) {
	conn := newEventDB(t)
	definitif := &ParsedFile{Inscriptions: []ParsedInscription{
		{Dossard: 5, Nom: "Réel", Prenom: "Un", CourseCode: "canicourt"},
	}}
	definitif.Courses = buildCourses(definitif.Inscriptions)
	if _, err := Merge(conn, "ev", definitif); err != nil {
		t.Fatalf("merge: %v", err)
	}
	if _, err := ApplyRenumber(conn, "ev", []RenumberPair{{From: 5, To: 9}}); err == nil {
		t.Fatal("un dossard définitif ne devrait pas être renumérotable")
	}
	var n int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM inscriptions WHERE event_id='ev' AND dossard=5`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("l'inscription a été modifiée malgré le refus")
	}
}

func TestRemapItemKey(t *testing.T) {
	mapping := map[int]int{9001: 42, 9002: 7}
	cases := []struct {
		in      string
		want    string
		changed bool
	}{
		{"9001", "42", true},
		{"9003", "9003", false},
		{"9001-9002", "42-7", true},
		{"9001-9500", "42-9500", true},
		{"12|9001", "12|42", true},
		{"12|8000", "12|8000", false},
		{"756098100771592", "756098100771592", false},           // puce
		{"dupont|marie|C001234", "dupont|marie|C001234", false}, // récidivistes
		{"dupont|marie", "dupont|marie", false},
		{"", "", false},
	}
	for _, c := range cases {
		got, changed := RemapItemKey(c.in, mapping)
		if got != c.want || changed != c.changed {
			t.Errorf("RemapItemKey(%q) = (%q, %v), want (%q, %v)", c.in, got, changed, c.want, c.changed)
		}
	}
}

// La clé de multi_race_person est triée comme des chaînes par le contrôle :
// la réécriture doit produire exactement la même chaîne.
func TestRemapItemKey_TriIdentiqueAuControle(t *testing.T) {
	got, changed := RemapItemKey("9001-9002", map[int]int{9001: 100, 9002: 20})
	if !changed || got != "100-20" {
		t.Errorf("got %q (changed=%v), want \"100-20\"", got, changed)
	}
}

func itoa(n int) string { return fmt.Sprintf("%d", n) }

func sortedPair(a, b string) string {
	if a <= b {
		return a + "-" + b
	}
	return b + "-" + a
}
