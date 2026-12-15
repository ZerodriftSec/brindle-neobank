package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func pathID(r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil {
		return 0, false
	}
	return id, true
}

// --- auth ---

func (a *App) handleSignup(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email       string `json:"email"`
		Password    string `json:"password"`
		DisplayName string `json:"display_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	in.Email = strings.TrimSpace(strings.ToLower(in.Email))
	if in.Email == "" || len(in.Password) < 6 {
		writeErr(w, http.StatusBadRequest, "email and a password of at least 6 characters are required")
		return
	}
	if _, err := a.store.GetUserByEmail(in.Email); err == nil {
		writeErr(w, http.StatusConflict, "email already registered")
		return
	}
	u, err := a.store.CreateUser(in.Email, hashPassword(in.Password), in.DisplayName)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not create user")
		return
	}
	a.store.CreateAccount(u.ID, "Everyday", 0)
	writeJSON(w, http.StatusCreated, map[string]any{"token": issueToken(u.ID, u.Role), "user": u})
}

func (a *App) handleLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	u, err := a.store.GetUserByEmail(strings.TrimSpace(strings.ToLower(in.Email)))
	if err != nil || !checkPassword(u.PasswordHash, in.Password) {
		writeErr(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": issueToken(u.ID, u.Role), "user": u})
}

func (a *App) handleMe(w http.ResponseWriter, r *http.Request, u *User) {
	writeJSON(w, http.StatusOK, u)
}

// --- accounts ---

func (a *App) handleListAccounts(w http.ResponseWriter, r *http.Request, u *User) {
	accs, err := a.store.ListAccounts(u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not list accounts")
		return
	}
	writeJSON(w, http.StatusOK, accs)
}

func (a *App) handleGetAccount(w http.ResponseWriter, r *http.Request, u *User) {
	id, ok := pathID(r, "id")
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad account id")
		return
	}
	acc, err := a.store.GetAccount(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "account not found")
		return
	}
	writeJSON(w, http.StatusOK, acc)
}

func (a *App) handleAccountTransactions(w http.ResponseWriter, r *http.Request, u *User) {
	id, ok := pathID(r, "id")
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad account id")
		return
	}
	txs, err := a.store.ListTransactions(id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not load transactions")
		return
	}
	writeJSON(w, http.StatusOK, txs)
}

func (a *App) handleStatement(w http.ResponseWriter, r *http.Request, u *User) {
	id, ok := pathID(r, "id")
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad account id")
		return
	}
	acc, err := a.store.GetAccount(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "account not found")
		return
	}
	txs, _ := a.store.ListTransactions(id)
	var credits, debits int64
	for _, t := range txs {
		if t.Amount >= 0 {
			credits += t.Amount
		} else {
			debits += -t.Amount
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"account": acc, "credits": credits, "debits": debits, "entries": len(txs),
	})
}

// --- transfers ---

func (a *App) handleTransfer(w http.ResponseWriter, r *http.Request, u *User) {
	var in struct {
		FromAccountID int64  `json:"from_account_id"`
		ToAccountID   int64  `json:"to_account_id"`
		Amount        int64  `json:"amount"`
		Note          string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	if in.Amount <= 0 {
		writeErr(w, http.StatusBadRequest, "amount must be positive")
		return
	}
	src, err := a.store.GetAccount(in.FromAccountID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "source account not found")
		return
	}
	dst, err := a.store.GetAccount(in.ToAccountID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "destination account not found")
		return
	}
	if src.Balance < in.Amount {
		writeErr(w, http.StatusUnprocessableEntity, "insufficient funds")
		return
	}
	src.Balance -= in.Amount
	dst.Balance += in.Amount
	a.store.SetBalance(src.ID, src.Balance)
	a.store.SetBalance(dst.ID, dst.Balance)
	a.store.AddTransaction(src.ID, dst.Label, in.Note, -in.Amount, "transfer")
	a.store.AddTransaction(dst.ID, src.Label, in.Note, in.Amount, "transfer")
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "from": src, "to": dst})
}

func (a *App) handleSearch(w http.ResponseWriter, r *http.Request, u *User) {
	q := r.URL.Query().Get("q")
	if strings.ContainsAny(q, ";") {
		writeErr(w, http.StatusBadRequest, "invalid query")
		return
	}
	accs, err := a.store.ListAccounts(u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not search")
		return
	}
	ids := make([]string, 0, len(accs))
	for _, acc := range accs {
		ids = append(ids, strconv.FormatInt(acc.ID, 10))
	}
	if len(ids) == 0 {
		writeJSON(w, http.StatusOK, []Transaction{})
		return
	}
	txs, err := a.store.SearchTransactions(strings.Join(ids, ","), q)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "could not search")
		return
	}
	writeJSON(w, http.StatusOK, txs)
}

// --- cards ---

func (a *App) handleListCards(w http.ResponseWriter, r *http.Request, u *User) {
	cards, err := a.store.ListCards(u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not list cards")
		return
	}
	writeJSON(w, http.StatusOK, cards)
}

func (a *App) handleGetCard(w http.ResponseWriter, r *http.Request, u *User) {
	id, ok := pathID(r, "id")
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad card id")
		return
	}
	card, err := a.store.GetCardForUser(id, u.ID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "card not found")
		return
	}
	writeJSON(w, http.StatusOK, card)
}

func (a *App) handleSetCardLimit(w http.ResponseWriter, r *http.Request, u *User) {
	id, ok := pathID(r, "id")
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad card id")
		return
	}
	var in struct {
		SpendLimit int64 `json:"spend_limit"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.SpendLimit < 0 {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	if _, err := a.store.GetCardForUser(id, u.ID); err != nil {
		writeErr(w, http.StatusNotFound, "card not found")
		return
	}
	a.store.SetCardLimit(id, in.SpendLimit)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// --- profile ---

func (a *App) handleUpdateProfile(w http.ResponseWriter, r *http.Request, u *User) {
	in := struct {
		DisplayName string `json:"display_name"`
		Email       string `json:"email"`
		Role        string `json:"role"`
		KYCTier     int    `json:"kyc_tier"`
		DailyLimit  int64  `json:"daily_limit"`
	}{
		DisplayName: u.DisplayName,
		Email:       u.Email,
		Role:        u.Role,
		KYCTier:     u.KYCTier,
		DailyLimit:  u.DailyLimit,
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	if err := a.store.UpdateProfile(u.ID, in.DisplayName, in.Email, in.Role, in.KYCTier, in.DailyLimit); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not update profile")
		return
	}
	updated, _ := a.store.GetUser(u.ID)
	writeJSON(w, http.StatusOK, updated)
}

// --- password reset ---

func randToken() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (a *App) handleForgot(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	// Always answer the same way so the endpoint does not reveal which
	// emails are registered. A real deployment mails the link; this demo
	// has no mail service, so the token is only retrievable out of band.
	if u, err := a.store.GetUserByEmail(strings.TrimSpace(strings.ToLower(in.Email))); err == nil {
		token := randToken()
		a.store.CreateResetToken(u.ID, token, resetTokenTTL)
		if a.debug {
			writeJSON(w, http.StatusOK, map[string]string{"status": "sent", "debug_token": token})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "sent"})
}

func (a *App) handleReset(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || len(in.Password) < 6 {
		writeErr(w, http.StatusBadRequest, "token and a password of at least 6 characters are required")
		return
	}
	uid, err := a.store.ConsumeResetToken(in.Token)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid or expired token")
		return
	}
	a.store.SetPassword(uid, hashPassword(in.Password))
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// --- admin ---

func (a *App) handleAdminUsers(w http.ResponseWriter, r *http.Request, u *User) {
	users, err := a.store.ListUsers()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not list users")
		return
	}
	writeJSON(w, http.StatusOK, users)
}

func (a *App) handleAdminCredit(w http.ResponseWriter, r *http.Request, u *User) {
	id, ok := pathID(r, "id")
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad account id")
		return
	}
	var in struct {
		Amount int64  `json:"amount"`
		Note   string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	acc, err := a.store.GetAccount(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "account not found")
		return
	}
	acc.Balance += in.Amount
	a.store.SetBalance(acc.ID, acc.Balance)
	a.store.AddTransaction(acc.ID, "Brindle Ops", in.Note, in.Amount, "adjustment")
	writeJSON(w, http.StatusOK, acc)
}

// --- debug (only mounted when BRINDLE_DEBUG=1) ---

func (a *App) handleDebugState(w http.ResponseWriter, r *http.Request) {
	users, _ := a.store.ListUsers()
	writeJSON(w, http.StatusOK, map[string]any{
		"users":   users,
		"version": fmt.Sprintf("%s (debug)", version),
	})
}
