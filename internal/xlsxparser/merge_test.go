package xlsxparser

import (
	"testing"

	"github.com/sleblanc/open-go-canivet/internal/db"
)

func TestMerge_InsertUpdateAndSoftDelete(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	if _, err := conn.Exec(`INSERT INTO events (id, public_token, name, event_date) VALUES ('ev1', 'tok1', 'Test', '2026-04-19')`); err != nil {
		t.Fatalf("seed event: %v", err)
	}

	// Import v1 : 2 dossards.
	v1 := &ParsedFile{
		Inscriptions: []ParsedInscription{
			{Dossard: 1, Nom: "Dupont", Prenom: "A", CourseCode: "canicourt", CourseRaw: "Canicross court: Canicourt", CourseLabel: "Canicourt"},
			{Dossard: 2, Nom: "Martin", Prenom: "B", CourseCode: "canivtt", CourseRaw: "CaniVTT: Cani VTT", CourseLabel: "Cani VTT"},
		},
	}
	v1.Courses = buildCourses(v1.Inscriptions)
	res, err := Merge(conn, "ev1", v1)
	if err != nil {
		t.Fatalf("merge v1: %v", err)
	}
	if res.Inserted != 2 || res.Updated != 0 || res.SoftDeleted != 0 || res.CoursesAdded != 2 {
		t.Errorf("v1 result = %+v", res)
	}

	// L'utilisateur saisit un horaire sur une course.
	if _, err := conn.Exec(`UPDATE race_schedules SET start_time='09:00' WHERE event_id='ev1' AND race_code='canicourt'`); err != nil {
		t.Fatalf("set start_time: %v", err)
	}

	// Import v2 : dossard 2 supprimé, dossard 1 modifié (nom), dossard 3 ajouté.
	v2 := &ParsedFile{
		Inscriptions: []ParsedInscription{
			{Dossard: 1, Nom: "Dupont-Modifié", Prenom: "A", CourseCode: "canicourt", CourseRaw: "Canicross court: Canicourt", CourseLabel: "Canicourt"},
			{Dossard: 3, Nom: "Nouveau", Prenom: "C", CourseCode: "canicourt", CourseRaw: "Canicross court: Canicourt", CourseLabel: "Canicourt"},
		},
	}
	v2.Courses = buildCourses(v2.Inscriptions)
	res, err = Merge(conn, "ev1", v2)
	if err != nil {
		t.Fatalf("merge v2: %v", err)
	}
	if res.Inserted != 1 || res.Updated != 1 || res.SoftDeleted != 1 {
		t.Errorf("v2 result = %+v", res)
	}

	// Vérifier : 3 lignes en DB (dont 1 soft-deleted).
	var total, active int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM inscriptions WHERE event_id='ev1'`).Scan(&total); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(`SELECT COUNT(*) FROM inscriptions WHERE event_id='ev1' AND is_removed=0`).Scan(&active); err != nil {
		t.Fatal(err)
	}
	if total != 3 || active != 2 {
		t.Errorf("total=%d active=%d, want 3/2", total, active)
	}

	// Le nom du dossard 1 doit avoir été mis à jour.
	var nom string
	if err := conn.QueryRow(`SELECT nom FROM inscriptions WHERE event_id='ev1' AND dossard=1`).Scan(&nom); err != nil {
		t.Fatal(err)
	}
	if nom != "Dupont-Modifié" {
		t.Errorf("nom = %q", nom)
	}

	// L'horaire saisi doit avoir survécu.
	var startTime *string
	if err := conn.QueryRow(`SELECT start_time FROM race_schedules WHERE event_id='ev1' AND race_code='canicourt'`).Scan(&startTime); err != nil {
		t.Fatal(err)
	}
	if startTime == nil || *startTime != "09:00" {
		t.Errorf("start_time = %v, want '09:00'", startTime)
	}

	// Ré-importer un dossard soft-deleted doit le réactiver.
	v3 := &ParsedFile{
		Inscriptions: []ParsedInscription{
			{Dossard: 1, Nom: "Dupont-Modifié", Prenom: "A", CourseCode: "canicourt", CourseRaw: "Canicross court: Canicourt", CourseLabel: "Canicourt"},
			{Dossard: 2, Nom: "Martin-Retour", Prenom: "B", CourseCode: "canivtt", CourseRaw: "CaniVTT: Cani VTT", CourseLabel: "Cani VTT"},
		},
	}
	v3.Courses = buildCourses(v3.Inscriptions)
	res, err = Merge(conn, "ev1", v3)
	if err != nil {
		t.Fatalf("merge v3: %v", err)
	}
	if res.ReactivatedSoft != 1 {
		t.Errorf("v3 reactivated = %d", res.ReactivatedSoft)
	}
	var removed int
	if err := conn.QueryRow(`SELECT is_removed FROM inscriptions WHERE event_id='ev1' AND dossard=2`).Scan(&removed); err != nil {
		t.Fatal(err)
	}
	if removed != 0 {
		t.Errorf("dossard 2 should be reactivated")
	}
}
