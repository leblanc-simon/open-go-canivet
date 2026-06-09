package models

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Event struct {
	ID            string    `json:"id"`
	PublicToken   string    `json:"public_token"`
	Name          string    `json:"name"`
	EditionNumber *int      `json:"edition_number,omitempty"`
	EventDate     string    `json:"event_date"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type EventInput struct {
	Name          string
	EditionNumber *int
	EventDate     string
}

var ErrEventNotFound = errors.New("event not found")

type EventStore struct {
	db *sql.DB
}

func NewEventStore(db *sql.DB) *EventStore {
	return &EventStore{db: db}
}

func (s *EventStore) Create(in EventInput) (*Event, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, errors.New("name is required")
	}
	date := strings.TrimSpace(in.EventDate)
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return nil, errors.New("event_date must be YYYY-MM-DD")
	}

	ev := &Event{
		ID:            uuid.NewString(),
		PublicToken:   uuid.NewString(),
		Name:          name,
		EditionNumber: in.EditionNumber,
		EventDate:     date,
	}

	var editionNumber any
	if ev.EditionNumber != nil {
		editionNumber = *ev.EditionNumber
	}

	_, err := s.db.Exec(
		`INSERT INTO events (id, public_token, name, edition_number, event_date) VALUES (?, ?, ?, ?, ?)`,
		ev.ID, ev.PublicToken, ev.Name, editionNumber, ev.EventDate,
	)
	if err != nil {
		return nil, err
	}
	return s.Get(ev.ID)
}

func (s *EventStore) List() ([]Event, error) {
	rows, err := s.db.Query(`SELECT id, public_token, name, edition_number, event_date, created_at, updated_at FROM events ORDER BY event_date DESC, created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := make([]Event, 0)
	for rows.Next() {
		ev, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		events = append(events, *ev)
	}
	return events, rows.Err()
}

func (s *EventStore) Get(id string) (*Event, error) {
	row := s.db.QueryRow(`SELECT id, public_token, name, edition_number, event_date, created_at, updated_at FROM events WHERE id = ?`, id)
	ev, err := scanEvent(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrEventNotFound
	}
	return ev, err
}

func (s *EventStore) GetByPublicToken(token string) (*Event, error) {
	row := s.db.QueryRow(`SELECT id, public_token, name, edition_number, event_date, created_at, updated_at FROM events WHERE public_token = ?`, token)
	ev, err := scanEvent(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrEventNotFound
	}
	return ev, err
}

func (s *EventStore) Delete(id string) error {
	res, err := s.db.Exec(`DELETE FROM events WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrEventNotFound
	}
	return nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanEvent(s scanner) (*Event, error) {
	var ev Event
	var edition sql.NullInt64
	if err := s.Scan(&ev.ID, &ev.PublicToken, &ev.Name, &edition, &ev.EventDate, &ev.CreatedAt, &ev.UpdatedAt); err != nil {
		return nil, err
	}
	if edition.Valid {
		n := int(edition.Int64)
		ev.EditionNumber = &n
	}
	return &ev, nil
}
