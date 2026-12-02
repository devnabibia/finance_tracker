package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Transaction struct {
	ID          int64     `json:"id"`
	Description string    `json:"description"`
	Category    string    `json:"category"`
	Kind        string    `json:"kind"`
	Amount      float64   `json:"amount"`
	Date        string    `json:"date"`
	CreatedAt   time.Time `json:"createdAt"`
}

type Summary struct {
	Balance       float64 `json:"balance"`
	Income        float64 `json:"income"`
	Expenses      float64 `json:"expenses"`
	SavingsRate   float64 `json:"savingsRate"`
	MonthlyIncome float64 `json:"monthlyIncome"`
	MonthlySpend  float64 `json:"monthlySpend"`
}

type Server struct{ db *sql.DB }

func main() {
	path := env("DATABASE_PATH", "./data/finance.db")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil { log.Fatal(err) }
	db, err := sql.Open("sqlite", path)
	if err != nil { log.Fatal(err) }
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil { log.Fatal(err) }
	if err := migrate(db); err != nil { log.Fatal(err) }
	if err := seed(db); err != nil { log.Fatal(err) }

	s := &Server{db: db}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", s.health)
	mux.HandleFunc("/api/summary", s.summary)
	mux.HandleFunc("/api/transactions", s.transactions)
	mux.HandleFunc("/api/transactions/", s.transactionByID)

	handler := cors(mux)
	addr := env("ADDR", ":8080")
	log.Printf("Finance API listening on %s", addr)
	server := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	log.Fatal(server.ListenAndServe())
}

func migrate(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS transactions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		description TEXT NOT NULL,
		category TEXT NOT NULL,
		kind TEXT NOT NULL CHECK(kind IN ('income','expense')),
		amount REAL NOT NULL CHECK(amount > 0),
		date TEXT NOT NULL,
		created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`)
	return err
}

func seed(db *sql.DB) error {
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM transactions").Scan(&count); err != nil { return err }
	if count > 0 { return nil }
	now := time.Now()
	samples := []Transaction{
		{Description:"Monthly salary",Category:"Salary",Kind:"income",Amount:85000,Date:now.Format("2006-01-02")},
		{Description:"Apartment rent",Category:"Housing",Kind:"expense",Amount:22000,Date:now.Format("2006-01-02")},
		{Description:"Groceries",Category:"Food",Kind:"expense",Amount:4800,Date:now.AddDate(0,0,-2).Format("2006-01-02")},
		{Description:"Freelance project",Category:"Freelance",Kind:"income",Amount:18000,Date:now.AddDate(0,0,-4).Format("2006-01-02")},
		{Description:"Transport",Category:"Transport",Kind:"expense",Amount:2500,Date:now.AddDate(0,0,-5).Format("2006-01-02")},
	}
	for _, t := range samples {
		if _, err := db.Exec("INSERT INTO transactions(description,category,kind,amount,date) VALUES(?,?,?,?,?)",t.Description,t.Category,t.Kind,t.Amount,t.Date); err != nil { return err }
	}
	return nil
}

func (s *Server) health(w http.ResponseWriter,r *http.Request) { if r.Method != http.MethodGet { w.Header().Set("Allow","GET"); jsonResponse(w,405,map[string]string{"error":"Method not allowed"}); return }; jsonResponse(w,200,map[string]string{"status":"ok"}) }

func (s *Server) summary(w http.ResponseWriter,r *http.Request) {
	if r.Method != http.MethodGet { w.Header().Set("Allow","GET"); jsonResponse(w,405,map[string]string{"error":"Method not allowed"}); return }
	var out Summary
	err := s.db.QueryRow(`SELECT
		COALESCE(SUM(CASE WHEN kind='income' THEN amount ELSE -amount END),0),
		COALESCE(SUM(CASE WHEN kind='income' THEN amount ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN kind='expense' THEN amount ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN kind='income' AND substr(date,1,7)=? THEN amount ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN kind='expense' AND substr(date,1,7)=? THEN amount ELSE 0 END),0)
		FROM transactions`,time.Now().Format("2006-01"),time.Now().Format("2006-01")).Scan(&out.Balance,&out.Income,&out.Expenses,&out.MonthlyIncome,&out.MonthlySpend)
	if err != nil { jsonResponse(w,500,map[string]string{"error":"Could not calculate summary"}); return }
	if out.Income > 0 { out.SavingsRate = (out.Income-out.Expenses)/out.Income*100 }
	jsonResponse(w,200,out)
}

func (s *Server) transactions(w http.ResponseWriter,r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		limit, err := parseLimit(r.URL.Query().Get("limit"))
		if err != nil { jsonResponse(w,400,map[string]string{"error":"limit must be between 1 and 100"}); return }
		offset, err := parseOffset(r.URL.Query().Get("offset"))
		if err != nil { jsonResponse(w,400,map[string]string{"error":"offset must be a non-negative integer"}); return }
		rows,err:=s.db.Query("SELECT id,description,category,kind,amount,date,created_at FROM transactions ORDER BY date DESC,id DESC LIMIT ? OFFSET ?",limit,offset)
		if err!=nil { jsonResponse(w,500,map[string]string{"error":"Could not load transactions"}); return }
		defer rows.Close()
		items:=[]Transaction{}
		for rows.Next(){ var t Transaction; var created string; if err:=rows.Scan(&t.ID,&t.Description,&t.Category,&t.Kind,&t.Amount,&t.Date,&created);err!=nil{jsonResponse(w,500,map[string]string{"error":"Could not read transactions"});return}; t.CreatedAt,_=time.Parse("2006-01-02 15:04:05",created); items=append(items,t) }
		if err:=rows.Err();err!=nil{jsonResponse(w,500,map[string]string{"error":"Could not read transactions"});return}
		jsonResponse(w,200,items)
	case http.MethodPost:
		var t Transaction
		decoder := json.NewDecoder(http.MaxBytesReader(w,r.Body,1<<20))
		decoder.DisallowUnknownFields()
		if err:=decoder.Decode(&t);err!=nil{jsonResponse(w,400,map[string]string{"error":"Invalid JSON or unknown field"});return}
		if err:=decoder.Decode(&struct{}{});err != io.EOF { jsonResponse(w,400,map[string]string{"error":"Request must contain a single JSON object"}); return }
		t.Description=strings.TrimSpace(t.Description); t.Category=strings.TrimSpace(t.Category)
		if t.Description==""||len(t.Description)>200||t.Category==""||len(t.Category)>80||t.Amount<=0|| (t.Kind!="income"&&t.Kind!="expense"){jsonResponse(w,400,map[string]string{"error":"Description, category, positive amount and valid type are required"});return}
		parsedDate,dateErr:=time.Parse("2006-01-02",t.Date);if dateErr!=nil||parsedDate.Format("2006-01-02")!=t.Date{jsonResponse(w,400,map[string]string{"error":"Date must be a valid date in YYYY-MM-DD format"});return}
		res,err:=s.db.Exec("INSERT INTO transactions(description,category,kind,amount,date) VALUES(?,?,?,?,?)",t.Description,t.Category,t.Kind,t.Amount,t.Date)
		if err!=nil{jsonResponse(w,500,map[string]string{"error":"Could not save transaction"});return}
		t.ID,err=res.LastInsertId(); if err != nil { jsonResponse(w,500,map[string]string{"error":"Could not identify saved transaction"}); return }; t.CreatedAt=time.Now().UTC(); jsonResponse(w,201,t)
	default:
		w.Header().Set("Allow","GET, POST"); jsonResponse(w,405,map[string]string{"error":"Method not allowed"})
	}
}

func (s *Server) transactionByID(w http.ResponseWriter,r *http.Request) {
	if r.Method!=http.MethodDelete{w.Header().Set("Allow","DELETE");jsonResponse(w,405,map[string]string{"error":"Method not allowed"});return}
	id,err:=strconv.ParseInt(strings.TrimPrefix(r.URL.Path,"/api/transactions/"),10,64)
	if err!=nil||id<1{jsonResponse(w,400,map[string]string{"error":"Invalid transaction ID"});return}
	res,err:=s.db.Exec("DELETE FROM transactions WHERE id=?",id)
	if err!=nil{jsonResponse(w,500,map[string]string{"error":"Could not delete transaction"});return}
	n,_:=res.RowsAffected();if n==0{jsonResponse(w,404,map[string]string{"error":"Transaction not found"});return}
	w.WriteHeader(http.StatusNoContent)
}

func jsonResponse(w http.ResponseWriter,status int,value any){w.Header().Set("Content-Type","application/json; charset=utf-8");w.Header().Set("X-Content-Type-Options","nosniff");w.WriteHeader(status);_ = json.NewEncoder(w).Encode(value)}
func parseLimit(raw string) (int, error) { if raw == "" { return 100, nil }; n, err := strconv.Atoi(raw); if err != nil || n < 1 || n > 100 { return 0, errors.New("invalid limit") }; return n, nil }
func parseOffset(raw string) (int, error) { if raw == "" { return 0, nil }; n, err := strconv.Atoi(raw); if err != nil || n < 0 { return 0, errors.New("invalid offset") }; return n, nil }
func env(key,fallback string)string{if v:=os.Getenv(key);v!=""{return v};return fallback}
func cors(next http.Handler)http.Handler{return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){origin:=r.Header.Get("Origin");allowed:=env("FRONTEND_ORIGIN","http://localhost:5173");w.Header().Add("Vary","Origin");if origin!="" && origin==allowed { w.Header().Set("Access-Control-Allow-Origin",allowed) };if r.Method==http.MethodOptions { if origin!="" && origin!=allowed { http.Error(w,"Origin not allowed",http.StatusForbidden); return };w.Header().Set("Access-Control-Allow-Headers","Content-Type");w.Header().Set("Access-Control-Allow-Methods","GET,POST,DELETE,OPTIONS");w.WriteHeader(http.StatusNoContent);return };next.ServeHTTP(w,r)})}
