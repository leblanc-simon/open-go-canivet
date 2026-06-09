package models_test

import (
	"testing"

	"github.com/sleblanc/open-go-canivet/internal/db"
	"github.com/sleblanc/open-go-canivet/internal/models"
)

func TestSearchByPerson_AggregatesAllSources(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	seed := func(q string, args ...any) {
		t.Helper()
		if _, err := conn.Exec(q, args...); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	seed(`INSERT INTO events (id, public_token, name, event_date) VALUES ('ev1', 'tok1', 'Test', '2026-04-19')`)
	seed(`INSERT INTO events (id, public_token, name, event_date) VALUES ('ev2', 'tok2', 'Test 2', '2025-10-12')`)

	// Sujet : LEFRANC Sandrine, licence C234605013 — apparaît 2× directement.
	seed(`INSERT INTO inscriptions (event_id, dossard, nom, prenom, licence, chien_nom)
	      VALUES ('ev1', 12, 'LEFRANC', 'Sandrine', 'C234605013', 'Pulco')`)
	seed(`INSERT INTO inscriptions (event_id, dossard, nom, prenom, licence)
	      VALUES ('ev2', 47, 'LEFRANC', 'SANDRINE', 'C234605013')`)
	// Accompagnatrice de la benjamin Emma à l'event 1 — substring match.
	seed(`INSERT INTO inscriptions (event_id, dossard, nom, prenom, categorie, accompagnateur)
	      VALUES ('ev1', 101, 'MOREAU', 'Emma', 'CFB', 'Lefranc Sandrine (C234605013)')`)
	// Inscription d'une homonyme qui ne doit PAS matcher par licence
	// mais matche par (nom, prenom).
	seed(`INSERT INTO inscriptions (event_id, dossard, nom, prenom, licence)
	      VALUES ('ev1', 13, 'LEFRANC', 'sandrine', 'AUTRE')`)
	// Hors-sujet : ne doit pas matcher.
	seed(`INSERT INTO inscriptions (event_id, dossard, nom, prenom, licence)
	      VALUES ('ev1', 14, 'DUPONT', 'Sophie', 'C999999')`)

	// Consignation et biting.
	seed(`INSERT INTO consignation_register (nom, prenom, licence, severite, nature, date_fait, event_id_origin)
	      VALUES ('LEFRANC', 'Sandrine', 'C234605013', 'rappel', 'Chien perturbateur', '2024-01-01', 'ev1')`)
	seed(`INSERT INTO consignation_register (nom, prenom, severite, nature, date_fait, event_id_origin)
	      VALUES ('Random', 'Person', 'rappel', 'autre', '2024-01-01', 'ev1')`)
	seed(`INSERT INTO biting_dogs (chien_puce, chien_nom, proprietaire_nom, proprietaire_prenom, proprietaire_licence, date_constat, event_id_origin)
	      VALUES ('250268501738209', 'Pulco', 'LEFRANC', 'Sandrine', 'C234605013', '2024-02-01', 'ev1')`)
	seed(`INSERT INTO biting_dogs (chien_puce, proprietaire_nom, proprietaire_prenom, event_id_origin)
	      VALUES ('111111111111111', 'Other', 'Owner', 'ev1')`)

	ins := models.NewInscriptionStore(conn)
	cons := models.NewConsignationStore(conn)
	biting := models.NewBitingDogStore(conn)

	t.Run("recherche par licence", func(t *testing.T) {
		got, err := ins.SearchByPerson("C234605013", "", "")
		if err != nil {
			t.Fatalf("SearchByPerson licence: %v", err)
		}
		// 2 inscriptions ont cette licence (l'homonyme avec licence "AUTRE" NE matche pas par licence)
		if len(got) != 2 {
			t.Errorf("licence : %d hits, want 2", len(got))
		}
	})

	t.Run("recherche par nom prenom case-insensitive", func(t *testing.T) {
		got, err := ins.SearchByPerson("", "lefranc", "SANDRINE")
		if err != nil {
			t.Fatalf("SearchByPerson nom: %v", err)
		}
		// 3 inscriptions Lefranc Sandrine au total (dont l'homonyme).
		if len(got) != 3 {
			t.Errorf("nom : %d hits, want 3", len(got))
		}
	})

	t.Run("recherche licence + nom union", func(t *testing.T) {
		got, err := ins.SearchByPerson("C234605013", "lefranc", "sandrine")
		if err != nil {
			t.Fatalf("union: %v", err)
		}
		if len(got) != 3 {
			t.Errorf("union : %d hits, want 3 (déduplication SQL via OR)", len(got))
		}
	})

	t.Run("accompagnateur substring", func(t *testing.T) {
		got, err := ins.SearchAsAccompagnateur("Lefranc", "Sandrine")
		if err != nil {
			t.Fatalf("SearchAsAccompagnateur: %v", err)
		}
		if len(got) != 1 || got[0].Dossard != 101 {
			t.Errorf("accompagnateur : got %+v", got)
		}
	})

	t.Run("consignation match licence", func(t *testing.T) {
		got, err := cons.SearchByPerson("C234605013", "", "")
		if err != nil {
			t.Fatalf("cons: %v", err)
		}
		if len(got) != 1 {
			t.Errorf("consignation : %d hits, want 1", len(got))
		}
	})

	t.Run("biting match licence", func(t *testing.T) {
		got, err := biting.SearchByOwner("C234605013", "", "")
		if err != nil {
			t.Fatalf("biting: %v", err)
		}
		if len(got) != 1 || got[0].ChienPuce != "250268501738209" {
			t.Errorf("biting : %+v", got)
		}
	})

	t.Run("entrées vides ne déclenchent pas de full-scan", func(t *testing.T) {
		got, err := ins.SearchByPerson("", "", "")
		if err != nil {
			t.Fatalf("empty: %v", err)
		}
		if len(got) != 0 {
			t.Errorf("aucun input ne doit retourner 0 ligne, got %d", len(got))
		}
		got2, err := cons.SearchByPerson("", "Lefranc", "")
		if err != nil {
			t.Fatalf("partial: %v", err)
		}
		if len(got2) != 0 {
			t.Errorf("nom sans prénom ne doit pas matcher, got %d", len(got2))
		}
	})
}
