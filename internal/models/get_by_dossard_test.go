package models_test

import (
	"database/sql"
	"errors"
	"testing"

	"github.com/sleblanc/open-go-canivet/internal/db"
	"github.com/sleblanc/open-go-canivet/internal/models"
)

func TestInscriptionStore_GetByDossard(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	if _, err := conn.Exec(`INSERT INTO events (id, public_token, name, event_date) VALUES ('ev1', 'tok1', 'Test', '2026-04-19')`); err != nil {
		t.Fatalf("seed event: %v", err)
	}
	if _, err := conn.Exec(`INSERT INTO inscriptions
		(event_id, dossard, nom, prenom, licence, chien_nom, chien_puce_normalisee)
		VALUES ('ev1', 42, 'DURAND', 'Sophie', 'C12345', 'Rex', '250268501738209')`); err != nil {
		t.Fatalf("seed inscription: %v", err)
	}
	// Soft-deleted : doit être invisible.
	if _, err := conn.Exec(`INSERT INTO inscriptions
		(event_id, dossard, nom, prenom, is_removed)
		VALUES ('ev1', 99, 'GHOST', 'Past', 1)`); err != nil {
		t.Fatalf("seed removed: %v", err)
	}

	store := models.NewInscriptionStore(conn)

	t.Run("dossard existant", func(t *testing.T) {
		ins, err := store.GetByDossard("ev1", 42)
		if err != nil {
			t.Fatalf("GetByDossard: %v", err)
		}
		if ins.Nom != "DURAND" || ins.Prenom != "Sophie" || ins.ChienNom != "Rex" ||
			ins.ChienPuceNormalisee != "250268501738209" || ins.Licence != "C12345" {
			t.Errorf("inscription inattendue : %+v", ins)
		}
	})

	t.Run("dossard removed → ErrNoRows", func(t *testing.T) {
		_, err := store.GetByDossard("ev1", 99)
		if !errors.Is(err, sql.ErrNoRows) {
			t.Errorf("want sql.ErrNoRows, got %v", err)
		}
	})

	t.Run("dossard inexistant → ErrNoRows", func(t *testing.T) {
		_, err := store.GetByDossard("ev1", 7777)
		if !errors.Is(err, sql.ErrNoRows) {
			t.Errorf("want sql.ErrNoRows, got %v", err)
		}
	})

	t.Run("event inexistant → ErrNoRows", func(t *testing.T) {
		_, err := store.GetByDossard("ev-inconnu", 42)
		if !errors.Is(err, sql.ErrNoRows) {
			t.Errorf("want sql.ErrNoRows, got %v", err)
		}
	})
}

func TestConsignationStore_Create_PersistsRGPDFields(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	if _, err := conn.Exec(`INSERT INTO events (id, public_token, name, event_date) VALUES ('ev1', 'tok1', 'Test', '2026-04-19')`); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, err := conn.Exec(`INSERT INTO inscriptions
		(event_id, dossard, nom, prenom)
		VALUES ('ev1', 7, 'DURAND', 'Sophie')`); err != nil {
		t.Fatalf("seed inscription: %v", err)
	}
	var insID int64
	if err := conn.QueryRow(`SELECT id FROM inscriptions WHERE event_id='ev1' AND dossard=7`).Scan(&insID); err != nil {
		t.Fatalf("get insID: %v", err)
	}
	// auteur_user_id pointe vers users(id) avec FK — il faut un user réel.
	res, err := conn.Exec(`INSERT INTO users (email, password_hash, role) VALUES ('admin@test.fr', 'x', 'admin')`)
	if err != nil {
		t.Fatalf("seed user: %v", err)
	}
	userID, _ := res.LastInsertId()

	store := models.NewConsignationStore(conn)
	id, err := store.Create(models.ConsignationInput{
		Nom: "DURAND", Prenom: "Sophie", Severite: "rappel", Nature: "Chien perturbateur",
		EventIDOrigin: "ev1", InscriptionIDOrigin: insID, AuteurUserID: userID,
		ChienNom: "Rex", ChienPuceNormalisee: "250268501738209",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if id == 0 {
		t.Fatalf("Create id=0")
	}

	// Vérifie que les liens RGPD ont bien été persistés.
	list, err := store.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("List size = %d, want 1", len(list))
	}
	got := list[0]
	if got.EventIDOrigin != "ev1" || got.InscriptionIDOrigin != insID || got.AuteurUserID != userID {
		t.Errorf("liens RGPD manquants : %+v", got)
	}
	if got.ChienNom != "Rex" || got.ChienPuceNormalisee != "250268501738209" {
		t.Errorf("infos chien manquantes : %+v", got)
	}
}
