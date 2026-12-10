package main

import (
	"context"
	"crypto/rand"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"math/big"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
	"golang.org/x/crypto/bcrypt"
)

type Server struct { db *sql.DB }

type User struct {
	ID int64 `json:"id"`
	Name string `json:"name"`
	Email string `json:"email"`
}

type Transaction struct {
	ID int64 `json:"id"`
	Description string `json:"description"`
	Category string `json:"category"`
	Kind string `json:"kind"`
	Amount float64 `json:"amount"`
	Currency string `json:"currency"`
	ExchangeRateToKES float64 `json:"exchangeRateToKes"`
	AmountKES float64 `json:"amountKes"`
	Date string `json:"date"`
	CreatedAt time.Time `json:"createdAt"`
}

type Summary struct {
	Balance float64 `json:"balance"`
	Income float64 `json:"income"`
	Expenses float64 `json:"expenses"`
	SavingsRate float64 `json:"savingsRate"`
	MonthlyIncome float64 `json:"monthlyIncome"`
	MonthlySpend float64 `json:"monthlySpend"`
}

type Budget struct {
	ID int64 `json:"id"`
	Category string `json:"category"`
	Month string `json:"month"`
	Limit float64 `json:"limit"`
	Spent float64 `json:"spent"`
	Remaining float64 `json:"remaining"`
	Percent float64 `json:"percent"`
}

type CategorySpend struct {
	Category string `json:"category"`
	Amount float64 `json:"amount"`
	Share float64 `json:"share"`
}

type MonthTrend struct {
	Month string `json:"month"`
	Income float64 `json:"income"`
	Expenses float64 `json:"expenses"`
}

type Insights struct {
	Month string `json:"month"`
	Income float64 `json:"income"`
	Expenses float64 `json:"expenses"`
	Net float64 `json:"net"`
	ByCategory []CategorySpend `json:"byCategory"`
	MonthlyTrend []MonthTrend `json:"monthlyTrend"`
}

type contextKey string
const userContextKey contextKey = "user"

func main() {
	dsn := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dsn == "" { log.Fatal("DATABASE_URL must be configured with a PostgreSQL connection string") }
	db, err := sql.Open("pgx", dsn)
	if err != nil { log.Fatal(err) }
	defer db.Close()
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30*time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil { log.Fatal("database connection failed: ", err) }
	if err := migrate(db); err != nil { log.Fatal("database migration failed: ", err) }
	if err := migrateFinance20(db); err != nil { log.Fatal("Finance Tracker 2.0 migration failed: ", err) }
	if err := migrateAuthRateLimits(db); err != nil { log.Fatal("authentication rate-limit migration failed: ", err) }
	if err := migrateBillReminders(db); err != nil { log.Fatal("bill reminder migration failed: ", err) }

	s := &Server{db: db}
	go s.recurringScheduler()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", s.health)
	mux.HandleFunc("/api/auth/register", s.register)
	mux.HandleFunc("/api/auth/login", s.login)
	mux.HandleFunc("/api/auth/forgot-password", s.forgotPassword)
	mux.HandleFunc("/api/auth/reset-password", s.resetPassword)
	mux.HandleFunc("/api/auth/logout", s.logout)
	mux.Handle("/api/auth/me", s.requireAuth(http.HandlerFunc(s.me)))
	mux.Handle("/api/summary", s.requireAuth(http.HandlerFunc(s.summary)))
	mux.Handle("/api/insights", s.requireAuth(http.HandlerFunc(s.insights)))
	mux.Handle("/api/budgets", s.requireAuth(http.HandlerFunc(s.budgets)))
	mux.Handle("/api/budgets/", s.requireAuth(http.HandlerFunc(s.budgetByID)))
	mux.Handle("/api/goals", s.requireAuth(http.HandlerFunc(s.goals)))
	mux.Handle("/api/goals/", s.requireAuth(http.HandlerFunc(s.goalByID)))
	mux.Handle("/api/debts", s.requireAuth(http.HandlerFunc(s.debts)))
	mux.Handle("/api/debts/", s.requireAuth(http.HandlerFunc(s.debtByID)))
	mux.Handle("/api/recurring", s.requireAuth(http.HandlerFunc(s.recurring)))
	mux.Handle("/api/recurring/", s.requireAuth(http.HandlerFunc(s.recurringByID)))
	mux.Handle("/api/import/mpesa", s.requireAuth(http.HandlerFunc(s.importMPesa)))
	mux.Handle("/api/bills", s.requireAuth(http.HandlerFunc(s.bills)))
	mux.Handle("/api/bills/", s.requireAuth(http.HandlerFunc(s.billByID)))
	mux.Handle("/api/assets", s.requireAuth(http.HandlerFunc(s.assets)))
	mux.Handle("/api/assets/", s.requireAuth(http.HandlerFunc(s.assetByID)))
	mux.Handle("/api/net-worth", s.requireAuth(http.HandlerFunc(s.netWorth)))
	mux.Handle("/api/financial-health", s.requireAuth(http.HandlerFunc(s.financialHealth)))
	mux.Handle("/api/transactions", s.requireAuth(http.HandlerFunc(s.transactions)))
	mux.Handle("/api/transactions/", s.requireAuth(http.HandlerFunc(s.transactionByID)))

	addr := env("ADDR", ":8080")
	server := &http.Server{Addr: addr, Handler: securityHeaders(cors(authRateLimit(db, mux))), ReadHeaderTimeout: 5*time.Second, ReadTimeout: 15*time.Second, WriteTimeout: 30*time.Second, IdleTimeout: 60*time.Second}
	log.Printf("Finance API listening on %s", addr)
	log.Fatal(server.ListenAndServe())
}

func migrate(db *sql.DB) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id BIGSERIAL PRIMARY KEY,
			name VARCHAR(100) NOT NULL,
			email VARCHAR(254) NOT NULL UNIQUE,
			password_hash TEXT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE TABLE IF NOT EXISTS sessions (
			id BIGSERIAL PRIMARY KEY,
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			token_hash CHAR(64) NOT NULL UNIQUE,
			expires_at TIMESTAMPTZ NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE INDEX IF NOT EXISTS sessions_user_id_idx ON sessions(user_id)`,
		`CREATE TABLE IF NOT EXISTS password_resets (
			id BIGSERIAL PRIMARY KEY,
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			code_hash CHAR(64) NOT NULL,
			expires_at TIMESTAMPTZ NOT NULL,
			attempts INTEGER NOT NULL DEFAULT 0,
			used_at TIMESTAMPTZ,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE INDEX IF NOT EXISTS password_resets_user_created_idx ON password_resets(user_id,created_at DESC)`,
		`CREATE TABLE IF NOT EXISTS transactions (
			id BIGSERIAL PRIMARY KEY,
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			description VARCHAR(200) NOT NULL,
			category VARCHAR(80) NOT NULL,
			kind VARCHAR(10) NOT NULL CHECK(kind IN ('income','expense')),
			amount NUMERIC(14,2) NOT NULL CHECK(amount > 0),
			date DATE NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE INDEX IF NOT EXISTS transactions_user_date_idx ON transactions(user_id,date DESC,id DESC)`,
		`CREATE TABLE IF NOT EXISTS budgets (
			id BIGSERIAL PRIMARY KEY,
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			category VARCHAR(80) NOT NULL,
			month DATE NOT NULL,
			amount NUMERIC(14,2) NOT NULL CHECK(amount > 0),
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			UNIQUE(user_id, category, month)
		)`,
		`CREATE INDEX IF NOT EXISTS budgets_user_month_idx ON budgets(user_id,month)`,
	}
	for _, stmt := range statements { if _, err := db.Exec(stmt); err != nil { return err } }
	return nil
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet { w.Header().Set("Allow","GET"); writeJSON(w,405,map[string]string{"error":"Method not allowed"}); return }
	ctx,cancel:=context.WithTimeout(r.Context(),3*time.Second); defer cancel()
	if err:=s.db.PingContext(ctx); err!=nil { writeJSON(w,503,map[string]string{"status":"unavailable"}); return }
	writeJSON(w,200,map[string]string{"status":"ok"})
}

func (s *Server) register(w http.ResponseWriter,r *http.Request) {
	if r.Method!=http.MethodPost { w.Header().Set("Allow","POST"); writeJSON(w,405,map[string]string{"error":"Method not allowed"}); return }
	var input struct { Name string `json:"name"`; Email string `json:"email"`; Password string `json:"password"` }
	if err:=decodeJSON(w,r,&input); err!=nil { writeJSON(w,400,map[string]string{"error":"Invalid request body"}); return }
	input.Name=strings.TrimSpace(input.Name); input.Email=strings.ToLower(strings.TrimSpace(input.Email))
	if len(input.Name)<2||len(input.Name)>100||!validEmail(input.Email)||len(input.Password)<12||len(input.Password)>72 {
		writeJSON(w,400,map[string]string{"error":"Enter a valid name and email. Password must be at least 12 characters and no more than 72 bytes."}); return
	}
	hash,err:=bcrypt.GenerateFromPassword([]byte(input.Password),bcrypt.DefaultCost); if err!=nil { writeJSON(w,500,map[string]string{"error":"Could not create account"}); return }
	// Create the account and its first session in one transaction. A failed
	// session insert must never leave an account that cannot be signed in to.
	tx,err:=s.db.BeginTx(r.Context(),nil)
	if err!=nil { writeJSON(w,500,map[string]string{"error":"Could not create account. Please try again."}); return }
	defer tx.Rollback()
	var user User
	err=tx.QueryRowContext(r.Context(),`INSERT INTO users(name,email,password_hash) VALUES($1,$2,$3) RETURNING id,name,email`,input.Name,input.Email,string(hash)).Scan(&user.ID,&user.Name,&user.Email)
	if err!=nil {
		var pgErr *pgconn.PgError
		if errors.As(err,&pgErr) && pgErr.Code=="23505" { writeJSON(w,409,map[string]string{"error":"An account with this email already exists. Sign in instead."}); return }
		log.Printf("registration database insert failed: %v",err)
		writeJSON(w,500,map[string]string{"error":"We could not create your account right now. Please try again."}); return
	}
	cookie,err:=s.createSessionCookie(r.Context(),tx,user.ID)
	if err!=nil { log.Printf("registration session creation failed: %v",err); writeJSON(w,500,map[string]string{"error":"We could not start your account session. Please try again."}); return }
	if err=tx.Commit(); err!=nil { log.Printf("registration transaction commit failed: %v",err); writeJSON(w,500,map[string]string{"error":"We could not finish creating your account. Please try again."}); return }
	http.SetCookie(w,cookie)
	writeJSON(w,201,user)
}

func (s *Server) login(w http.ResponseWriter,r *http.Request) {
	if r.Method!=http.MethodPost { w.Header().Set("Allow","POST"); writeJSON(w,405,map[string]string{"error":"Method not allowed"}); return }
	var input struct { Email string `json:"email"`; Password string `json:"password"` }
	if err:=decodeJSON(w,r,&input); err!=nil { writeJSON(w,400,map[string]string{"error":"Invalid request body"}); return }
	input.Email=strings.ToLower(strings.TrimSpace(input.Email))
	var user User; var hash string
	err:=s.db.QueryRowContext(r.Context(),`SELECT id,name,email,password_hash FROM users WHERE email=$1`,input.Email).Scan(&user.ID,&user.Name,&user.Email,&hash)
	if err!=nil||bcrypt.CompareHashAndPassword([]byte(hash),[]byte(input.Password))!=nil { writeJSON(w,401,map[string]string{"error":"Email or password is incorrect"}); return }
	if err:=s.createSession(w,r,user.ID); err!=nil { writeJSON(w,500,map[string]string{"error":"Could not start session"}); return }
	writeJSON(w,200,user)
}


const resetMessage = "If an account exists for that email, a reset code has been sent."

func (s *Server) forgotPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost { w.Header().Set("Allow", "POST"); writeJSON(w, 405, map[string]string{"error":"Method not allowed"}); return }
	var input struct { Email string `json:"email"` }
	if err := decodeJSON(w, r, &input); err != nil { writeJSON(w, 400, map[string]string{"error":"Invalid request body"}); return }
	email := strings.ToLower(strings.TrimSpace(input.Email))
	if !validEmail(email) { writeJSON(w, 200, map[string]string{"message":resetMessage}); return }
	secret := os.Getenv("RESET_CODE_SECRET")
	apiKey, from := os.Getenv("RESEND_API_KEY"), os.Getenv("EMAIL_FROM")
	if secret == "" || apiKey == "" || from == "" { writeJSON(w, 503, map[string]string{"error":"Password reset email is not configured yet. Please contact support."}); return }
	var userID int64
	err := s.db.QueryRowContext(r.Context(), "SELECT id FROM users WHERE email=$1", email).Scan(&userID)
	if err != nil { writeJSON(w, 200, map[string]string{"message":resetMessage}); return }
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil { writeJSON(w, 500, map[string]string{"error":"Could not generate reset code"}); return }
	code := fmt.Sprintf("%06d", n.Int64())
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil { writeJSON(w, 500, map[string]string{"error":"Could not start password reset"}); return }
	// Serialize reset requests per account so simultaneous requests cannot
	// bypass the one-minute cooldown or leave multiple valid codes.
	if _, err = tx.ExecContext(r.Context(), "SELECT pg_advisory_xact_lock($1)", userID); err == nil {
		var recent bool
		err = tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM password_resets WHERE user_id=$1 AND created_at > NOW() - INTERVAL '60 seconds')", userID).Scan(&recent)
		if err == nil && recent {
			_ = tx.Rollback()
			writeJSON(w, 200, map[string]string{"message":resetMessage})
			return
		}
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "UPDATE password_resets SET used_at=NOW() WHERE user_id=$1 AND used_at IS NULL", userID)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "INSERT INTO password_resets(user_id,code_hash,expires_at) VALUES($1,$2,NOW()+INTERVAL '10 minutes')", userID, resetCodeHash(secret,userID,code))
	}
	if err != nil { _ = tx.Rollback(); writeJSON(w, 500, map[string]string{"error":"Could not create reset code"}); return }
	if err = tx.Commit(); err != nil { writeJSON(w, 500, map[string]string{"error":"Could not create reset code"}); return }
	if err = s.sendResetEmail(r, apiKey, from, email, code); err != nil {
		_, _ = s.db.ExecContext(r.Context(), "UPDATE password_resets SET used_at=NOW() WHERE user_id=$1 AND used_at IS NULL", userID)
		log.Printf("password reset email delivery failed")
		writeJSON(w, 502, map[string]string{"error":"We could not send the reset email. Please try again shortly."})
		return
	}
	writeJSON(w, 200, map[string]string{"message":resetMessage})
}

func (s *Server) resetPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost { w.Header().Set("Allow", "POST"); writeJSON(w, 405, map[string]string{"error":"Method not allowed"}); return }
	var input struct { Email string `json:"email"`; Code string `json:"code"`; Password string `json:"password"` }
	if err := decodeJSON(w, r, &input); err != nil { writeJSON(w, 400, map[string]string{"error":"Invalid request body"}); return }
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	if !validEmail(input.Email) || len(input.Code) != 6 || !digitsOnly(input.Code) || len(input.Password) < 12 || len(input.Password) > 72 {
		writeJSON(w, 400, map[string]string{"error":"Enter your email, six-digit code, and a new password of at least 12 characters (maximum 72 bytes)."}); return
	}
	secret := os.Getenv("RESET_CODE_SECRET")
	if secret == "" { writeJSON(w, 503, map[string]string{"error":"Password reset is not configured yet."}); return }
	var userID int64
	if err := s.db.QueryRowContext(r.Context(), "SELECT id FROM users WHERE email=$1", input.Email).Scan(&userID); err != nil {
		writeJSON(w, 400, map[string]string{"error":"The code is invalid or has expired. Request a new one."}); return
	}

	// Lock the active reset row before checking the code. This makes failed
	// attempt counting and single-use consumption atomic under concurrent requests.
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil { writeJSON(w, 500, map[string]string{"error":"Could not update password"}); return }
	defer tx.Rollback()
	var resetID int64
	var storedHash string
	err = tx.QueryRowContext(r.Context(), `SELECT id,code_hash FROM password_resets
		WHERE user_id=$1 AND used_at IS NULL AND expires_at>NOW() AND attempts<5
		ORDER BY created_at DESC LIMIT 1 FOR UPDATE`, userID).Scan(&resetID, &storedHash)
	if err != nil { writeJSON(w, 400, map[string]string{"error":"The code is invalid or has expired. Request a new one."}); return }

	expected := resetCodeHash(secret, userID, input.Code)
	if !hmac.Equal([]byte(storedHash), []byte(expected)) {
		if _, err := tx.ExecContext(r.Context(), "UPDATE password_resets SET attempts=attempts+1 WHERE id=$1", resetID); err != nil {
			writeJSON(w, 500, map[string]string{"error":"Could not verify reset code"}); return
		}
		if err := tx.Commit(); err != nil { writeJSON(w, 500, map[string]string{"error":"Could not verify reset code"}); return }
		writeJSON(w, 400, map[string]string{"error":"The code is invalid or has expired. Request a new one."}); return
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil { writeJSON(w, 500, map[string]string{"error":"Could not update password"}); return }
	res, err := tx.ExecContext(r.Context(), "UPDATE password_resets SET used_at=NOW() WHERE id=$1 AND used_at IS NULL AND expires_at>NOW() AND attempts<5", resetID)
	if err == nil {
		var count int64
		count, err = res.RowsAffected()
		if err == nil && count == 0 { err = errors.New("reset code already used") }
	}
	if err == nil { _, err = tx.ExecContext(r.Context(), "UPDATE users SET password_hash=$1 WHERE id=$2", string(passwordHash), userID) }
	if err == nil { _, err = tx.ExecContext(r.Context(), "DELETE FROM sessions WHERE user_id=$1", userID) }
	if err == nil { _, err = tx.ExecContext(r.Context(), "UPDATE password_resets SET used_at=NOW() WHERE user_id=$1 AND used_at IS NULL", userID) }
	if err != nil { writeJSON(w, 400, map[string]string{"error":"The code is invalid or has expired. Request a new one."}); return }
	if err = tx.Commit(); err != nil { writeJSON(w, 500, map[string]string{"error":"Could not update password"}); return }
	clearSessionCookie(w)
	writeJSON(w, 200, map[string]string{"message":"Your password has been reset. Please sign in with your new password."})
}

func resetCodeHash(secret string, userID int64, code string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(strconv.FormatInt(userID,10) + ":" + code))
	return hex.EncodeToString(mac.Sum(nil))
}

func digitsOnly(value string) bool {
	if len(value)==0 { return false }
	for _, r := range value { if r<'0' || r>'9' { return false } }
	return true
}

func (s *Server) sendResetEmail(r *http.Request, apiKey, from, to, code string) error {
	payload := map[string]any{
		"from": from,
		"to": []string{to},
		"subject": "Your Ledger password reset code",
		"html": "<div style=\"font-family:Arial,sans-serif;max-width:520px;margin:auto;color:#17211b\"><h2>Reset your Ledger password</h2><p>Use this six-digit code to reset your password:</p><p style=\"font-size:32px;font-weight:700;letter-spacing:8px\">"+html.EscapeString(code)+"</p><p>This code expires in 10 minutes and can only be used once. If you did not request this, you can ignore this email.</p></div>",
	}
	body, err := json.Marshal(payload)
	if err != nil { return err }
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.resend.com/emails", strings.NewReader(string(body)))
	if err != nil { return err }
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil { return err }
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 { return fmt.Errorf("email provider returned status %d", resp.StatusCode) }
	return nil
}

func (s *Server) logout(w http.ResponseWriter,r *http.Request) {
	if r.Method!=http.MethodPost { w.Header().Set("Allow","POST"); writeJSON(w,405,map[string]string{"error":"Method not allowed"}); return }
	if cookie,err:=r.Cookie("finance_session"); err==nil { _,_=s.db.ExecContext(r.Context(),"DELETE FROM sessions WHERE token_hash=$1",hashToken(cookie.Value)) }
	clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) me(w http.ResponseWriter,r *http.Request) {
	if r.Method!=http.MethodGet { w.Header().Set("Allow","GET"); writeJSON(w,405,map[string]string{"error":"Method not allowed"}); return }
	user,_:=r.Context().Value(userContextKey).(User); writeJSON(w,200,user)
}

type sessionExecer interface {
	ExecContext(context.Context,string,...any) (sql.Result,error)
}

func (s *Server) createSessionCookie(ctx context.Context, execer sessionExecer, userID int64) (*http.Cookie,error) {
	raw:=make([]byte,32); if _,err:=rand.Read(raw);err!=nil{return nil,err}
	token:=hex.EncodeToString(raw); expires:=time.Now().Add(7*24*time.Hour)
	if _,err:=execer.ExecContext(ctx,`INSERT INTO sessions(user_id,token_hash,expires_at) VALUES($1,$2,$3)`,userID,hashToken(token),expires);err!=nil{return nil,err}
	return &http.Cookie{Name:"finance_session",Value:token,Path:"/",HttpOnly:true,Secure:os.Getenv("COOKIE_SECURE")!="false",SameSite:http.SameSiteLaxMode,Expires:expires,MaxAge:7*24*60*60},nil
}

func (s *Server) createSession(w http.ResponseWriter,r *http.Request,userID int64) error {
	cookie,err:=s.createSessionCookie(r.Context(),s.db,userID)
	if err!=nil{return err}
	http.SetCookie(w,cookie)
	return nil
}

func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w,&http.Cookie{Name:"finance_session",Value:"",Path:"/",HttpOnly:true,Secure:os.Getenv("COOKIE_SECURE")!="false",SameSite:http.SameSiteNoneMode,MaxAge:-1,Expires:time.Unix(1,0)})
}

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request) {
		cookie,err:=r.Cookie("finance_session"); if err!=nil { writeJSON(w,401,map[string]string{"error":"Please log in"}); return }
		var user User
		err=s.db.QueryRowContext(r.Context(),`SELECT u.id,u.name,u.email FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=$1 AND s.expires_at>NOW()`,hashToken(cookie.Value)).Scan(&user.ID,&user.Name,&user.Email)
		if err!=nil { clearSessionCookie(w); writeJSON(w,401,map[string]string{"error":"Session expired. Please log in again."}); return }
		next.ServeHTTP(w,r.WithContext(context.WithValue(r.Context(),userContextKey,user)))
	})
}

func (s *Server) summary(w http.ResponseWriter,r *http.Request) {
	if r.Method!=http.MethodGet { w.Header().Set("Allow","GET"); writeJSON(w,405,map[string]string{"error":"Method not allowed"}); return }
	user:=currentUser(r); var out Summary
	err:=s.db.QueryRowContext(r.Context(),`SELECT
		COALESCE(SUM(CASE WHEN kind='income' THEN amount * exchange_rate_to_kes ELSE -(amount * exchange_rate_to_kes) END),0),
		COALESCE(SUM(CASE WHEN kind='income' THEN amount * exchange_rate_to_kes ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN kind='expense' THEN amount * exchange_rate_to_kes ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN kind='income' AND TO_CHAR(date,'YYYY-MM')=TO_CHAR(CURRENT_DATE,'YYYY-MM') THEN amount * exchange_rate_to_kes ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN kind='expense' AND TO_CHAR(date,'YYYY-MM')=TO_CHAR(CURRENT_DATE,'YYYY-MM') THEN amount * exchange_rate_to_kes ELSE 0 END),0)
		FROM transactions WHERE user_id=$1`,user.ID).Scan(&out.Balance,&out.Income,&out.Expenses,&out.MonthlyIncome,&out.MonthlySpend)
	if err!=nil { writeJSON(w,500,map[string]string{"error":"Could not calculate summary"}); return }
	if out.Income>0 { out.SavingsRate=(out.Income-out.Expenses)/out.Income*100 }
	writeJSON(w,200,out)
}


func (s *Server) insights(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet { w.Header().Set("Allow", "GET"); writeJSON(w, 405, map[string]string{"error":"Method not allowed"}); return }
	month := r.URL.Query().Get("month")
	if month == "" { month = time.Now().Format("2006-01") }
	start, err := time.Parse("2006-01", month)
	if err != nil || start.Format("2006-01") != month { writeJSON(w, 400, map[string]string{"error":"month must use YYYY-MM format"}); return }
	end := start.AddDate(0, 1, 0)
	user := currentUser(r)
	out := Insights{Month: month, ByCategory: []CategorySpend{}, MonthlyTrend: []MonthTrend{}}
	err = s.db.QueryRowContext(r.Context(), `SELECT
		COALESCE(SUM(CASE WHEN kind='income' THEN amount * exchange_rate_to_kes ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN kind='expense' THEN amount * exchange_rate_to_kes ELSE 0 END),0)
		FROM transactions WHERE user_id=$1 AND date >= $2 AND date < $3`, user.ID, start, end).Scan(&out.Income, &out.Expenses)
	if err != nil { writeJSON(w, 500, map[string]string{"error":"Could not calculate insights"}); return }
	out.Net = out.Income - out.Expenses
	rows, err := s.db.QueryContext(r.Context(), `SELECT category, COALESCE(SUM(amount * exchange_rate_to_kes),0)
		FROM transactions WHERE user_id=$1 AND kind='expense' AND date >= $2 AND date < $3
		GROUP BY category ORDER BY SUM(amount * exchange_rate_to_kes) DESC, category ASC`, user.ID, start, end)
	if err != nil { writeJSON(w, 500, map[string]string{"error":"Could not load category spending"}); return }
	for rows.Next() {
		var item CategorySpend
		if err := rows.Scan(&item.Category, &item.Amount); err != nil { rows.Close(); writeJSON(w, 500, map[string]string{"error":"Could not read category spending"}); return }
		if out.Expenses > 0 { item.Share = item.Amount / out.Expenses * 100 }
		out.ByCategory = append(out.ByCategory, item)
	}
	if err := rows.Err(); err != nil { rows.Close(); writeJSON(w, 500, map[string]string{"error":"Could not read category spending"}); return }
	rows.Close()
	trendRows, err := s.db.QueryContext(r.Context(), `SELECT TO_CHAR(month_start,'YYYY-MM'),
		COALESCE(SUM(CASE WHEN kind='income' THEN amount * exchange_rate_to_kes ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN kind='expense' THEN amount * exchange_rate_to_kes ELSE 0 END),0)
		FROM (SELECT generate_series($2::date - INTERVAL '5 months', $2::date, INTERVAL '1 month')::date AS month_start) months
		LEFT JOIN transactions t ON t.user_id=$1 AND t.date >= month_start AND t.date < month_start + INTERVAL '1 month'
		GROUP BY month_start ORDER BY month_start`, user.ID, start)
	if err != nil { writeJSON(w, 500, map[string]string{"error":"Could not load monthly trend"}); return }
	defer trendRows.Close()
	for trendRows.Next() {
		var item MonthTrend
		if err := trendRows.Scan(&item.Month, &item.Income, &item.Expenses); err != nil { writeJSON(w, 500, map[string]string{"error":"Could not read monthly trend"}); return }
		out.MonthlyTrend = append(out.MonthlyTrend, item)
	}
	if err := trendRows.Err(); err != nil { writeJSON(w, 500, map[string]string{"error":"Could not read monthly trend"}); return }
	writeJSON(w, 200, out)
}

func (s *Server) budgets(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	switch r.Method {
	case http.MethodGet:
		month := r.URL.Query().Get("month")
		if month == "" { month = time.Now().Format("2006-01") }
		start, err := time.Parse("2006-01", month)
		if err != nil || start.Format("2006-01") != month { writeJSON(w, 400, map[string]string{"error":"month must use YYYY-MM format"}); return }
		rows, err := s.db.QueryContext(r.Context(), `SELECT b.id,b.category,TO_CHAR(b.month,'YYYY-MM'),b.amount,
			COALESCE(SUM(t.amount * t.exchange_rate_to_kes),0)
			FROM budgets b LEFT JOIN transactions t ON t.user_id=b.user_id AND t.category=b.category AND t.kind='expense' AND t.date >= b.month AND t.date < b.month + INTERVAL '1 month'
			WHERE b.user_id=$1 AND b.month=$2
			GROUP BY b.id,b.category,b.month,b.amount ORDER BY b.category`, user.ID, start)
		if err != nil { writeJSON(w, 500, map[string]string{"error":"Could not load budgets"}); return }
		defer rows.Close()
		items := []Budget{}
		for rows.Next() {
			var item Budget
			if err := rows.Scan(&item.ID,&item.Category,&item.Month,&item.Limit,&item.Spent); err != nil { writeJSON(w, 500, map[string]string{"error":"Could not read budgets"}); return }
			item.Remaining = item.Limit - item.Spent
			if item.Limit > 0 { item.Percent = item.Spent / item.Limit * 100 }
			items = append(items, item)
		}
		if err := rows.Err(); err != nil { writeJSON(w, 500, map[string]string{"error":"Could not read budgets"}); return }
		writeJSON(w, 200, items)
	case http.MethodPost:
		var input struct { Category string `json:"category"`; Month string `json:"month"`; Limit float64 `json:"limit"` }
		if err := decodeJSON(w, r, &input); err != nil { writeJSON(w, 400, map[string]string{"error":"Invalid request body"}); return }
		input.Category = strings.TrimSpace(input.Category)
		start, err := time.Parse("2006-01", input.Month)
		if err != nil || start.Format("2006-01") != input.Month || input.Category == "" || len(input.Category) > 80 || input.Limit <= 0 {
			writeJSON(w, 400, map[string]string{"error":"Provide a category, month in YYYY-MM format, and a positive budget limit"}); return
		}
		var item Budget
		err = s.db.QueryRowContext(r.Context(), `INSERT INTO budgets(user_id,category,month,amount)
			VALUES($1,$2,$3,$4)
			ON CONFLICT(user_id,category,month) DO UPDATE SET amount=EXCLUDED.amount,updated_at=NOW()
			RETURNING id,category,TO_CHAR(month,'YYYY-MM'),amount`, user.ID,input.Category,start,input.Limit).Scan(&item.ID,&item.Category,&item.Month,&item.Limit)
		if err != nil { writeJSON(w, 500, map[string]string{"error":"Could not save budget"}); return }
		item.Remaining = item.Limit
		writeJSON(w, 200, item)
	default:
		w.Header().Set("Allow", "GET, POST")
		writeJSON(w, 405, map[string]string{"error":"Method not allowed"})
	}
}

func (s *Server) budgetByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete { w.Header().Set("Allow", "DELETE"); writeJSON(w, 405, map[string]string{"error":"Method not allowed"}); return }
	id, err := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/api/budgets/"), 10, 64)
	if err != nil || id < 1 { writeJSON(w, 400, map[string]string{"error":"Invalid budget ID"}); return }
	user := currentUser(r)
	result, err := s.db.ExecContext(r.Context(), "DELETE FROM budgets WHERE id=$1 AND user_id=$2", id, user.ID)
	if err != nil { writeJSON(w, 500, map[string]string{"error":"Could not delete budget"}); return }
	count, _ := result.RowsAffected()
	if count == 0 { writeJSON(w, 404, map[string]string{"error":"Budget not found"}); return }
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) transactions(w http.ResponseWriter,r *http.Request) {
	user:=currentUser(r)
	switch r.Method {
	case http.MethodGet:
		limit,err:=parseLimit(r.URL.Query().Get("limit")); if err!=nil { writeJSON(w,400,map[string]string{"error":"limit must be between 1 and 100"}); return }
		offset,err:=parseOffset(r.URL.Query().Get("offset")); if err!=nil { writeJSON(w,400,map[string]string{"error":"offset must be a non-negative integer"}); return }
		rows,err:=s.db.QueryContext(r.Context(),`SELECT id,description,category,kind,amount,currency,exchange_rate_to_kes,amount*exchange_rate_to_kes,date,created_at FROM transactions WHERE user_id=$1 ORDER BY date DESC,id DESC LIMIT $2 OFFSET $3`,user.ID,limit,offset)
		if err!=nil { writeJSON(w,500,map[string]string{"error":"Could not load transactions"}); return }; defer rows.Close()
		items:=[]Transaction{}
		for rows.Next() { var t Transaction; if err:=rows.Scan(&t.ID,&t.Description,&t.Category,&t.Kind,&t.Amount,&t.Currency,&t.ExchangeRateToKES,&t.AmountKES,&t.Date,&t.CreatedAt);err!=nil { writeJSON(w,500,map[string]string{"error":"Could not read transactions"}); return }; t.Date=t.Date[:10]; items=append(items,t) }
		if err:=rows.Err();err!=nil { writeJSON(w,500,map[string]string{"error":"Could not read transactions"}); return }
		writeJSON(w,200,items)
	case http.MethodPost:
		var t Transaction
		if err:=decodeJSON(w,r,&t);err!=nil { writeJSON(w,400,map[string]string{"error":"Invalid JSON or unknown field"}); return }
		t.Description=strings.TrimSpace(t.Description); t.Category=strings.TrimSpace(t.Category)
		t.Currency=strings.ToUpper(strings.TrimSpace(t.Currency))
		if t.Currency=="" { t.Currency="KES" }
		if t.ExchangeRateToKES==0 && t.Currency=="KES" { t.ExchangeRateToKES=1 }
		date,err:=time.Parse("2006-01-02",t.Date)
		if t.Description==""||len(t.Description)>200||t.Category==""||len(t.Category)>80||t.Amount<=0||(t.Kind!="income"&&t.Kind!="expense")||!supportedCurrency(t.Currency)||t.ExchangeRateToKES<=0||(t.Currency=="KES"&&t.ExchangeRateToKES!=1)||err!=nil||date.Format("2006-01-02")!=t.Date {
			writeJSON(w,400,map[string]string{"error":"Provide a description, category, positive amount, valid type and date"}); return
		}
		err=s.db.QueryRowContext(r.Context(),`INSERT INTO transactions(user_id,description,category,kind,amount,currency,exchange_rate_to_kes,date) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id,created_at`,user.ID,t.Description,t.Category,t.Kind,t.Amount,t.Currency,t.ExchangeRateToKES,t.Date).Scan(&t.ID,&t.CreatedAt)
		if err!=nil { writeJSON(w,500,map[string]string{"error":"Could not save transaction"}); return }
		t.AmountKES=t.Amount*t.ExchangeRateToKES
		writeJSON(w,201,t)
	default: w.Header().Set("Allow","GET, POST"); writeJSON(w,405,map[string]string{"error":"Method not allowed"})
	}
}

func (s *Server) transactionByID(w http.ResponseWriter,r *http.Request) {
	if r.Method!=http.MethodDelete { w.Header().Set("Allow","DELETE"); writeJSON(w,405,map[string]string{"error":"Method not allowed"}); return }
	id,err:=strconv.ParseInt(strings.TrimPrefix(r.URL.Path,"/api/transactions/"),10,64)
	if err!=nil||id<1 { writeJSON(w,400,map[string]string{"error":"Invalid transaction ID"}); return }
	user:=currentUser(r)
	res,err:=s.db.ExecContext(r.Context(),"DELETE FROM transactions WHERE id=$1 AND user_id=$2",id,user.ID)
	if err!=nil { writeJSON(w,500,map[string]string{"error":"Could not delete transaction"}); return }
	n,_:=res.RowsAffected(); if n==0 { writeJSON(w,404,map[string]string{"error":"Transaction not found"}); return }
	w.WriteHeader(http.StatusNoContent)
}

func decodeJSON(w http.ResponseWriter,r *http.Request,dst any) error {
	decoder:=json.NewDecoder(http.MaxBytesReader(w,r.Body,1<<20)); decoder.DisallowUnknownFields()
	if err:=decoder.Decode(dst);err!=nil{return err}
	if err:=decoder.Decode(&struct{}{});err!=io.EOF{return errors.New("request must contain one JSON value")}
	return nil
}
func currentUser(r *http.Request) User { user,_:=r.Context().Value(userContextKey).(User); return user }
func hashToken(token string) string { sum:=sha256.Sum256([]byte(token)); return hex.EncodeToString(sum[:]) }
func validEmail(email string) bool { if len(email)<5||len(email)>254{return false}; at:=strings.LastIndex(email,"@"); return at>0&&strings.Contains(email[at+1:],".")&&!strings.ContainsAny(email," \t\r\n") }
func writeJSON(w http.ResponseWriter,status int,value any) { w.Header().Set("Content-Type","application/json; charset=utf-8"); w.Header().Set("X-Content-Type-Options","nosniff"); w.WriteHeader(status); _=json.NewEncoder(w).Encode(value) }
func parseLimit(raw string)(int,error){if raw==""{return 100,nil};n,err:=strconv.Atoi(raw);if err!=nil||n<1||n>100{return 0,errors.New("invalid limit")};return n,nil}
func parseOffset(raw string)(int,error){if raw==""{return 0,nil};n,err:=strconv.Atoi(raw);if err!=nil||n<0{return 0,errors.New("invalid offset")};return n,nil}
func env(key,fallback string)string{if v:=os.Getenv(key);v!=""{return v};return fallback}

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := strings.TrimRight(strings.TrimSpace(r.Header.Get("Origin")), "/")
		w.Header().Add("Vary", "Origin")
		if origin != "" {
			allowed := false
			// FRONTEND_ORIGIN remains supported for existing deployments. The
			// plural setting accepts a comma-separated list for Vercel aliases.
			for _, key := range []string{"FRONTEND_ORIGIN", "FRONTEND_ORIGINS"} {
				for _, candidate := range strings.Split(os.Getenv(key), ",") {
					candidate = strings.TrimRight(strings.TrimSpace(candidate), "/")
					if candidate != "" && origin == candidate {
						allowed = true
						break
					}
				}
				if allowed {
					break
				}
			}
			if !allowed {
				http.Error(w, "Origin not allowed", http.StatusForbidden)
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
		}
		if r.Method == http.MethodOptions {
			if origin == "" {
				http.Error(w, "Origin not allowed", http.StatusForbidden)
				return
			}
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			w.Header().Set("Access-Control-Allow-Methods", "GET,POST,DELETE,OPTIONS")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request) {
		w.Header().Set("X-Content-Type-Options","nosniff")
		w.Header().Set("X-Frame-Options","DENY")
		w.Header().Set("Referrer-Policy","no-referrer")
		w.Header().Set("Permissions-Policy","camera=(), microphone=(), geolocation=()")
		w.Header().Set("Content-Security-Policy","default-src 'none'; frame-ancestors 'none'")
		w.Header().Set("Cache-Control","no-store")
		next.ServeHTTP(w,r)
	})
}
