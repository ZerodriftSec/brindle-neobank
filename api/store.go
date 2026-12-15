package main

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("not found")

// Store wraps the application database.
type Store struct {
	db *sql.DB
}

// User is an account holder.
type User struct {
	ID           int64  `json:"id"`
	Email        string `json:"email"`
	PasswordHash string `json:"-"`
	DisplayName  string `json:"display_name"`
	Role         string `json:"role"`
	KYCTier      int    `json:"kyc_tier"`
	DailyLimit   int64  `json:"daily_limit"`
	CreatedAt    string `json:"created_at"`
}

// Account holds a balance for a user. Balance is stored in integer cents.
type Account struct {
	ID        int64  `json:"id"`
	UserID    int64  `json:"user_id"`
	Label     string `json:"label"`
	Currency  string `json:"currency"`
	Balance   int64  `json:"balance"`
	CreatedAt string `json:"created_at"`
}

// Transaction is a ledger entry against an account. Amount is signed cents.
type Transaction struct {
	ID           int64  `json:"id"`
	AccountID    int64  `json:"account_id"`
	Counterparty string `json:"counterparty"`
	Note         string `json:"note"`
	Amount       int64  `json:"amount"`
	Kind         string `json:"kind"`
	CreatedAt    string `json:"created_at"`
}

// Card is a virtual card linked to an account.
type Card struct {
	ID         int64  `json:"id"`
	UserID     int64  `json:"user_id"`
	AccountID  int64  `json:"account_id"`
	Last4      string `json:"last4"`
	SpendLimit int64  `json:"spend_limit"`
	Status     string `json:"status"`
}

const schema = `
CREATE TABLE IF NOT EXISTS users (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	email         TEXT UNIQUE NOT NULL,
	password_hash TEXT NOT NULL,
	display_name  TEXT NOT NULL DEFAULT '',
	role          TEXT NOT NULL DEFAULT 'user',
	kyc_tier      INTEGER NOT NULL DEFAULT 1,
	daily_limit   INTEGER NOT NULL DEFAULT 100000,
	created_at    TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS accounts (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id    INTEGER NOT NULL,
	label      TEXT NOT NULL DEFAULT '',
	currency   TEXT NOT NULL DEFAULT 'USDX',
	balance    INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS transactions (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	account_id   INTEGER NOT NULL,
	counterparty TEXT NOT NULL DEFAULT '',
	note         TEXT NOT NULL DEFAULT '',
	amount       INTEGER NOT NULL,
	kind         TEXT NOT NULL DEFAULT 'transfer',
	created_at   TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS cards (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id     INTEGER NOT NULL,
	account_id  INTEGER NOT NULL,
	last4       TEXT NOT NULL,
	spend_limit INTEGER NOT NULL DEFAULT 50000,
	status      TEXT NOT NULL DEFAULT 'active'
);
CREATE TABLE IF NOT EXISTS reset_tokens (
	token      TEXT PRIMARY KEY,
	user_id    INTEGER NOT NULL,
	expires_at INTEGER NOT NULL
);
`

// OpenStore opens (or creates) the database at dsn and applies the schema.
func OpenStore(dsn string) (*Store, error) {
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// A single writer keeps the in-process SQLite file consistent.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		return nil, err
	}
	return &Store{db: db}, nil
}

func nowStamp() string { return time.Now().UTC().Format(time.RFC3339) }

// --- users ---

func (s *Store) CreateUser(email, hash, display string) (*User, error) {
	res, err := s.db.Exec(
		`INSERT INTO users (email, password_hash, display_name, role, kyc_tier, daily_limit, created_at)
		 VALUES (?, ?, ?, 'user', 1, 100000, ?)`,
		email, hash, display, nowStamp())
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetUser(id)
}

func scanUser(row *sql.Row) (*User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.DisplayName,
		&u.Role, &u.KYCTier, &u.DailyLimit, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

const userCols = `id, email, password_hash, display_name, role, kyc_tier, daily_limit, created_at`

func (s *Store) GetUser(id int64) (*User, error) {
	return scanUser(s.db.QueryRow(`SELECT `+userCols+` FROM users WHERE id = ?`, id))
}

func (s *Store) GetUserByEmail(email string) (*User, error) {
	return scanUser(s.db.QueryRow(`SELECT `+userCols+` FROM users WHERE email = ?`, email))
}

// UpdateProfile writes the mutable profile fields for a user.
func (s *Store) UpdateProfile(id int64, display, email, role string, kyc int, limit int64) error {
	_, err := s.db.Exec(
		`UPDATE users SET display_name = ?, email = ?, role = ?, kyc_tier = ?, daily_limit = ? WHERE id = ?`,
		display, email, role, kyc, limit, id)
	return err
}

func (s *Store) SetPassword(id int64, hash string) error {
	_, err := s.db.Exec(`UPDATE users SET password_hash = ? WHERE id = ?`, hash, id)
	return err
}

func (s *Store) ListUsers() ([]User, error) {
	rows, err := s.db.Query(`SELECT ` + userCols + ` FROM users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.DisplayName,
			&u.Role, &u.KYCTier, &u.DailyLimit, &u.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// --- accounts ---

func (s *Store) CreateAccount(userID int64, label string, balance int64) (*Account, error) {
	res, err := s.db.Exec(
		`INSERT INTO accounts (user_id, label, currency, balance, created_at) VALUES (?, ?, 'USDX', ?, ?)`,
		userID, label, balance, nowStamp())
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetAccount(id)
}

func (s *Store) GetAccount(id int64) (*Account, error) {
	var a Account
	err := s.db.QueryRow(
		`SELECT id, user_id, label, currency, balance, created_at FROM accounts WHERE id = ?`, id).
		Scan(&a.ID, &a.UserID, &a.Label, &a.Currency, &a.Balance, &a.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (s *Store) ListAccounts(userID int64) ([]Account, error) {
	rows, err := s.db.Query(
		`SELECT id, user_id, label, currency, balance, created_at FROM accounts WHERE user_id = ? ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Account
	for rows.Next() {
		var a Account
		if err := rows.Scan(&a.ID, &a.UserID, &a.Label, &a.Currency, &a.Balance, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// SetBalance writes an absolute balance for an account.
func (s *Store) SetBalance(id, balance int64) error {
	_, err := s.db.Exec(`UPDATE accounts SET balance = ? WHERE id = ?`, balance, id)
	return err
}

// --- transactions ---

func (s *Store) AddTransaction(accountID int64, counterparty, note string, amount int64, kind string) error {
	_, err := s.db.Exec(
		`INSERT INTO transactions (account_id, counterparty, note, amount, kind, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		accountID, counterparty, note, amount, kind, nowStamp())
	return err
}

func (s *Store) ListTransactions(accountID int64) ([]Transaction, error) {
	rows, err := s.db.Query(
		`SELECT id, account_id, counterparty, note, amount, kind, created_at FROM transactions WHERE account_id = ? ORDER BY id DESC`,
		accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTransactions(rows)
}

func scanTransactions(rows *sql.Rows) ([]Transaction, error) {
	var out []Transaction
	for rows.Next() {
		var t Transaction
		if err := rows.Scan(&t.ID, &t.AccountID, &t.Counterparty, &t.Note, &t.Amount, &t.Kind, &t.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// SearchTransactions returns the caller's transactions whose note matches the
// query fragment. accountIDs is the comma-separated list of the caller's own
// account ids, so results stay within the caller's accounts.
func (s *Store) SearchTransactions(accountIDs, q string) ([]Transaction, error) {
	query := fmt.Sprintf(
		`SELECT id, account_id, counterparty, note, amount, kind, created_at FROM transactions
		 WHERE account_id IN (%s) AND note LIKE '%%%s%%' ORDER BY id DESC`, accountIDs, q)
	rows, err := s.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTransactions(rows)
}

// --- cards ---

func (s *Store) CreateCard(userID, accountID int64, last4 string, limit int64) error {
	_, err := s.db.Exec(
		`INSERT INTO cards (user_id, account_id, last4, spend_limit, status) VALUES (?, ?, ?, ?, 'active')`,
		userID, accountID, last4, limit)
	return err
}

func (s *Store) ListCards(userID int64) ([]Card, error) {
	rows, err := s.db.Query(
		`SELECT id, user_id, account_id, last4, spend_limit, status FROM cards WHERE user_id = ? ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Card
	for rows.Next() {
		var c Card
		if err := rows.Scan(&c.ID, &c.UserID, &c.AccountID, &c.Last4, &c.SpendLimit, &c.Status); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetCardForUser returns a card only when it belongs to the given user.
func (s *Store) GetCardForUser(id, userID int64) (*Card, error) {
	var c Card
	err := s.db.QueryRow(
		`SELECT id, user_id, account_id, last4, spend_limit, status FROM cards WHERE id = ? AND user_id = ?`,
		id, userID).Scan(&c.ID, &c.UserID, &c.AccountID, &c.Last4, &c.SpendLimit, &c.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *Store) SetCardLimit(id int64, limit int64) error {
	_, err := s.db.Exec(`UPDATE cards SET spend_limit = ? WHERE id = ?`, limit, id)
	return err
}

// --- reset tokens ---

func (s *Store) CreateResetToken(userID int64, token string, ttl time.Duration) error {
	_, err := s.db.Exec(`INSERT INTO reset_tokens (token, user_id, expires_at) VALUES (?, ?, ?)`,
		token, userID, time.Now().Add(ttl).Unix())
	return err
}

func (s *Store) ConsumeResetToken(token string) (int64, error) {
	var userID int64
	var exp int64
	err := s.db.QueryRow(`SELECT user_id, expires_at FROM reset_tokens WHERE token = ?`, token).Scan(&userID, &exp)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	s.db.Exec(`DELETE FROM reset_tokens WHERE token = ?`, token)
	if time.Now().Unix() > exp {
		return 0, ErrNotFound
	}
	return userID, nil
}
