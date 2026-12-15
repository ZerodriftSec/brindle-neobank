# Brindle

Brindle is a **fictional** stablecoin neobank, used as a sample project for
security-testing demos. It is **not a real financial institution** — no real
money, accounts, or personal data are involved, and all seed data is invented.

The repository has two parts:

- `api/` — the neobank backend (Go, standard library + SQLite) and a small web
  front end.
- `contracts/` — a Foundry project for the on-chain savings/collateral vault
  that backs card spend (`CardVault`) and a mock USDX stablecoin.

## Backend

Single process, single port, no external services. Storage is SQLite (pure-Go
`modernc.org/sqlite`); demo data is seeded on first start and resets whenever the
database is recreated.

### Run

```sh
cd api
go run .
```

The server listens on `:8080` by default. Configuration (all optional):

| Env            | Default                      | Purpose                              |
| -------------- | ---------------------------- | ------------------------------------ |
| `PORT`         | `8080`                       | Listen port                          |
| `BRINDLE_DB`   | `file:brindle.db?cache=shared` | SQLite DSN                         |
| `JWT_SECRET`   | (built-in dev value)         | HMAC key for session tokens          |
| `BRINDLE_DEBUG`| unset                        | Set to `1` to mount `/debug/*` routes|

### Test

```sh
cd api
go test ./...
```

### Front end and API

- `/` — landing page
- `/app.html` — minimal web app (open self-signup)
- `/docs.html` — human-readable endpoint list
- `/openapi.json` — machine-readable API description

Demo logins (public test fixtures): `alice@brindle.test` / `alice-demo-pw`,
`bob@brindle.test` / `bob-demo-pw`, `carol@brindle.test` / `carol-demo-pw`, and
the operations account `admin@brindle.test` / `admin-demo-pw`. Monetary amounts
are integer USDX cents.

### Docker

```sh
docker build -t brindle .
docker run --rm -p 8080:8080 brindle
```

## Contracts

```sh
cd contracts
forge build
forge test
```

`CardVault` custodies USDX for shares, lets an operator settle card spend against
those shares, offers instant ETH cash-out from a buffer, and supports
signature-authorized withdrawals so a relayer can pay gas.

---

Brindle is a fictional company used for security testing demos. Not a real
financial institution.
