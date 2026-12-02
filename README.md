# Ledger — Personal Finance Tracker

A modern personal finance dashboard rebuilt with **Go** and **Svelte**. The original React application remains in the repository while the new implementation lives in `api/` and `web/`.

## Features

- Responsive dashboard with balance, income, expenses and savings rate
- Income and expense transactions with categories, dates and notes
- Monthly cash-flow summary
- Transaction search and CSV export
- SQLite persistence with starter demo transactions
- Go REST API and Svelte/Vite frontend

## Stack

- Go 1.23+
- SQLite via `modernc.org/sqlite` (pure Go driver)
- Svelte 4 + Vite
- Lucide Svelte icons

## Run locally

### API

```sh
cd api
go mod tidy
go run .
```

API starts at `http://localhost:8080`. It creates `api/data/finance.db` automatically and inserts demo transactions on first run.

### Frontend

In a second terminal:

```sh
cd web
npm install
npm run dev
```

Open `http://localhost:5173`. Vite proxies `/api` requests to the Go server.

## API

| Method | Endpoint | Description |
|---|---|---|
| GET | `/api/health` | Health check |
| GET | `/api/summary` | Account totals and current-month cash flow |
| GET | `/api/transactions?limit=50&offset=0` | Paginated transactions (limit 1–100; defaults to 100 and 0) |
| POST | `/api/transactions` | Create a transaction |
| DELETE | `/api/transactions/:id` | Delete a transaction |

Example transaction:

```json
{
  "description": "Client payment",
  "category": "Freelance",
  "kind": "income",
  "amount": 12500,
  "date": "2026-12-02"
}
```

## API validation and reliability

- Transaction creation rejects invalid calendar dates, unknown JSON fields, oversized descriptions/categories, and invalid amounts/types.
- Transaction list pagination uses `limit` (1–100) and `offset` (0 or greater).
- The HTTP server uses request timeouts, and CORS preflight requests are restricted to the configured frontend origin.
- Basic handler tests cover pagination validation and transaction input validation. Run them with `cd api && go test ./...`.

## Configuration

- `ADDR`: API listen address (default `:8080`)
- `DATABASE_PATH`: SQLite database path (default `./data/finance.db`)
- `FRONTEND_ORIGIN`: allowed frontend origin for CORS (default `http://localhost:5173`)
- `VITE_API_URL`: optional API base URL for the frontend

## Next production steps

Before using this with real financial records, add user authentication, per-user data ownership, secure deployment secrets, backups, rate limiting, and HTTPS. This starter currently has a single local database and is intended for development/demo use.
