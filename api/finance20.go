package main

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type SavingsGoal struct {
	ID int64 `json:"id"`
	Name string `json:"name"`
	Target float64 `json:"target"`
	Saved float64 `json:"saved"`
	TargetDate string `json:"targetDate,omitempty"`
	Progress float64 `json:"progress"`
	CreatedAt time.Time `json:"createdAt"`
}

type Debt struct {
	ID int64 `json:"id"`
	Name string `json:"name"`
	Creditor string `json:"creditor"`
	OriginalAmount float64 `json:"originalAmount"`
	Balance float64 `json:"balance"`
	DueDate string `json:"dueDate,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

func supportedCurrency(currency string) bool {
	switch currency {
	case "KES", "USD", "EUR", "GBP":
		return true
	default:
		return false
	}
}

func migrateFinance20(db *sql.DB) error {
	statements := []string{
		`ALTER TABLE transactions ADD COLUMN IF NOT EXISTS currency CHAR(3) NOT NULL DEFAULT 'KES'`,
		`ALTER TABLE transactions ADD COLUMN IF NOT EXISTS exchange_rate_to_kes NUMERIC(14,6) NOT NULL DEFAULT 1 CHECK(exchange_rate_to_kes > 0)`,
		`CREATE INDEX IF NOT EXISTS transactions_user_currency_date_idx ON transactions(user_id,currency,date DESC)`,
		`CREATE TABLE IF NOT EXISTS savings_goals (
			id BIGSERIAL PRIMARY KEY,
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			name VARCHAR(120) NOT NULL,
			target NUMERIC(14,2) NOT NULL CHECK(target > 0),
			saved NUMERIC(14,2) NOT NULL DEFAULT 0 CHECK(saved >= 0),
			target_date DATE,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE INDEX IF NOT EXISTS savings_goals_user_idx ON savings_goals(user_id,created_at DESC)`,
		`CREATE TABLE IF NOT EXISTS debts (
			id BIGSERIAL PRIMARY KEY,
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			name VARCHAR(120) NOT NULL,
			creditor VARCHAR(120) NOT NULL DEFAULT '',
			original_amount NUMERIC(14,2) NOT NULL CHECK(original_amount > 0),
			balance NUMERIC(14,2) NOT NULL CHECK(balance >= 0),
			due_date DATE,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE INDEX IF NOT EXISTS debts_user_idx ON debts(user_id,created_at DESC)`,
		`CREATE TABLE IF NOT EXISTS recurring_schedules (
			id BIGSERIAL PRIMARY KEY,
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			description VARCHAR(200) NOT NULL,
			category VARCHAR(80) NOT NULL,
			kind VARCHAR(10) NOT NULL CHECK(kind IN ('income','expense')),
			amount NUMERIC(14,2) NOT NULL CHECK(amount > 0),
			frequency VARCHAR(10) NOT NULL CHECK(frequency IN ('daily','weekly','monthly','yearly')),
			next_due DATE NOT NULL,
			active BOOLEAN NOT NULL DEFAULT TRUE,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE INDEX IF NOT EXISTS recurring_due_idx ON recurring_schedules(active,next_due)`,
		`CREATE TABLE IF NOT EXISTS assets (
			id BIGSERIAL PRIMARY KEY,
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			name VARCHAR(120) NOT NULL,
			category VARCHAR(40) NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE INDEX IF NOT EXISTS assets_user_idx ON assets(user_id,created_at DESC)`,
		`CREATE TABLE IF NOT EXISTS asset_valuations (
			id BIGSERIAL PRIMARY KEY,
			asset_id BIGINT NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
			value NUMERIC(14,2) NOT NULL CHECK(value >= 0),
			valuation_date DATE NOT NULL DEFAULT CURRENT_DATE,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			UNIQUE(asset_id,valuation_date)
		)`,
		`CREATE INDEX IF NOT EXISTS asset_valuations_latest_idx ON asset_valuations(asset_id,valuation_date DESC)`,
		`CREATE TABLE IF NOT EXISTS imported_transactions (
			id BIGSERIAL PRIMARY KEY,
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			provider VARCHAR(30) NOT NULL,
			external_ref VARCHAR(100) NOT NULL,
			transaction_id BIGINT REFERENCES transactions(id) ON DELETE SET NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			UNIQUE(user_id,provider,external_ref)
		)`,
		`CREATE TABLE IF NOT EXISTS recurring_occurrences (
			schedule_id BIGINT NOT NULL REFERENCES recurring_schedules(id) ON DELETE CASCADE,
			due_date DATE NOT NULL,
			transaction_id BIGINT REFERENCES transactions(id) ON DELETE SET NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			PRIMARY KEY(schedule_id,due_date)
		)`,
	}
	for _, stmt := range statements {
		if _, err := db.Exec(stmt); err != nil { return err }
	}
	return nil
}

func (s *Server) goals(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	switch r.Method {
	case http.MethodGet:
		rows, err := s.db.QueryContext(r.Context(), `SELECT id,name,target,saved,COALESCE(TO_CHAR(target_date,'YYYY-MM-DD'),''),created_at FROM savings_goals WHERE user_id=$1 ORDER BY created_at DESC`, user.ID)
		if err != nil { writeJSON(w,500,map[string]string{"error":"Could not load savings goals"}); return }
		defer rows.Close()
		items := []SavingsGoal{}
		for rows.Next() {
			var item SavingsGoal
			if err := rows.Scan(&item.ID,&item.Name,&item.Target,&item.Saved,&item.TargetDate,&item.CreatedAt); err != nil { writeJSON(w,500,map[string]string{"error":"Could not read savings goals"}); return }
			if item.Target > 0 { item.Progress = item.Saved / item.Target * 100 }
			items = append(items,item)
		}
		if err := rows.Err(); err != nil { writeJSON(w,500,map[string]string{"error":"Could not read savings goals"}); return }
		writeJSON(w,200,items)
	case http.MethodPost:
		var input struct { Name string `json:"name"`; Target float64 `json:"target"`; Saved float64 `json:"saved"`; TargetDate string `json:"targetDate"` }
		if err := decodeJSON(w,r,&input); err != nil { writeJSON(w,400,map[string]string{"error":"Invalid request body"}); return }
		input.Name = strings.TrimSpace(input.Name)
		if input.Name == "" || len(input.Name)>120 || input.Target<=0 || input.Saved<0 || input.Saved>input.Target { writeJSON(w,400,map[string]string{"error":"Provide a name, positive target, and saved amount between zero and the target"}); return }
		var targetDate any
		if input.TargetDate!="" { d,err:=time.Parse("2006-01-02",input.TargetDate); if err!=nil || d.Format("2006-01-02")!=input.TargetDate { writeJSON(w,400,map[string]string{"error":"Target date must use YYYY-MM-DD"}); return }; targetDate=d }
		var item SavingsGoal
		err:=s.db.QueryRowContext(r.Context(),`INSERT INTO savings_goals(user_id,name,target,saved,target_date) VALUES($1,$2,$3,$4,$5) RETURNING id,name,target,saved,COALESCE(TO_CHAR(target_date,'YYYY-MM-DD'),''),created_at`,user.ID,input.Name,input.Target,input.Saved,targetDate).Scan(&item.ID,&item.Name,&item.Target,&item.Saved,&item.TargetDate,&item.CreatedAt)
		if err!=nil { writeJSON(w,500,map[string]string{"error":"Could not create savings goal"}); return }
		item.Progress=item.Saved/item.Target*100
		writeJSON(w,201,item)
	default:
		w.Header().Set("Allow","GET, POST"); writeJSON(w,405,map[string]string{"error":"Method not allowed"})
	}
}

func (s *Server) goalByID(w http.ResponseWriter, r *http.Request) {
	parts:=strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path,"/api/goals/"),"/"),"/")
	id,err:=strconv.ParseInt(parts[0],10,64)
	if err!=nil || id<1 { writeJSON(w,400,map[string]string{"error":"Invalid goal ID"}); return }
	user:=currentUser(r)
	if len(parts)==2 && parts[1]=="contributions" && r.Method==http.MethodPost {
		var input struct { Amount float64 `json:"amount"` }
		if err:=decodeJSON(w,r,&input); err!=nil || input.Amount<=0 { writeJSON(w,400,map[string]string{"error":"Enter a positive contribution amount"}); return }
		var item SavingsGoal
		err:=s.db.QueryRowContext(r.Context(),`UPDATE savings_goals SET saved=saved+$1 WHERE id=$2 AND user_id=$3 AND saved+$1<=target RETURNING id,name,target,saved,COALESCE(TO_CHAR(target_date,'YYYY-MM-DD'),''),created_at`,input.Amount,id,user.ID).Scan(&item.ID,&item.Name,&item.Target,&item.Saved,&item.TargetDate,&item.CreatedAt)
		if err!=nil { writeJSON(w,409,map[string]string{"error":"Goal not found or contribution exceeds the remaining target"}); return }
		item.Progress=item.Saved/item.Target*100
		writeJSON(w,200,item); return
	}
	if r.Method!=http.MethodDelete { w.Header().Set("Allow","DELETE, POST"); writeJSON(w,405,map[string]string{"error":"Method not allowed"}); return }
	res,err:=s.db.ExecContext(r.Context(),"DELETE FROM savings_goals WHERE id=$1 AND user_id=$2",id,user.ID)
	if err!=nil { writeJSON(w,500,map[string]string{"error":"Could not delete goal"}); return }
	n,_:=res.RowsAffected(); if n==0 { writeJSON(w,404,map[string]string{"error":"Goal not found"}); return }
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) debts(w http.ResponseWriter, r *http.Request) {
	user:=currentUser(r)
	switch r.Method {
	case http.MethodGet:
		rows,err:=s.db.QueryContext(r.Context(),`SELECT id,name,creditor,original_amount,balance,COALESCE(TO_CHAR(due_date,'YYYY-MM-DD'),''),created_at FROM debts WHERE user_id=$1 ORDER BY created_at DESC`,user.ID)
		if err!=nil { writeJSON(w,500,map[string]string{"error":"Could not load debts"}); return }; defer rows.Close()
		items:=[]Debt{}
		for rows.Next() { var item Debt; if err:=rows.Scan(&item.ID,&item.Name,&item.Creditor,&item.OriginalAmount,&item.Balance,&item.DueDate,&item.CreatedAt);err!=nil { writeJSON(w,500,map[string]string{"error":"Could not read debts"}); return }; items=append(items,item) }
		if err:=rows.Err();err!=nil { writeJSON(w,500,map[string]string{"error":"Could not read debts"}); return }
		writeJSON(w,200,items)
	case http.MethodPost:
		var input struct { Name string `json:"name"`; Creditor string `json:"creditor"`; Amount float64 `json:"amount"`; DueDate string `json:"dueDate"` }
		if err:=decodeJSON(w,r,&input);err!=nil { writeJSON(w,400,map[string]string{"error":"Invalid request body"}); return }
		input.Name=strings.TrimSpace(input.Name); input.Creditor=strings.TrimSpace(input.Creditor)
		if input.Name=="" || len(input.Name)>120 || len(input.Creditor)>120 || input.Amount<=0 { writeJSON(w,400,map[string]string{"error":"Provide a debt name and positive amount"}); return }
		var dueDate any
		if input.DueDate!="" { d,err:=time.Parse("2006-01-02",input.DueDate); if err!=nil || d.Format("2006-01-02")!=input.DueDate { writeJSON(w,400,map[string]string{"error":"Due date must use YYYY-MM-DD"}); return }; dueDate=d }
		var item Debt
		err:=s.db.QueryRowContext(r.Context(),`INSERT INTO debts(user_id,name,creditor,original_amount,balance,due_date) VALUES($1,$2,$3,$4,$4,$5) RETURNING id,name,creditor,original_amount,balance,COALESCE(TO_CHAR(due_date,'YYYY-MM-DD'),''),created_at`,user.ID,input.Name,input.Creditor,input.Amount,dueDate).Scan(&item.ID,&item.Name,&item.Creditor,&item.OriginalAmount,&item.Balance,&item.DueDate,&item.CreatedAt)
		if err!=nil { writeJSON(w,500,map[string]string{"error":"Could not create debt"}); return }
		writeJSON(w,201,item)
	default:
		w.Header().Set("Allow","GET, POST"); writeJSON(w,405,map[string]string{"error":"Method not allowed"})
	}
}

func (s *Server) debtByID(w http.ResponseWriter, r *http.Request) {
	parts:=strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path,"/api/debts/"),"/"),"/")
	id,err:=strconv.ParseInt(parts[0],10,64)
	if err!=nil || id<1 { writeJSON(w,400,map[string]string{"error":"Invalid debt ID"}); return }
	user:=currentUser(r)
	if len(parts)==2 && parts[1]=="payments" && r.Method==http.MethodPost {
		var input struct { Amount float64 `json:"amount"` }
		if err:=decodeJSON(w,r,&input);err!=nil || input.Amount<=0 { writeJSON(w,400,map[string]string{"error":"Enter a positive repayment amount"}); return }
		tx,err:=s.db.BeginTx(r.Context(),nil)
		if err!=nil { writeJSON(w,500,map[string]string{"error":"Could not record repayment"}); return }
		var item Debt
		err=tx.QueryRowContext(r.Context(),`UPDATE debts SET balance=balance-$1 WHERE id=$2 AND user_id=$3 AND balance>=$1 RETURNING id,name,creditor,original_amount,balance,COALESCE(TO_CHAR(due_date,'YYYY-MM-DD'),''),created_at`,input.Amount,id,user.ID).Scan(&item.ID,&item.Name,&item.Creditor,&item.OriginalAmount,&item.Balance,&item.DueDate,&item.CreatedAt)
		if err==nil { _,err=tx.ExecContext(r.Context(),`INSERT INTO transactions(user_id,description,category,kind,amount,date) VALUES($1,$2,'Debt repayment','expense',$3,CURRENT_DATE)`,user.ID,"Debt repayment: "+item.Name,input.Amount) }
		if err!=nil { _=tx.Rollback(); writeJSON(w,409,map[string]string{"error":"Debt not found or repayment exceeds the outstanding balance"}); return }
		if err=tx.Commit();err!=nil { writeJSON(w,500,map[string]string{"error":"Could not save repayment"}); return }
		writeJSON(w,200,item); return
	}
	if r.Method!=http.MethodDelete { w.Header().Set("Allow","DELETE, POST"); writeJSON(w,405,map[string]string{"error":"Method not allowed"}); return }
	res,err:=s.db.ExecContext(r.Context(),"DELETE FROM debts WHERE id=$1 AND user_id=$2",id,user.ID)
	if err!=nil { writeJSON(w,500,map[string]string{"error":"Could not delete debt"}); return }
	n,_:=res.RowsAffected(); if n==0 { writeJSON(w,404,map[string]string{"error":"Debt not found"}); return }
	w.WriteHeader(http.StatusNoContent)
}
