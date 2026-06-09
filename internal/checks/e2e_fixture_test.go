package checks

import (
	"os"
	"testing"

	"github.com/sleblanc/open-go-canivet/internal/db"
	"github.com/sleblanc/open-go-canivet/internal/models"
	"github.com/sleblanc/open-go-canivet/internal/xlsxparser"
)

const fixtureXLS = "../../testdata/canicross-darleux.xls"

// TestE2E_RealFixture importe la fixture et exécute le runner complet sur des
// données réelles. Vérifie le nombre de sections produites par le pipeline.
func TestE2E_RealFixture(t *testing.T) {
	data, err := os.ReadFile(fixtureXLS)
	if err != nil {
		if os.IsNotExist(err) {
			t.Skip("fixture absente")
		}
		t.Fatalf("read: %v", err)
	}

	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	if _, err := conn.Exec(`INSERT INTO events (id, public_token, name, event_date) VALUES ('ev', 'tok', 'Arleux', '2026-04-19')`); err != nil {
		t.Fatalf("seed event: %v", err)
	}
	parsed, err := xlsxparser.Parse(data)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if _, err := xlsxparser.Merge(conn, "ev", parsed); err != nil {
		t.Fatalf("merge: %v", err)
	}

	ev, err := models.NewEventStore(conn).Get("ev")
	if err != nil {
		t.Fatalf("get event: %v", err)
	}
	runner := NewRunner(conn)
	report, err := runner.RunForEvent(ev)
	if err != nil {
		t.Fatalf("RunForEvent: %v", err)
	}

	// Structure attendue : 16 sections après ajout de young_dogs (Lot 2),
	// double_long_course + cadet_watch (Lot 3) et minime_accompagnateur (Lot 4).
	if got := len(report.Sections); got != 16 {
		t.Errorf("sections: got %d, want 16", got)
	}

	// Chaque section doit avoir un CheckType et un titre non vides.
	for _, s := range report.Sections {
		if s.CheckType == "" {
			t.Errorf("section without CheckType: %+v", s)
		}
		if s.Title == "" {
			t.Errorf("section %s sans titre", s.CheckType)
		}
	}

	// Statistiques logguées : utile pour observer le comportement global.
	for _, s := range report.Sections {
		t.Logf("  [%s] %s — %d ligne(s), severity=%s", s.CheckType, s.Title, s.Count(), s.Severity)
		for _, sub := range s.Subsections {
			t.Logf("    └ [%s] %d ligne(s)", sub.Title, len(sub.Rows))
		}
	}
}
