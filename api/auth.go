package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type claims struct {
	UID  int64  `json:"uid"`
	Role string `json:"role"`
	Exp  int64  `json:"exp"`
}

type ctxKey string

const userCtxKey ctxKey = "user"

// signingKey returns the HMAC key used for session tokens.
func signingKey() []byte {
	if s := os.Getenv("JWT_SECRET"); s != "" {
		return []byte(s)
	}
	return []byte("brindle-dev-secret-change-me")
}

func b64(b []byte) string  { return base64.RawURLEncoding.EncodeToString(b) }
func unb64(s string) []byte { b, _ := base64.RawURLEncoding.DecodeString(s); return b }

func sign(payload []byte) []byte {
	mac := hmac.New(sha256.New, signingKey())
	mac.Write(payload)
	return mac.Sum(nil)
}

// issueToken builds a session token for a user.
func issueToken(uid int64, role string) string {
	payload, _ := json.Marshal(claims{UID: uid, Role: role, Exp: time.Now().Add(24 * time.Hour).Unix()})
	body := b64(payload)
	return body + "." + b64(sign([]byte(body)))
}

var errBadToken = errors.New("invalid token")

// parseToken verifies a token and returns its claims.
func parseToken(tok string) (*claims, error) {
	parts := strings.SplitN(tok, ".", 2)
	if len(parts) != 2 {
		return nil, errBadToken
	}
	want := sign([]byte(parts[0]))
	got := unb64(parts[1])
	if !hmac.Equal(want, got) {
		return nil, errBadToken
	}
	var c claims
	if err := json.Unmarshal(unb64(parts[0]), &c); err != nil {
		return nil, errBadToken
	}
	if time.Now().Unix() > c.Exp {
		return nil, errBadToken
	}
	return &c, nil
}

func hashPassword(pw string) string {
	h, _ := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(h)
}

func checkPassword(hash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

func bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if strings.HasPrefix(h, "Bearer ") {
		return strings.TrimPrefix(h, "Bearer ")
	}
	return ""
}

// requireUser is middleware that loads the caller from their token.
func (a *App) requireUser(next func(http.ResponseWriter, *http.Request, *User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := parseToken(bearer(r))
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "authentication required")
			return
		}
		u, err := a.store.GetUser(c.UID)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "authentication required")
			return
		}
		ctx := context.WithValue(r.Context(), userCtxKey, u)
		next(w, r.WithContext(ctx), u)
	}
}

// requireAdmin is middleware that only admits users with the admin role.
func (a *App) requireAdmin(next func(http.ResponseWriter, *http.Request, *User)) http.HandlerFunc {
	return a.requireUser(func(w http.ResponseWriter, r *http.Request, u *User) {
		if u.Role != "admin" {
			writeErr(w, http.StatusForbidden, "admin only")
			return
		}
		next(w, r, u)
	})
}
