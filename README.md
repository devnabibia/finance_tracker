# Ledger — Personal Finance Tracker

Ledger is a personal finance tracker with a Svelte frontend and Go API. The multi-user deployment uses PostgreSQL, password hashing and server-side sessions. Every transaction is scoped to its owner.

**Live Finance Tracker:** https://financetracker-src-q49t.vercel.app

## Features

- Individual account registration and sign-in
- Password recovery with a six-digit email code (10-minute expiry, single use)
- Secure password hashing with bcrypt
- HttpOnly session cookies; raw session tokens are never stored in the database
- Per-user transaction listing, creation, deletion and summary calculations
- PostgreSQL persistence
- CSV export from the browser
- Monthly income/expense insights, category breakdowns and six-month trends
- Monthly category budgets with progress and over-budget indicators
- Savings goals with target dates, contributions and progress tracking
- Debt records with creditors, due dates, balances and repayment entries
- Recurring income and expense schedules (daily, weekly, monthly and yearly)
- Automatic recurring transaction posting with duplicate-safe occurrence records
- M-Pesa CSV statement import with receipt-reference deduplication and suggested categories
- Net worth dashboard combining recorded cash flow, asset valuations and outstanding debts
- Financial health score based on savings rate, budget adherence and debt-to-income ratio
- Monthly spending forecast based on average daily spend
- Asset register for property, vehicles, investments and equipment, with valuation history

## Project structure

- `api/` — Go HTTP API and PostgreSQL migrations
- `web/` — Svelte 4 + Vite frontend

## Run the API

Requires Go 1.23+ and PostgreSQL 14+.

Set environment variables:

```bash
export DATABASE_URL='postgres://USER:PASSWORD@HOST:5432/DATABASE?sslmode=require'
export FRONTEND_ORIGIN='http://localhost:5173'
export COOKIE_SECURE=false
```

Then:

```bash
cd api
go mod tidy
go test ./...
go run .
```

The API listens on `:8080`. Migrations run automatically at startup. No demo financial records are inserted into new accounts.

## Run the frontend

In another terminal:

```bash
cd web
npm install
npm run dev
```

Set `VITE_API_URL` to the API origin when the frontend and API are hosted on different domains. The API must allow the exact frontend origin through `FRONTEND_ORIGIN`. Browser requests use credentials so the HttpOnly session cookie is sent.

## Production configuration

Configure these values on the API service:

- `DATABASE_URL`: Render PostgreSQL **internal** connection string (keep it secret; never commit it)
- `FRONTEND_ORIGIN`: exact deployed Vercel origin, including `https://`
- `COOKIE_SECURE`: `true` (or leave unset)
- `RESEND_API_KEY`: Resend API key for sending password-reset emails (keep secret)
- `EMAIL_FROM`: sender address verified in Resend, e.g. `Ledger <no-reply@your-verified-domain>`
- `RESET_CODE_SECRET`: server-side random secret used to HMAC reset codes (keep secret; use at least 32 random bytes)

Configure this value in the Vercel frontend project:

- `VITE_API_URL`: public HTTPS URL of the Go API, without a trailing slash

Redeploy the frontend after changing `VITE_API_URL`.

## Security notes

- Passwords must be at least 12 characters and are hashed using bcrypt.
- Session cookies are HttpOnly, Secure in production, SameSite=None, and expire after seven days.
- Transaction reads, updates and deletes always include the authenticated user's ID.
- The API does not seed shared sample transactions.
- Use HTTPS in production. Configure a managed PostgreSQL backup/retention plan before storing important financial records.
- Reset codes are stored as HMAC hashes, expire after 10 minutes, allow at most five attempts, and are invalidated after use. New requests are throttled to one per minute per account.
- Password resets revoke all active sessions, requiring the user to sign in again.
- Add broader IP-based rate limiting and CSRF protections before treating the service as a mature financial product.

## API routes

- `POST /api/auth/register`
- `POST /api/auth/login`
- `POST /api/auth/forgot-password`
- `POST /api/auth/reset-password`
- `POST /api/auth/logout`
- `GET /api/auth/me`
- `GET /api/health`
- `GET /api/summary` (authenticated)
- `GET /api/insights?month=YYYY-MM` (authenticated)
- `GET|POST /api/budgets` and `DELETE /api/budgets/{id}` (authenticated)
- `GET|POST /api/goals`, `POST /api/goals/{id}/contributions`, `DELETE /api/goals/{id}` (authenticated)
- `GET|POST /api/debts`, `POST /api/debts/{id}/payments`, `DELETE /api/debts/{id}` (authenticated)
- `GET|POST /api/recurring`, `POST /api/recurring/{id}/status`, `DELETE /api/recurring/{id}` (authenticated)
- `POST /api/import/mpesa` (authenticated multipart CSV upload)
- `GET|POST /api/assets`, `POST /api/assets/{id}/valuations`, `DELETE /api/assets/{id}` (authenticated)
- `GET /api/net-worth` and `GET /api/financial-health` (authenticated)
- `GET|POST /api/transactions` and `DELETE /api/transactions/{id}` (authenticated)


## Finance Tracker 2.0 notes

### Recurring schedules
Recurring schedules are stored separately from transactions. A due schedule creates a real ledger transaction only when its due date arrives. The API scheduler checks for due schedules every 15 minutes while the Go service is running, and loading the recurring-schedules screen also processes any due entries for that account. Each schedule/date pair has a database uniqueness constraint to prevent duplicate posting. Monthly schedules created on the last day of a month continue to run on the last day of subsequent months.

### M-Pesa statement import
Use the **M-Pesa import** screen to upload a CSV statement. The importer expects columns equivalent to Receipt No., Completion Time, Details, Transaction Status, Paid In and Withdrawn. It imports completed rows with valid receipt references, classifies incoming and outgoing amounts, suggests a category from the description, and skips previously imported receipt references. Uploads are processed without saving the original statement file. Review imported descriptions and categories after import; suggested categories are not guaranteed to be correct.

### Financial records
Savings goals and debts are private to the signed-in account. Debt repayments update the outstanding debt and create an expense transaction in the same database transaction. Goal contributions update goal progress; they do not represent a bank transfer or automatically create a ledger transaction.


### Net worth and assets
The net worth endpoint combines the ledger's cumulative income-minus-expense position, the latest valuation for each recorded asset, and outstanding debt balances. The cash position is a ledger-derived estimate, not a live bank balance. Asset valuations are user-entered estimates in KES; add non-cash assets only if the cash position already includes the funds, to avoid double-counting. Valuation history is retained when values are updated and is removed only when the asset is deleted.


### Financial health and forecast
The financial health indicator is an educational budgeting snapshot, not a credit score or a professional assessment. It weighs the current month's savings rate, category-budget adherence and outstanding debt relative to annualized current-month income. The monthly spending forecast extrapolates the average daily spend recorded so far; irregular expenses can make the projection inaccurate. If no income has been recorded, the savings component uses a neutral baseline rather than treating missing data as a zero savings rate.


### Multi-currency transactions
Transactions can be recorded in KES, USD, EUR or GBP. KES remains the dashboard reporting currency. For non-KES entries, enter the exchange rate used at the time of the transaction (one unit of the selected currency to KES); the rate is stored with the transaction so historical totals do not change when exchange rates move. Existing records and imported M-Pesa activity default to KES at 1:1. This release uses manually supplied rates and does not fetch live FX rates.


### API security configuration
Set `FRONTEND_ORIGIN` to the exact deployed frontend origin (scheme and host, with no path), for example `https://your-app.example.com`. Cross-origin browser requests are accepted only from that exact origin; requests with a different or unconfigured Origin are rejected. Browser preflight requests require the configured origin. The API also sends no-store, anti-framing, MIME-sniffing, referrer and restrictive content-security headers. Session cookies are HttpOnly and Secure by default; set `COOKIE_SECURE=false` only for local HTTP development. Keep `RESET_CODE_SECRET`, `RESEND_API_KEY` and database credentials in the hosting provider's secret environment settings, never in source control.
