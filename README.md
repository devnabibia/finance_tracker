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
| GET | `/api/transactions` | Latest 100 transactions |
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

## Configuration

- `ADDR`: API listen address (default `:8080`)
- `DATABASE_PATH`: SQLite database path (default `./data/finance.db`)
- `FRONTEND_ORIGIN`: allowed frontend origin for CORS (default `http://localhost:5173`)
- `VITE_API_URL`: optional API base URL for the frontend

## Next production steps

Before using this with real financial records, add user authentication, per-user data ownership, secure deployment secrets, backups, rate limiting, and HTTPS. This starter currently has a single local database and is intended for development/demo use.
