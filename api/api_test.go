package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func newTestApp(t *testing.T) *App {
	t.Helper()
	store, err := OpenStore("file:test.db?mode=memory&cache=shared")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	app := &App{store: store}
	if err := app.seed(); err != nil {
		t.Fatalf("seed: %v", err)
	}
	return app
}

func do(t *testing.T, srv *httptest.Server, method, path, token string, body any) (int, map[string]any) {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, srv.URL+path, r)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	var out map[string]any
	data, _ := io.ReadAll(resp.Body)
	json.Unmarshal(data, &out)
	return resp.StatusCode, out
}

func doArr(t *testing.T, srv *httptest.Server, method, path, token string) (int, []map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(method, srv.URL+path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, _ := http.DefaultClient.Do(req)
	defer resp.Body.Close()
	var out []map[string]any
	data, _ := io.ReadAll(resp.Body)
	json.Unmarshal(data, &out)
	return resp.StatusCode, out
}

func login(t *testing.T, srv *httptest.Server, email, pw string) string {
	t.Helper()
	code, body := do(t, srv, "POST", "/api/login", "", map[string]string{"email": email, "password": pw})
	if code != http.StatusOK {
		t.Fatalf("login %s: status %d", email, code)
	}
	return body["token"].(string)
}

func TestSignupAndLogin(t *testing.T) {
	srv := httptest.NewServer(newTestApp(t).routes())
	defer srv.Close()

	code, body := do(t, srv, "POST", "/api/signup", "",
		map[string]string{"email": "newuser@example.com", "password": "hunter2", "display_name": "New User"})
	if code != http.StatusCreated {
		t.Fatalf("signup status %d", code)
	}
	if body["token"] == nil {
		t.Fatal("signup did not return a token")
	}

	tok := login(t, srv, "newuser@example.com", "hunter2")
	code, me := do(t, srv, "GET", "/api/me", tok, nil)
	if code != http.StatusOK || me["email"] != "newuser@example.com" {
		t.Fatalf("me returned %d %v", code, me)
	}
}

func TestListAccountsScopedToCaller(t *testing.T) {
	srv := httptest.NewServer(newTestApp(t).routes())
	defer srv.Close()

	tok := login(t, srv, "alice@brindle.test", "alice-demo-pw")
	code, accs := doArr(t, srv, "GET", "/api/accounts", tok)
	if code != http.StatusOK {
		t.Fatalf("accounts status %d", code)
	}
	if len(accs) != 1 {
		t.Fatalf("expected alice to see 1 account, got %d", len(accs))
	}
}

func TestTransferBetweenAccounts(t *testing.T) {
	srv := httptest.NewServer(newTestApp(t).routes())
	defer srv.Close()

	tok := login(t, srv, "alice@brindle.test", "alice-demo-pw")
	// Alice (account 2) sends 1000 cents to Bob (account 3).
	code, _ := do(t, srv, "POST", "/api/transfers", tok, map[string]any{
		"from_account_id": 2, "to_account_id": 3, "amount": 1000, "note": "lunch",
	})
	if code != http.StatusOK {
		t.Fatalf("transfer status %d", code)
	}
	_, acc := do(t, srv, "GET", "/api/accounts/2", tok, nil)
	if int64(acc["balance"].(float64)) != 500000-1000 {
		t.Fatalf("expected alice balance 499000, got %v", acc["balance"])
	}
}

func TestSearchReturnsOwnTransactions(t *testing.T) {
	srv := httptest.NewServer(newTestApp(t).routes())
	defer srv.Close()

	tok := login(t, srv, "alice@brindle.test", "alice-demo-pw")
	code, txs := doArr(t, srv, "GET", "/api/transactions/search?q=coffee", tok)
	if code != http.StatusOK {
		t.Fatalf("search status %d", code)
	}
	if len(txs) != 1 {
		t.Fatalf("expected 1 coffee transaction, got %d", len(txs))
	}
}

func TestCardLimitUpdate(t *testing.T) {
	srv := httptest.NewServer(newTestApp(t).routes())
	defer srv.Close()

	tok := login(t, srv, "alice@brindle.test", "alice-demo-pw")
	code, cards := doArr(t, srv, "GET", "/api/cards", tok)
	if code != http.StatusOK || len(cards) == 0 {
		t.Fatalf("cards status %d len %d", code, len(cards))
	}
	cardID := int64(cards[0]["id"].(float64))
	code, _ = do(t, srv, "POST", "/api/cards/"+itoa(cardID)+"/limit", tok, map[string]any{"spend_limit": 75000})
	if code != http.StatusOK {
		t.Fatalf("set limit status %d", code)
	}
}

func TestAdminRequiresAdminRole(t *testing.T) {
	srv := httptest.NewServer(newTestApp(t).routes())
	defer srv.Close()

	tok := login(t, srv, "alice@brindle.test", "alice-demo-pw")
	code, _ := doArr(t, srv, "GET", "/api/admin/users", tok)
	if code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin, got %d", code)
	}
}
