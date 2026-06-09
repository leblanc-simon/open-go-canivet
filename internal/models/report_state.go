package models

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

type ReportItemState struct {
	ID        int64     `json:"id"`
	EventID   string    `json:"event_id"`
	CheckType string    `json:"check_type"`
	ItemKey   string    `json:"item_key"`
	Checked   bool      `json:"checked"`
	Comment   string    `json:"comment,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
	UpdatedBy string    `json:"updated_by,omitempty"`
}

type ReportStateStore struct{ db *sql.DB }

func NewReportStateStore(db *sql.DB) *ReportStateStore { return &ReportStateStore{db: db} }

var ErrReportStateInvalid = errors.New("check_type et item_key requis")

func (s *ReportStateStore) ListByEvent(eventID string) ([]ReportItemState, error) {
	rows, err := s.db.Query(
		`SELECT id, event_id, check_type, item_key, checked, COALESCE(comment,''), updated_at, COALESCE(updated_by,'')
		   FROM report_item_states WHERE event_id = ?`, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ReportItemState{}
	for rows.Next() {
		var st ReportItemState
		var checked int
		if err := rows.Scan(&st.ID, &st.EventID, &st.CheckType, &st.ItemKey, &checked, &st.Comment, &st.UpdatedAt, &st.UpdatedBy); err != nil {
			return nil, err
		}
		st.Checked = checked != 0
		out = append(out, st)
	}
	return out, rows.Err()
}

// Upsert crée ou met à jour l'état. Si `checked=false` et `comment=""`, la ligne
// est supprimée (retour à l'état par défaut).
func (s *ReportStateStore) Upsert(eventID, checkType, itemKey string, checked bool, comment string) (*ReportItemState, error) {
	checkType = strings.TrimSpace(checkType)
	itemKey = strings.TrimSpace(itemKey)
	if checkType == "" || itemKey == "" {
		return nil, ErrReportStateInvalid
	}
	comment = strings.TrimSpace(comment)

	if !checked && comment == "" {
		if _, err := s.db.Exec(
			`DELETE FROM report_item_states WHERE event_id = ? AND check_type = ? AND item_key = ?`,
			eventID, checkType, itemKey); err != nil {
			return nil, err
		}
		return &ReportItemState{
			EventID:   eventID,
			CheckType: checkType,
			ItemKey:   itemKey,
			Checked:   false,
			Comment:   "",
			UpdatedAt: time.Now().UTC(),
		}, nil
	}

	ch := 0
	if checked {
		ch = 1
	}
	_, err := s.db.Exec(
		`INSERT INTO report_item_states (event_id, check_type, item_key, checked, comment, updated_at)
		 VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
		 ON CONFLICT(event_id, check_type, item_key) DO UPDATE SET
		   checked = excluded.checked,
		   comment = excluded.comment,
		   updated_at = CURRENT_TIMESTAMP`,
		eventID, checkType, itemKey, ch, nullIfEmpty(comment))
	if err != nil {
		return nil, err
	}

	row := s.db.QueryRow(
		`SELECT id, event_id, check_type, item_key, checked, COALESCE(comment,''), updated_at, COALESCE(updated_by,'')
		   FROM report_item_states WHERE event_id = ? AND check_type = ? AND item_key = ?`,
		eventID, checkType, itemKey)
	var st ReportItemState
	var checkedInt int
	if err := row.Scan(&st.ID, &st.EventID, &st.CheckType, &st.ItemKey, &checkedInt, &st.Comment, &st.UpdatedAt, &st.UpdatedBy); err != nil {
		return nil, err
	}
	st.Checked = checkedInt != 0
	return &st, nil
}
