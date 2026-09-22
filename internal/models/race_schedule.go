package models

import (
	"database/sql"
	"errors"
	"strings"
)

type RaceSchedule struct {
	ID            int64   `json:"id"`
	EventID       string  `json:"event_id"`
	RaceCode      string  `json:"race_code"`
	RaceLabel     string  `json:"race_label"`
	RaceLabelFull string  `json:"race_label_full"`
	StartTime     *string `json:"start_time,omitempty"`
	Position      int     `json:"position"`
	IsLongCourse  bool    `json:"is_long_course"`
	CadetWatch    bool    `json:"cadet_watch"`
}

var ErrRaceNotFound = errors.New("race not found")

type RaceScheduleStore struct {
	db *sql.DB
}

func NewRaceScheduleStore(db *sql.DB) *RaceScheduleStore {
	return &RaceScheduleStore{db: db}
}

func (s *RaceScheduleStore) ListByEvent(eventID string) ([]RaceSchedule, error) {
	rows, err := s.db.Query(
		`SELECT id, event_id, race_code, race_label, race_label_full, start_time, position,
		        is_long_course, cadet_watch
		 FROM race_schedules WHERE event_id = ?
		 ORDER BY CASE WHEN start_time IS NULL THEN 1 ELSE 0 END, start_time ASC, position ASC, race_label ASC`,
		eventID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]RaceSchedule, 0)
	for rows.Next() {
		var r RaceSchedule
		var start sql.NullString
		var long, watch int
		if err := rows.Scan(&r.ID, &r.EventID, &r.RaceCode, &r.RaceLabel, &r.RaceLabelFull, &start, &r.Position, &long, &watch); err != nil {
			return nil, err
		}
		if start.Valid {
			v := start.String
			r.StartTime = &v
		}
		r.IsLongCourse = long == 1
		r.CadetWatch = watch == 1
		result = append(result, r)
	}
	return result, rows.Err()
}

// SetLongCourse bascule le flag « longue course » d'une course.
func (s *RaceScheduleStore) SetLongCourse(eventID, raceCode string, v bool) error {
	val := 0
	if v {
		val = 1
	}
	res, err := s.db.Exec(
		`UPDATE race_schedules SET is_long_course = ? WHERE event_id = ? AND race_code = ?`,
		val, eventID, raceCode,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrRaceNotFound
	}
	return nil
}

// SetCadetWatch bascule le flag « surveillance cadet » d'une course.
func (s *RaceScheduleStore) SetCadetWatch(eventID, raceCode string, v bool) error {
	val := 0
	if v {
		val = 1
	}
	res, err := s.db.Exec(
		`UPDATE race_schedules SET cadet_watch = ? WHERE event_id = ? AND race_code = ?`,
		val, eventID, raceCode,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrRaceNotFound
	}
	return nil
}

// SetStartTime modifie l'horaire d'une course. Un start_time vide met NULL.
// Renvoie ErrRaceNotFound si le couple (event_id, race_code) n'existe pas.
func (s *RaceScheduleStore) SetStartTime(eventID, raceCode, startTime string) error {
	startTime = strings.TrimSpace(startTime)
	var value any
	if startTime == "" {
		value = nil
	} else {
		if !IsValidHHMM(startTime) {
			return errors.New("start_time doit être au format HH:MM")
		}
		value = startTime
	}
	res, err := s.db.Exec(
		`UPDATE race_schedules SET start_time = ? WHERE event_id = ? AND race_code = ?`,
		value, eventID, raceCode,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrRaceNotFound
	}
	return nil
}

// IsValidHHMM valide une heure "HH:MM" sur 24 h.
func IsValidHHMM(s string) bool {
	if len(s) != 5 || s[2] != ':' {
		return false
	}
	h1, h2 := s[0]-'0', s[1]-'0'
	m1, m2 := s[3]-'0', s[4]-'0'
	if h1 > 9 || h2 > 9 || m1 > 9 || m2 > 9 {
		return false
	}
	h := int(h1)*10 + int(h2)
	m := int(m1)*10 + int(m2)
	return h >= 0 && h < 24 && m >= 0 && m < 60
}
