package models_test

import (
	"testing"

	"github.com/sleblanc/open-go-canivet/internal/db"
	"github.com/sleblanc/open-go-canivet/internal/models"
)

func TestReportStateStore_UpsertAndList(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	if _, err := conn.Exec(`INSERT INTO events (id, public_token, name, event_date) VALUES ('ev1', 'tok1', 'Test', '2026-04-19')`); err != nil {
		t.Fatalf("seed: %v", err)
	}

	store := models.NewReportStateStore(conn)

	// Création : checked + commentaire.
	st, err := store.Upsert("ev1", "old_dogs", "42", true, "Vu avec véto")
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
	if !st.Checked || st.Comment != "Vu avec véto" {
		t.Fatalf("bad state: %+v", st)
	}

	// Mise à jour : checked → false, commentaire gardé. Il reste persisté.
	st, err = store.Upsert("ev1", "old_dogs", "42", false, "Revu plus tard")
	if err != nil {
		t.Fatalf("upsert 2: %v", err)
	}
	if st.Checked || st.Comment != "Revu plus tard" {
		t.Fatalf("bad state after update: %+v", st)
	}

	// Reset : checked=false et commentaire vide → ligne supprimée.
	if _, err := store.Upsert("ev1", "old_dogs", "42", false, ""); err != nil {
		t.Fatalf("reset: %v", err)
	}

	// Nouveau item pour vérifier List.
	if _, err := store.Upsert("ev1", "shared_dogs", "999", true, ""); err != nil {
		t.Fatalf("upsert 3: %v", err)
	}

	list, err := store.ListByEvent("ev1")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("expected 1 state, got %d (%+v)", len(list), list)
	}
	if list[0].CheckType != "shared_dogs" || list[0].ItemKey != "999" || !list[0].Checked {
		t.Fatalf("bad surviving state: %+v", list[0])
	}
}

func TestReportStateStore_Isolation(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	for _, ev := range []string{"ev1", "ev2"} {
		if _, err := conn.Exec(`INSERT INTO events (id, public_token, name, event_date) VALUES (?, ?, 'T', '2026-04-19')`, ev, ev+"_tok"); err != nil {
			t.Fatalf("seed %s: %v", ev, err)
		}
	}
	store := models.NewReportStateStore(conn)

	_, _ = store.Upsert("ev1", "old_dogs", "42", true, "A")
	_, _ = store.Upsert("ev2", "old_dogs", "42", true, "B")

	listA, _ := store.ListByEvent("ev1")
	listB, _ := store.ListByEvent("ev2")

	if len(listA) != 1 || listA[0].Comment != "A" {
		t.Fatalf("ev1 leak: %+v", listA)
	}
	if len(listB) != 1 || listB[0].Comment != "B" {
		t.Fatalf("ev2 leak: %+v", listB)
	}
}

func TestReportStateStore_InvalidInput(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()
	store := models.NewReportStateStore(conn)

	if _, err := store.Upsert("ev1", "", "42", true, ""); err == nil {
		t.Fatalf("expected error on empty check_type")
	}
	if _, err := store.Upsert("ev1", "old_dogs", "", true, ""); err == nil {
		t.Fatalf("expected error on empty item_key")
	}
}
