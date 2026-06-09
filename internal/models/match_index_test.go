package models_test

import (
	"testing"

	"github.com/sleblanc/open-go-canivet/internal/db"
	"github.com/sleblanc/open-go-canivet/internal/models"
)

func TestMatchIndex_Lookup(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	if _, err := conn.Exec(`INSERT INTO events (id, public_token, name, event_date) VALUES ('ev1', 'tok1', 'Test', '2026-04-19')`); err != nil {
		t.Fatalf("seed events: %v", err)
	}
	stmt := `INSERT INTO inscriptions
		(event_id, dossard, nom, prenom, licence, chien_puce_normalisee)
		VALUES (?, ?, ?, ?, ?, ?)`
	if _, err := conn.Exec(stmt, "ev1", 1, "DURAND", "Sophie", "C12345", "250268501738209"); err != nil {
		t.Fatalf("seed inscriptions 1: %v", err)
	}
	if _, err := conn.Exec(stmt, "ev1", 2, "Lefranc", "Sandrine", "", "111111111111111"); err != nil {
		t.Fatalf("seed inscriptions 2: %v", err)
	}
	// Inscription removed = exclue de l'index.
	if _, err := conn.Exec(`INSERT INTO inscriptions
		(event_id, dossard, nom, prenom, licence, is_removed)
		VALUES ('ev1', 99, 'GHOST', 'Past', 'X9999', 1)`); err != nil {
		t.Fatalf("seed inscriptions removed: %v", err)
	}

	store := models.NewInscriptionStore(conn)
	idx, err := store.BuildMatchIndex()
	if err != nil {
		t.Fatalf("BuildMatchIndex: %v", err)
	}
	licCount, nameCount, puceCount := idx.Sizes()
	if licCount != 1 || nameCount != 2 || puceCount != 2 {
		t.Errorf("Sizes = %d/%d/%d, want 1/2/2", licCount, nameCount, puceCount)
	}

	t.Run("match par licence", func(t *testing.T) {
		ref, ok := idx.Lookup("c12345", "?", "?", "")
		if !ok || ref.EventID != "ev1" {
			t.Errorf("lookup licence : ok=%v ref=%+v", ok, ref)
		}
	})

	t.Run("match par nom prenom insensible casse/accents", func(t *testing.T) {
		ref, ok := idx.Lookup("", "lefranc", "sândrine", "")
		if !ok || ref.EventID != "ev1" {
			t.Errorf("lookup name : ok=%v ref=%+v", ok, ref)
		}
	})

	t.Run("match par puce chien", func(t *testing.T) {
		ref, ok := idx.Lookup("", "?", "?", "250268501738209")
		if !ok {
			t.Errorf("lookup puce : ok=%v ref=%+v", ok, ref)
		}
	})

	t.Run("non licencié n'est pas un identifiant", func(t *testing.T) {
		_, ok := idx.Lookup("Non licencié", "?", "?", "")
		if ok {
			t.Error("Non licencié ne doit pas servir de clé de match")
		}
	})

	t.Run("inscription removed exclue", func(t *testing.T) {
		_, ok := idx.Lookup("X9999", "GHOST", "Past", "")
		if ok {
			t.Error("ligne is_removed=1 ne doit pas figurer dans l'index")
		}
	})

	t.Run("no match", func(t *testing.T) {
		_, ok := idx.Lookup("ZZ", "Inconnu", "Personne", "999999999999999")
		if ok {
			t.Error("aucune correspondance attendue")
		}
	})
}
