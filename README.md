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
- `GET|POST /api/transactions` (authenticated)
- `DELETE /api/transactions/{id}` (authenticated)
