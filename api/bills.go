package main

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type BillReminder struct {
	ID int64 `json:"id"`
	Title string `json:"title"`
	Category string `json:"category"`
	Amount float64 `json:"amount"`
	Currency string `json:"currency"`
	DueDate string `json:"dueDate"`
	Status string `json:"status"`
	Notes string `json:"notes"`
	CreatedAt time.Time `json:"createdAt"`
}

func migrateBillReminders(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS bill_reminders (
		id BIGSERIAL PRIMARY KEY,
		user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		title VARCHAR(140) NOT NULL,
		category VARCHAR(80) NOT NULL DEFAULT 'Bills',
		amount NUMERIC(14,2) NOT NULL CHECK (amount > 0),
		currency VARCHAR(3) NOT NULL DEFAULT 'KES' CHECK (currency IN ('KES','USD','EUR','GBP')),
		due_date DATE NOT NULL,
		status VARCHAR(12) NOT NULL DEFAULT 'unpaid' CHECK (status IN ('unpaid','paid')),
		notes VARCHAR(500) NOT NULL DEFAULT '',
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`)
	if err != nil { return err }
	_, err = db.Exec(`CREATE INDEX IF NOT EXISTS bill_reminders_user_due_idx ON bill_reminders(user_id, status, due_date)`)
	return err
}

func (s *Server) bills(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	switch r.Method {
	case http.MethodGet:
		rows, err := s.db.QueryContext(r.Context(), `SELECT id,title,category,amount,currency,TO_CHAR(due_date,'YYYY-MM-DD'),status,notes,created_at
			FROM bill_reminders WHERE user_id=$1 ORDER BY CASE WHEN status='unpaid' THEN 0 ELSE 1 END, due_date ASC, id DESC`, user.ID)
		if err != nil { writeJSON(w,500,map[string]string{"error":"Could not load bill reminders"}); return }
		defer rows.Close()
		items := []BillReminder{}
		for rows.Next() {
			var item BillReminder
			if err := rows.Scan(&item.ID,&item.Title,&item.Category,&item.Amount,&item.Currency,&item.DueDate,&item.Status,&item.Notes,&item.CreatedAt); err != nil {
				writeJSON(w,500,map[string]string{"error":"Could not read bill reminders"}); return
			}
			items = append(items,item)
		}
		if err := rows.Err(); err != nil { writeJSON(w,500,map[string]string{"error":"Could not read bill reminders"}); return }
		writeJSON(w,200,items)
	case http.MethodPost:
		var input struct {
			Title string `json:"title"`
			Category string `json:"category"`
			Amount float64 `json:"amount"`
			Currency string `json:"currency"`
			DueDate string `json:"dueDate"`
			Notes string `json:"notes"`
		}
		if err := decodeJSON(w,r,&input); err != nil { writeJSON(w,400,map[string]string{"error":"Invalid request body"}); return }
		input.Title = strings.TrimSpace(input.Title)
		input.Category = strings.TrimSpace(input.Category)
		input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
		input.Notes = strings.TrimSpace(input.Notes)
		if input.Category == "" { input.Category = "Bills" }
		if input.Currency == "" { input.Currency = "KES" }
		due, err := time.Parse("2006-01-02",input.DueDate)
		if input.Title == "" || len(input.Title)>140 || len(input.Category)>80 || len(input.Notes)>500 || input.Amount<=0 || (input.Currency!="KES" && input.Currency!="USD" && input.Currency!="EUR" && input.Currency!="GBP") || err!=nil || due.Format("2006-01-02")!=input.DueDate {
			writeJSON(w,400,map[string]string{"error":"Provide a title, positive amount, supported currency and valid due date"}); return
		}
		var item BillReminder
		err = s.db.QueryRowContext(r.Context(),`INSERT INTO bill_reminders(user_id,title,category,amount,currency,due_date,notes)
			VALUES($1,$2,$3,$4,$5,$6,$7)
			RETURNING id,title,category,amount,currency,TO_CHAR(due_date,'YYYY-MM-DD'),status,notes,created_at`,
			user.ID,input.Title,input.Category,input.Amount,input.Currency,due,input.Notes).
			Scan(&item.ID,&item.Title,&item.Category,&item.Amount,&item.Currency,&item.DueDate,&item.Status,&item.Notes,&item.CreatedAt)
		if err != nil { writeJSON(w,500,map[string]string{"error":"Could not save bill reminder"}); return }
		writeJSON(w,201,item)
	default:
		w.Header().Set("Allow","GET, POST")
		writeJSON(w,405,map[string]string{"error":"Method not allowed"})
	}
}

func (s *Server) billByID(w http.ResponseWriter, r *http.Request) {
	raw := strings.Trim(strings.TrimPrefix(r.URL.Path,"/api/bills/"),"/")
	id, err := strconv.ParseInt(raw,10,64)
	if err != nil || id<1 { writeJSON(w,400,map[string]string{"error":"Invalid bill reminder ID"}); return }
	user := currentUser(r)
	switch r.Method {
	case http.MethodPatch:
		var input struct { Status string `json:"status"` }
		if err := decodeJSON(w,r,&input); err != nil { writeJSON(w,400,map[string]string{"error":"Invalid request body"}); return }
		input.Status = strings.ToLower(strings.TrimSpace(input.Status))
		if input.Status!="paid" && input.Status!="unpaid" { writeJSON(w,400,map[string]string{"error":"Status must be paid or unpaid"}); return }
		res, err := s.db.ExecContext(r.Context(),`UPDATE bill_reminders SET status=$1,updated_at=NOW() WHERE id=$2 AND user_id=$3`,input.Status,id,user.ID)
		if err != nil { writeJSON(w,500,map[string]string{"error":"Could not update bill reminder"}); return }
		n,_ := res.RowsAffected()
		if n==0 { writeJSON(w,404,map[string]string{"error":"Bill reminder not found"}); return }
		w.WriteHeader(http.StatusNoContent)
	case http.MethodDelete:
		res, err := s.db.ExecContext(r.Context(),`DELETE FROM bill_reminders WHERE id=$1 AND user_id=$2`,id,user.ID)
		if err != nil { writeJSON(w,500,map[string]string{"error":"Could not delete bill reminder"}); return }
		n,_ := res.RowsAffected()
		if n==0 { writeJSON(w,404,map[string]string{"error":"Bill reminder not found"}); return }
		w.WriteHeader(http.StatusNoContent)
	default:
		w.Header().Set("Allow","PATCH, DELETE")
		writeJSON(w,405,map[string]string{"error":"Method not allowed"})
	}
}

var _ = errors.Is
