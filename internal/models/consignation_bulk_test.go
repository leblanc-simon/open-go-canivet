package models_test

import (
	"testing"

	"github.com/sleblanc/open-go-canivet/internal/db"
	"github.com/sleblanc/open-go-canivet/internal/models"
)

func TestConsignationStore_BulkImport_RGPDGuard(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	if _, err := conn.Exec(`INSERT INTO events (id, public_token, name, event_date) VALUES ('ev1', 'tok1', 'Test', '2026-04-19')`); err != nil {
		t.Fatalf("seed: %v", err)
	}

	store := models.NewConsignationStore(conn)

	rows := []models.ConsignationInput{
		// Valide
		{Nom: "DURAND", Prenom: "Sophie", Licence: "C12345", DateFait: "2024-01-01",
			Severite: "rappel", Nature: "Chien perturbateur", EventIDOrigin: "ev1"},
		// Refusée : pas de event_id_origin (garde-fou RGPD)
		{Nom: "MARTIN", Prenom: "Paul", Severite: "rappel", Nature: "test"},
		// Refusée : sévérité invalide
		{Nom: "MARTIN", Prenom: "Paul", Severite: "n_importe_quoi", Nature: "test", EventIDOrigin: "ev1"},
		// Refusée : nature vide
		{Nom: "MARTIN", Prenom: "Paul", Severite: "rappel", Nature: "", EventIDOrigin: "ev1"},
		// Doublon en mémoire de la 1re ligne (même clé)
		{Nom: "DURAND", Prenom: "Sophie", Licence: "C12345", DateFait: "2024-01-01",
			Severite: "rappel", Nature: "Chien perturbateur", EventIDOrigin: "ev1"},
	}

	res, err := store.BulkImport(rows)
	if err != nil {
		t.Fatalf("BulkImport: %v", err)
	}
	if res.Inserted != 1 {
		t.Errorf("Inserted=%d, want 1", res.Inserted)
	}
	if res.SkippedNoMatch != 1 {
		t.Errorf("SkippedNoMatch=%d, want 1", res.SkippedNoMatch)
	}
	if res.SkippedInvalid != 2 {
		t.Errorf("SkippedInvalid=%d, want 2", res.SkippedInvalid)
	}
	if res.Duplicates != 1 {
		t.Errorf("Duplicates=%d, want 1", res.Duplicates)
	}

	// Second run : la même ligne valide est désormais un doublon SQL.
	res2, err := store.BulkImport(rows[:1])
	if err != nil {
		t.Fatalf("BulkImport 2: %v", err)
	}
	if res2.Inserted != 0 || res2.Duplicates != 1 {
		t.Errorf("re-import : Inserted=%d Duplicates=%d, want 0/1", res2.Inserted, res2.Duplicates)
	}
}

func TestBitingDogStore_BulkImport_RGPDGuard(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	if _, err := conn.Exec(`INSERT INTO events (id, public_token, name, event_date) VALUES ('ev1', 'tok1', 'Test', '2026-04-19')`); err != nil {
		t.Fatalf("seed: %v", err)
	}

	store := models.NewBitingDogStore(conn)

	rows := []models.BitingDogInput{
		{ChienPuce: "250268501738209", ChienNom: "Pulco", ProprietaireNom: "DURAND",
			ProprietairePrenom: "Sophie", Penalite: "Avertissement", EventIDOrigin: "ev1"},
		// Garde-fou : pas de event_id_origin
		{ChienPuce: "111111111111111", ChienNom: "Orphelin", EventIDOrigin: ""},
		// Doublon UNIQUE puce
		{ChienPuce: "250268501738209", ChienNom: "Pulco-bis", ProprietaireNom: "X",
			EventIDOrigin: "ev1"},
		// Puce vide → invalide
		{ChienPuce: "", ProprietaireNom: "X", EventIDOrigin: "ev1"},
	}

	res, err := store.BulkImport(rows)
	if err != nil {
		t.Fatalf("BulkImport: %v", err)
	}
	if res.Inserted != 1 {
		t.Errorf("Inserted=%d, want 1", res.Inserted)
	}
	if res.SkippedNoMatch != 1 {
		t.Errorf("SkippedNoMatch=%d, want 1", res.SkippedNoMatch)
	}
	if res.Duplicates != 1 {
		t.Errorf("Duplicates=%d, want 1", res.Duplicates)
	}
	if res.SkippedInvalid != 1 {
		t.Errorf("SkippedInvalid=%d, want 1", res.SkippedInvalid)
	}

	// Vérifie que la ligne valide est bien là avec les bons champs.
	list, err := store.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("List size = %d, want 1", len(list))
	}
	got := list[0]
	if got.ChienPuce != "250268501738209" || got.ProprietaireNom != "DURAND" ||
		got.ProprietairePrenom != "Sophie" || got.EventIDOrigin != "ev1" {
		t.Errorf("entry inattendue : %+v", got)
	}
}
