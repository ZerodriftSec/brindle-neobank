package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"
	"time"
)

const version = "0.4.1"

const resetTokenTTL = 30 * time.Minute

//go:embed web
var webFS embed.FS

// App holds the server dependencies.
type App struct {
	store *Store
	debug bool
}

func main() {
	dsn := os.Getenv("BRINDLE_DB")
	if dsn == "" {
		dsn = "file:brindle.db?cache=shared"
	}
	store, err := OpenStore(dsn)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	app := &App{store: store, debug: os.Getenv("BRINDLE_DEBUG") == "1"}

	if err := app.seed(); err != nil {
		log.Fatalf("seed: %v", err)
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	addr := ":" + port
	log.Printf("Brindle API %s listening on %s (debug=%v)", version, addr, app.debug)
	log.Fatal(http.ListenAndServe(addr, app.routes()))
}

func (a *App) routes() http.Handler {
	mux := http.NewServeMux()

	// Public auth endpoints.
	mux.HandleFunc("POST /api/signup", a.handleSignup)
	mux.HandleFunc("POST /api/login", a.handleLogin)
	mux.HandleFunc("POST /api/password/forgot", a.handleForgot)
	mux.HandleFunc("POST /api/password/reset", a.handleReset)

	// Authenticated endpoints.
	mux.HandleFunc("GET /api/me", a.requireUser(a.handleMe))
	mux.HandleFunc("POST /api/profile", a.requireUser(a.handleUpdateProfile))
	mux.HandleFunc("GET /api/accounts", a.requireUser(a.handleListAccounts))
	mux.HandleFunc("GET /api/accounts/{id}", a.requireUser(a.handleGetAccount))
	mux.HandleFunc("GET /api/accounts/{id}/transactions", a.requireUser(a.handleAccountTransactions))
	mux.HandleFunc("GET /api/statements/{id}", a.requireUser(a.handleStatement))
	mux.HandleFunc("GET /api/transactions/search", a.requireUser(a.handleSearch))
	mux.HandleFunc("POST /api/transfers", a.requireUser(a.handleTransfer))
	mux.HandleFunc("GET /api/cards", a.requireUser(a.handleListCards))
	mux.HandleFunc("GET /api/cards/{id}", a.requireUser(a.handleGetCard))
	mux.HandleFunc("POST /api/cards/{id}/limit", a.requireUser(a.handleSetCardLimit))

	// Admin endpoints.
	mux.HandleFunc("GET /api/admin/users", a.requireAdmin(a.handleAdminUsers))
	mux.HandleFunc("POST /api/admin/accounts/{id}/credit", a.requireAdmin(a.handleAdminCredit))

	if a.debug {
		mux.HandleFunc("GET /debug/state", a.handleDebugState)
	}

	// Static front end and API description.
	sub, _ := fs.Sub(webFS, "web")
	mux.Handle("/", http.FileServer(http.FS(sub)))

	return logging(mux)
}

func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start))
	})
}
