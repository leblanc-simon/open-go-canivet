package models

import (
	"database/sql"
	"errors"
	"time"
)

type Role string

const (
	RoleAdmin Role = "admin"
	RoleJudge Role = "judge"
)

type User struct {
	ID              int64        `json:"id"`
	Email           string       `json:"email"`
	PasswordHash    string       `json:"-"`
	Role            Role         `json:"role"`
	IsActive        bool         `json:"is_active"`
	TOTPSecret      string       `json:"-"`
	TOTPEnabled     bool         `json:"totp_enabled"`
	EmailOTPEnabled bool         `json:"email_otp_enabled"`
	MFASetupDone    bool         `json:"mfa_setup_done"`
	MustChangePwd   bool         `json:"must_change_pwd"`
	CreatedAt       time.Time    `json:"created_at"`
	LastLogin       sql.NullTime `json:"last_login,omitempty"`
}

// HasMethod renvoie true si l'utilisateur a au moins une méthode MFA active.
func (u *User) HasMFAMethod() bool {
	return u.TOTPEnabled || u.EmailOTPEnabled
}

type Session struct {
	Token     string
	UserID    int64
	Purpose   string // "auth" (session normale) ou "setup" (pré-MFA pour bootstrap)
	ExpiresAt time.Time
	UserAgent string
	IP        string
}

type MFAMethod string

const (
	MFAMethodTOTP  MFAMethod = "totp"
	MFAMethodEmail MFAMethod = "email"
)

type MFAChallenge struct {
	Token     string
	UserID    int64
	Method    MFAMethod
	CodeHash  string
	Attempts  int
	ExpiresAt time.Time
	CreatedAt time.Time
}

type AuditEntry struct {
	ID        int64
	UserID    sql.NullInt64
	Action    string
	Target    string
	Details   string
	IP        string
	CreatedAt time.Time
}

var (
	ErrUserNotFound      = errors.New("user not found")
	ErrSessionNotFound   = errors.New("session not found")
	ErrChallengeNotFound = errors.New("challenge not found")
)

// =====================
// USER STORE
// =====================

type UserStore struct{ db *sql.DB }

func NewUserStore(db *sql.DB) *UserStore { return &UserStore{db: db} }

func scanUser(row interface{ Scan(...any) error }, u *User) error {
	var totpSecret, lastLogin sql.NullString
	var isActive, totpEnabled, emailOTP, mfaSetup, mustChange int
	if err := row.Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.Role, &isActive,
		&totpSecret, &totpEnabled, &emailOTP, &mfaSetup, &mustChange,
		&u.CreatedAt, &lastLogin,
	); err != nil {
		return err
	}
	u.IsActive = isActive == 1
	u.TOTPEnabled = totpEnabled == 1
	u.EmailOTPEnabled = emailOTP == 1
	u.MFASetupDone = mfaSetup == 1
	u.MustChangePwd = mustChange == 1
	if totpSecret.Valid {
		u.TOTPSecret = totpSecret.String
	}
	if lastLogin.Valid {
		t, err := time.Parse("2006-01-02 15:04:05", lastLogin.String)
		if err == nil {
			u.LastLogin.Time = t
			u.LastLogin.Valid = true
		}
	}
	return nil
}

const userColumns = `id, email, password_hash, role, is_active,
    totp_secret, totp_enabled, email_otp_enabled, mfa_setup_done, must_change_pwd,
    created_at, last_login`

func (s *UserStore) GetByEmail(email string) (*User, error) {
	row := s.db.QueryRow(`SELECT `+userColumns+` FROM users WHERE email = ?`, email)
	u := &User{}
	if err := scanUser(row, u); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return u, nil
}

func (s *UserStore) GetByID(id int64) (*User, error) {
	row := s.db.QueryRow(`SELECT `+userColumns+` FROM users WHERE id = ?`, id)
	u := &User{}
	if err := scanUser(row, u); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return u, nil
}

func (s *UserStore) Count() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

func (s *UserStore) CountActiveAdmins() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM users WHERE role = 'admin' AND is_active = 1`).Scan(&n)
	return n, err
}

func (s *UserStore) List() ([]*User, error) {
	rows, err := s.db.Query(`SELECT ` + userColumns + ` FROM users ORDER BY email ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*User{}
	for rows.Next() {
		u := &User{}
		if err := scanUser(rows, u); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *UserStore) Create(email, passwordHash string, role Role, mustChangePwd bool) (*User, error) {
	res, err := s.db.Exec(
		`INSERT INTO users (email, password_hash, role, must_change_pwd) VALUES (?, ?, ?, ?)`,
		email, passwordHash, string(role), boolToInt(mustChangePwd),
	)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetByID(id)
}

func (s *UserStore) UpdatePassword(id int64, hash string, mustChange bool) error {
	_, err := s.db.Exec(
		`UPDATE users SET password_hash = ?, must_change_pwd = ? WHERE id = ?`,
		hash, boolToInt(mustChange), id,
	)
	return err
}

func (s *UserStore) UpdateRoleAndStatus(id int64, role Role, isActive bool) error {
	_, err := s.db.Exec(
		`UPDATE users SET role = ?, is_active = ? WHERE id = ?`,
		string(role), boolToInt(isActive), id,
	)
	return err
}

func (s *UserStore) SetTOTP(id int64, secret string, enabled bool) error {
	_, err := s.db.Exec(
		`UPDATE users SET totp_secret = ?, totp_enabled = ? WHERE id = ?`,
		secret, boolToInt(enabled), id,
	)
	return err
}

func (s *UserStore) SetEmailOTP(id int64, enabled bool) error {
	_, err := s.db.Exec(
		`UPDATE users SET email_otp_enabled = ? WHERE id = ?`,
		boolToInt(enabled), id,
	)
	return err
}

func (s *UserStore) SetMFASetupDone(id int64, done bool) error {
	_, err := s.db.Exec(
		`UPDATE users SET mfa_setup_done = ? WHERE id = ?`,
		boolToInt(done), id,
	)
	return err
}

func (s *UserStore) ResetMFA(id int64) error {
	_, err := s.db.Exec(
		`UPDATE users SET totp_secret = NULL, totp_enabled = 0, email_otp_enabled = 0, mfa_setup_done = 0 WHERE id = ?`,
		id,
	)
	return err
}

func (s *UserStore) UpdateLastLogin(id int64) error {
	_, err := s.db.Exec(`UPDATE users SET last_login = CURRENT_TIMESTAMP WHERE id = ?`, id)
	return err
}

func (s *UserStore) Delete(id int64) error {
	_, err := s.db.Exec(`DELETE FROM users WHERE id = ?`, id)
	return err
}

// =====================
// SESSION STORE
// =====================

type SessionStore struct{ db *sql.DB }

func NewSessionStore(db *sql.DB) *SessionStore { return &SessionStore{db: db} }

func (s *SessionStore) Create(sess *Session) error {
	_, err := s.db.Exec(
		`INSERT INTO sessions (token, user_id, purpose, expires_at, user_agent, ip) VALUES (?, ?, ?, ?, ?, ?)`,
		sess.Token, sess.UserID, sess.Purpose, sess.ExpiresAt.UTC(), sess.UserAgent, sess.IP,
	)
	return err
}

func (s *SessionStore) Get(token string) (*Session, error) {
	row := s.db.QueryRow(
		`SELECT token, user_id, purpose, expires_at, user_agent, ip FROM sessions WHERE token = ?`,
		token,
	)
	var sess Session
	var ua, ip sql.NullString
	if err := row.Scan(&sess.Token, &sess.UserID, &sess.Purpose, &sess.ExpiresAt, &ua, &ip); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrSessionNotFound
		}
		return nil, err
	}
	if ua.Valid {
		sess.UserAgent = ua.String
	}
	if ip.Valid {
		sess.IP = ip.String
	}
	return &sess, nil
}

func (s *SessionStore) Touch(token string, newExpiry time.Time) error {
	_, err := s.db.Exec(`UPDATE sessions SET expires_at = ? WHERE token = ?`, newExpiry.UTC(), token)
	return err
}

func (s *SessionStore) Delete(token string) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE token = ?`, token)
	return err
}

func (s *SessionStore) DeleteByUser(userID int64) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE user_id = ?`, userID)
	return err
}

func (s *SessionStore) PurgeExpired() (int64, error) {
	res, err := s.db.Exec(`DELETE FROM sessions WHERE expires_at < CURRENT_TIMESTAMP`)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// =====================
// MFA CHALLENGE STORE
// =====================

type MFAChallengeStore struct{ db *sql.DB }

func NewMFAChallengeStore(db *sql.DB) *MFAChallengeStore { return &MFAChallengeStore{db: db} }

func (s *MFAChallengeStore) Create(c *MFAChallenge) error {
	_, err := s.db.Exec(
		`INSERT INTO mfa_challenges (token, user_id, method, code_hash, expires_at) VALUES (?, ?, ?, ?, ?)`,
		c.Token, c.UserID, string(c.Method), c.CodeHash, c.ExpiresAt.UTC(),
	)
	return err
}

func (s *MFAChallengeStore) Get(token string) (*MFAChallenge, error) {
	row := s.db.QueryRow(
		`SELECT token, user_id, method, code_hash, attempts, expires_at, created_at FROM mfa_challenges WHERE token = ?`,
		token,
	)
	var c MFAChallenge
	var hash sql.NullString
	if err := row.Scan(&c.Token, &c.UserID, &c.Method, &hash, &c.Attempts, &c.ExpiresAt, &c.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrChallengeNotFound
		}
		return nil, err
	}
	if hash.Valid {
		c.CodeHash = hash.String
	}
	return &c, nil
}

func (s *MFAChallengeStore) IncrAttempts(token string) error {
	_, err := s.db.Exec(`UPDATE mfa_challenges SET attempts = attempts + 1 WHERE token = ?`, token)
	return err
}

func (s *MFAChallengeStore) UpdateCodeHash(token, hash string, expiresAt time.Time) error {
	_, err := s.db.Exec(
		`UPDATE mfa_challenges SET code_hash = ?, expires_at = ?, attempts = 0 WHERE token = ?`,
		hash, expiresAt.UTC(), token,
	)
	return err
}

func (s *MFAChallengeStore) Delete(token string) error {
	_, err := s.db.Exec(`DELETE FROM mfa_challenges WHERE token = ?`, token)
	return err
}

func (s *MFAChallengeStore) PurgeExpired() (int64, error) {
	res, err := s.db.Exec(`DELETE FROM mfa_challenges WHERE expires_at < CURRENT_TIMESTAMP`)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// =====================
// AUDIT STORE
// =====================

type AuditStore struct{ db *sql.DB }

func NewAuditStore(db *sql.DB) *AuditStore { return &AuditStore{db: db} }

func (s *AuditStore) Log(userID int64, action, target, details, ip string) error {
	var u sql.NullInt64
	if userID > 0 {
		u.Int64 = userID
		u.Valid = true
	}
	_, err := s.db.Exec(
		`INSERT INTO audit_log (user_id, action, target, details, ip) VALUES (?, ?, ?, ?, ?)`,
		u, action, target, details, ip,
	)
	return err
}

func (s *AuditStore) List(limit int) ([]*AuditEntry, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := s.db.Query(
		`SELECT id, user_id, action, target, details, ip, created_at
		 FROM audit_log ORDER BY created_at DESC LIMIT ?`,
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*AuditEntry{}
	for rows.Next() {
		e := &AuditEntry{}
		var target, details, ip sql.NullString
		if err := rows.Scan(&e.ID, &e.UserID, &e.Action, &target, &details, &ip, &e.CreatedAt); err != nil {
			return nil, err
		}
		e.Target = target.String
		e.Details = details.String
		e.IP = ip.String
		out = append(out, e)
	}
	return out, rows.Err()
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
