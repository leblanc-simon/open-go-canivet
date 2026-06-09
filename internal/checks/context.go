package checks

import (
	"database/sql"
	"fmt"
	"strconv"
	"time"

	"github.com/sleblanc/open-go-canivet/internal/models"
)

// CategorizedBreed — un pattern de race catégorisée chargé depuis categorized_breeds.
type CategorizedBreed struct {
	Pattern            string
	Category           string
	CategorizationText string
}

// Context — données regroupées pour l'exécution des checks. Construit une fois,
// lu en lecture seule par chacun des checks.
type Context struct {
	Event          *models.Event
	EventDate      time.Time
	Inscriptions   []models.Inscription
	Races          []models.RaceSchedule
	RaceByCode     map[string]models.RaceSchedule
	Rules          BusinessRules
	RawRules       map[string]string
	Breeds         []CategorizedBreed
	Licensees      []models.KnownLicensee
	BitingDogs     []models.BitingDog
	Consignation   []models.ConsignationEntry
	Youth          []models.YouthCategory
	YouthByCode    map[string]models.YouthCategory
	Overrides      []models.AccompagnateurOverride
	OverrideByDoss map[int]models.AccompagnateurOverride
}

type BusinessRules struct {
	DogMinAgeYears    int
	DogMinAgeMonths   int
	DogRestMinutes    int
	PersonRestMinutes int
	PuceFormatRegex   string
	FFSLCLoisirPrefix string
}

// LoadContext lit la DB et assemble un Context pour un événement donné.
func LoadContext(db *sql.DB, event *models.Event) (*Context, error) {
	eventDate, err := time.Parse("2006-01-02", event.EventDate[:10])
	if err != nil {
		return nil, fmt.Errorf("event_date invalide %q: %w", event.EventDate, err)
	}

	inscriptions, err := models.NewInscriptionStore(db).ListByEvent(event.ID, false)
	if err != nil {
		return nil, fmt.Errorf("inscriptions: %w", err)
	}

	races, err := models.NewRaceScheduleStore(db).ListByEvent(event.ID)
	if err != nil {
		return nil, fmt.Errorf("races: %w", err)
	}
	raceByCode := make(map[string]models.RaceSchedule, len(races))
	for _, r := range races {
		raceByCode[r.RaceCode] = r
	}

	raw, err := loadBusinessRules(db)
	if err != nil {
		return nil, fmt.Errorf("business_rules: %w", err)
	}
	rules := BusinessRules{
		DogMinAgeYears:    atoiDefault(raw["dog_min_age_years"], 10),
		DogMinAgeMonths:   atoiDefault(raw["dog_min_age_months"], 18),
		DogRestMinutes:    atoiDefault(raw["dog_rest_minutes"], 30),
		PersonRestMinutes: atoiDefault(raw["person_rest_minutes"], 60),
		PuceFormatRegex:   defaultStr(raw["puce_format_regex"], `^\d{15}$`),
		FFSLCLoisirPrefix: defaultStr(raw["ffslc_loisir_prefix"], "L"),
	}

	breeds, err := loadBreeds(db)
	if err != nil {
		return nil, fmt.Errorf("categorized_breeds: %w", err)
	}

	licensees, err := models.NewLicenseeStore(db).ListAll()
	if err != nil {
		return nil, fmt.Errorf("known_licensees: %w", err)
	}
	biting, err := models.NewBitingDogStore(db).List()
	if err != nil {
		return nil, fmt.Errorf("biting_dogs: %w", err)
	}
	consignation, err := models.NewConsignationStore(db).List()
	if err != nil {
		return nil, fmt.Errorf("consignation_register: %w", err)
	}
	youth, err := models.NewYouthStore(db).List()
	if err != nil {
		return nil, fmt.Errorf("youth_categories: %w", err)
	}
	youthByCode := make(map[string]models.YouthCategory, len(youth))
	for _, y := range youth {
		youthByCode[y.Code] = y
	}
	overrides, err := models.NewOverrideStore(db).ListByEvent(event.ID)
	if err != nil {
		return nil, fmt.Errorf("accompagnateur_overrides: %w", err)
	}
	overrideByDoss := make(map[int]models.AccompagnateurOverride, len(overrides))
	for _, o := range overrides {
		overrideByDoss[o.Dossard] = o
	}

	return &Context{
		Event:          event,
		EventDate:      eventDate,
		Inscriptions:   inscriptions,
		Races:          races,
		RaceByCode:     raceByCode,
		Rules:          rules,
		RawRules:       raw,
		Breeds:         breeds,
		Licensees:      licensees,
		BitingDogs:     biting,
		Consignation:   consignation,
		Youth:          youth,
		YouthByCode:    youthByCode,
		Overrides:      overrides,
		OverrideByDoss: overrideByDoss,
	}, nil
}

func loadBusinessRules(db *sql.DB) (map[string]string, error) {
	rows, err := db.Query(`SELECT key, value FROM business_rules`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		m[k] = v
	}
	return m, rows.Err()
}

func loadBreeds(db *sql.DB) ([]CategorizedBreed, error) {
	rows, err := db.Query(`SELECT breed_pattern, category, COALESCE(categorization_text,'') FROM categorized_breeds`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CategorizedBreed{}
	for rows.Next() {
		var b CategorizedBreed
		if err := rows.Scan(&b.Pattern, &b.Category, &b.CategorizationText); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func atoiDefault(s string, def int) int {
	if v, err := strconv.Atoi(s); err == nil {
		return v
	}
	return def
}

func defaultStr(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
