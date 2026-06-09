package models_test

import (
	"testing"
	"time"

	"github.com/sleblanc/open-go-canivet/internal/db"
	"github.com/sleblanc/open-go-canivet/internal/models"
)

func TestConsignationStore_PurgeExpired(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	if _, err := conn.Exec(`INSERT INTO events (id, public_token, name, event_date) VALUES ('ev1', 'tok1', 'Test', '2026-04-19')`); err != nil {
		t.Fatalf("seed event: %v", err)
	}

	store := models.NewConsignationStore(conn)
	// Helper : insert direct en DB pour contrôler date_fait exactement.
	insert := func(sev, dateFait, nature string) {
		t.Helper()
		_, err := conn.Exec(
			`INSERT INTO consignation_register (nom, prenom, severite, nature, date_fait, event_id_origin)
			 VALUES (?, ?, ?, ?, ?, ?)`,
			"X", "Y", sev, nature, dateFait, "ev1",
		)
		if err != nil {
			t.Fatalf("insert: %v", err)
		}
	}
	old := time.Now().AddDate(-3, 0, 0).Format("2006-01-02")    // 3 ans
	recent := time.Now().AddDate(0, -6, 0).Format("2006-01-02") // 6 mois

	insert("rappel", old, "rappel ancien")          // 36 mois > 12 → purge
	insert("rappel", recent, "rappel récent")       // 6 mois < 12 → garde
	insert("avertissement", old, "avert ancien")    // 36 mois > 24 → purge
	insert("avertissement", recent, "avert récent") // garde
	insert("dsq", old, "dsq ancien")                // 36 mois ≥ 36 mois → garde (limite stricte <)
	insert("incivilite", old, "inciv ancien")       // 36 mois ≥ 36 → garde
	insert("rappel", "", "rappel sans date")        // pas de date → garde

	retention := map[string]int{
		"rappel":         12,
		"avertissement":  24,
		"dsq":            36,
		"incivilite":     36,
		"violence":       36,
		"refus_controle": 36,
	}
	out, err := store.PurgeExpired(retention)
	if err != nil {
		t.Fatalf("PurgeExpired: %v", err)
	}
	if got := out["rappel"]; got != 1 {
		t.Errorf("rappel purgés = %d, want 1", got)
	}
	if got := out["avertissement"]; got != 1 {
		t.Errorf("avertissement purgés = %d, want 1", got)
	}
	if _, present := out["dsq"]; present {
		t.Errorf("dsq ne devrait rien purger (36 mois pile = garde)")
	}

	// Compte les restantes pour confirmer.
	var n int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM consignation_register`).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 5 {
		t.Errorf("restantes = %d, want 5 (1 rappel récent + 1 avert récent + dsq + inciv + sans-date)", n)
	}

	// Run idempotent : 2e appel ne purge rien de plus.
	out2, err := store.PurgeExpired(retention)
	if err != nil {
		t.Fatalf("PurgeExpired 2: %v", err)
	}
	if len(out2) != 0 {
		t.Errorf("2e purge non-idempotente : %+v", out2)
	}
}

func TestConsignationStore_PurgeExpired_EmptyRetentionIsNoOp(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()
	if _, err := conn.Exec(`INSERT INTO events (id, public_token, name, event_date) VALUES ('ev1', 'tok1', 'Test', '2026-04-19')`); err != nil {
		t.Fatalf("seed event: %v", err)
	}
	if _, err := conn.Exec(`INSERT INTO consignation_register (nom, prenom, severite, nature, date_fait, event_id_origin)
		VALUES ('X', 'Y', 'rappel', 'old', '2000-01-01', 'ev1')`); err != nil {
		t.Fatalf("seed: %v", err)
	}
	store := models.NewConsignationStore(conn)
	out, err := store.PurgeExpired(nil)
	if err != nil {
		t.Fatalf("PurgeExpired nil: %v", err)
	}
	if len(out) != 0 {
		t.Errorf("retention vide doit être no-op : %+v", out)
	}
	// Sécurité : sévérité absente de la map = pas de purge.
	out, err = store.PurgeExpired(map[string]int{"avertissement": 1})
	if err != nil {
		t.Fatalf("PurgeExpired filtré: %v", err)
	}
	if _, has := out["rappel"]; has {
		t.Errorf("sévérité non listée ne doit pas être purgée : %+v", out)
	}
}

func TestBitingDogStore_PurgeExpired(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()
	if _, err := conn.Exec(`INSERT INTO events (id, public_token, name, event_date) VALUES ('ev1', 'tok1', 'Test', '2026-04-19')`); err != nil {
		t.Fatalf("seed event: %v", err)
	}

	old := time.Now().AddDate(-6, 0, 0).Format("2006-01-02")    // 6 ans
	recent := time.Now().AddDate(-1, 0, 0).Format("2006-01-02") // 1 an

	for i, dc := range []string{old, recent, ""} {
		puce := []byte("250000000000000")
		puce[14] = byte('0' + i)
		_, err := conn.Exec(`INSERT INTO biting_dogs (chien_puce, date_constat, event_id_origin) VALUES (?, ?, ?)`,
			string(puce), dc, "ev1")
		if err != nil {
			t.Fatalf("seed %d: %v", i, err)
		}
	}

	store := models.NewBitingDogStore(conn)
	n, err := store.PurgeExpired(60) // 60 mois → 6 ans > 60 mois → purge ; 1 an < 60 → garde
	if err != nil {
		t.Fatalf("PurgeExpired: %v", err)
	}
	if n != 1 {
		t.Errorf("purgés = %d, want 1", n)
	}

	// months ≤ 0 → no-op.
	n2, err := store.PurgeExpired(0)
	if err != nil {
		t.Fatalf("PurgeExpired 0: %v", err)
	}
	if n2 != 0 {
		t.Errorf("months=0 doit être no-op, got %d", n2)
	}
}

func TestBusinessRuleStore_GetInts(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	store := models.NewBusinessRuleStore(conn)
	// La migration 002 + 010 a déjà semé les valeurs ; on lit celles de la 010.
	got, err := store.GetInts(
		"consignation_retention_rappel_months",
		"biting_dogs_retention_months",
		"clef_qui_nexiste_pas",
	)
	if err != nil {
		t.Fatalf("GetInts: %v", err)
	}
	if got["consignation_retention_rappel_months"] != 12 {
		t.Errorf("rappel = %d, want 12", got["consignation_retention_rappel_months"])
	}
	if got["biting_dogs_retention_months"] != 60 {
		t.Errorf("biting = %d, want 60", got["biting_dogs_retention_months"])
	}
	if _, has := got["clef_qui_nexiste_pas"]; has {
		t.Errorf("clé inexistante ne doit pas apparaître")
	}

	// Une value non numérique est silencieusement omise.
	if _, err := conn.Exec(`INSERT INTO business_rules (key, value) VALUES ('not_an_int', 'abc')`); err != nil {
		t.Fatalf("seed bogus: %v", err)
	}
	got, err = store.GetInts("not_an_int")
	if err != nil {
		t.Fatalf("GetInts not_an_int: %v", err)
	}
	if _, has := got["not_an_int"]; has {
		t.Errorf("valeur non numérique doit être ignorée")
	}
}
