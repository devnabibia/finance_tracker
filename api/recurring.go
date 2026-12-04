package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type RecurringSchedule struct {
	ID int64 `json:"id"`
	Description string `json:"description"`
	Category string `json:"category"`
	Kind string `json:"kind"`
	Amount float64 `json:"amount"`
	Frequency string `json:"frequency"`
	NextDue string `json:"nextDue"`
	Active bool `json:"active"`
	CreatedAt time.Time `json:"createdAt"`
}

func (s *Server) recurring(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	switch r.Method {
	case http.MethodGet:
		if err := s.processDueRecurring(r.Context(), user.ID); err != nil {
			writeJSON(w, 500, map[string]string{"error":"Could not process scheduled transactions"})
			return
		}
		rows, err := s.db.QueryContext(r.Context(), `SELECT id,description,category,kind,amount,frequency,TO_CHAR(next_due,'YYYY-MM-DD'),active,created_at FROM recurring_schedules WHERE user_id=$1 ORDER BY active DESC,next_due ASC,created_at DESC`, user.ID)
		if err != nil { writeJSON(w,500,map[string]string{"error":"Could not load recurring schedules"}); return }
		defer rows.Close()
		items := []RecurringSchedule{}
		for rows.Next() {
			var item RecurringSchedule
			if err := rows.Scan(&item.ID,&item.Description,&item.Category,&item.Kind,&item.Amount,&item.Frequency,&item.NextDue,&item.Active,&item.CreatedAt); err != nil {
				writeJSON(w,500,map[string]string{"error":"Could not read recurring schedules"}); return
			}
			items = append(items,item)
		}
		if err := rows.Err(); err != nil { writeJSON(w,500,map[string]string{"error":"Could not read recurring schedules"}); return }
		writeJSON(w,200,items)
	case http.MethodPost:
		var input struct {
			Description string `json:"description"`
			Category string `json:"category"`
			Kind string `json:"kind"`
			Amount float64 `json:"amount"`
			Frequency string `json:"frequency"`
			StartDate string `json:"startDate"`
		}
		if err := decodeJSON(w,r,&input); err != nil { writeJSON(w,400,map[string]string{"error":"Invalid request body"}); return }
		input.Description = strings.TrimSpace(input.Description)
		input.Category = strings.TrimSpace(input.Category)
		input.Kind = strings.ToLower(strings.TrimSpace(input.Kind))
		input.Frequency = strings.ToLower(strings.TrimSpace(input.Frequency))
		if input.Description=="" || len(input.Description)>200 || input.Category=="" || len(input.Category)>80 || (input.Kind!="income" && input.Kind!="expense") || input.Amount<=0 || (input.Frequency!="daily" && input.Frequency!="weekly" && input.Frequency!="monthly" && input.Frequency!="yearly") {
			writeJSON(w,400,map[string]string{"error":"Provide a description, category, valid type, positive amount and supported frequency"}); return
		}
		start, err := time.Parse("2006-01-02",input.StartDate)
		if err != nil || start.Format("2006-01-02")!=input.StartDate { writeJSON(w,400,map[string]string{"error":"Start date must use YYYY-MM-DD"}); return }
		var item RecurringSchedule
		err = s.db.QueryRowContext(r.Context(),`INSERT INTO recurring_schedules(user_id,description,category,kind,amount,frequency,next_due) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING id,description,category,kind,amount,frequency,TO_CHAR(next_due,'YYYY-MM-DD'),active,created_at`,user.ID,input.Description,input.Category,input.Kind,input.Amount,input.Frequency,start).Scan(&item.ID,&item.Description,&item.Category,&item.Kind,&item.Amount,&item.Frequency,&item.NextDue,&item.Active,&item.CreatedAt)
		if err != nil { writeJSON(w,500,map[string]string{"error":"Could not create recurring schedule"}); return }
		writeJSON(w,201,item)
	default:
		w.Header().Set("Allow","GET, POST")
		writeJSON(w,405,map[string]string{"error":"Method not allowed"})
	}
}

func (s *Server) recurringByID(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path,"/api/recurring/"),"/"),"/")
	id, err := strconv.ParseInt(parts[0],10,64)
	if err != nil || id < 1 { writeJSON(w,400,map[string]string{"error":"Invalid schedule ID"}); return }
	user := currentUser(r)
	if r.Method == http.MethodDelete {
		res,err := s.db.ExecContext(r.Context(),`UPDATE recurring_schedules SET active=FALSE WHERE id=$1 AND user_id=$2`,id,user.ID)
		if err != nil { writeJSON(w,500,map[string]string{"error":"Could not pause schedule"}); return }
		n,_ := res.RowsAffected(); if n==0 { writeJSON(w,404,map[string]string{"error":"Schedule not found"}); return }
		w.WriteHeader(http.StatusNoContent); return
	}
	if len(parts)==2 && parts[1]=="status" && r.Method==http.MethodPost {
		var input struct { Active bool `json:"active"` }
		if err:=decodeJSON(w,r,&input); err!=nil { writeJSON(w,400,map[string]string{"error":"Invalid request body"}); return }
		var item RecurringSchedule
		err:=s.db.QueryRowContext(r.Context(),`UPDATE recurring_schedules SET active=$1 WHERE id=$2 AND user_id=$3 RETURNING id,description,category,kind,amount,frequency,TO_CHAR(next_due,'YYYY-MM-DD'),active,created_at`,input.Active,id,user.ID).Scan(&item.ID,&item.Description,&item.Category,&item.Kind,&item.Amount,&item.Frequency,&item.NextDue,&item.Active,&item.CreatedAt)
		if errors.Is(err,sql.ErrNoRows) { writeJSON(w,404,map[string]string{"error":"Schedule not found"}); return }
		if err!=nil { writeJSON(w,500,map[string]string{"error":"Could not update schedule"}); return }
		writeJSON(w,200,item); return
	}
	w.Header().Set("Allow","GET, POST, DELETE")
	writeJSON(w,405,map[string]string{"error":"Method not allowed"})
}

// processDueRecurring runs due schedules. Occurrences have a unique (schedule,date)
// key so overlapping scheduler ticks cannot create duplicate ledger entries.
func (s *Server) processDueRecurring(ctx context.Context, userID int64) error {
	query := `SELECT id FROM recurring_schedules WHERE active=TRUE AND next_due<=CURRENT_DATE`
	args := []any{}
	if userID > 0 { query += " AND user_id=$1"; args = append(args,userID) }
	query += " ORDER BY next_due ASC LIMIT 500"
	rows,err := s.db.QueryContext(ctx,query,args...)
	if err != nil { return err }
	ids := []int64{}
	for rows.Next() { var id int64; if err:=rows.Scan(&id);err!=nil { rows.Close(); return err }; ids=append(ids,id) }
	if err:=rows.Err();err!=nil { rows.Close(); return err }
	rows.Close()
	for _,id := range ids {
		if err:=s.processRecurringSchedule(ctx,id);err!=nil { return err }
	}
	return nil
}

func (s *Server) processRecurringSchedule(ctx context.Context, id int64) error {
	tx,err := s.db.BeginTx(ctx,nil)
	if err!=nil { return err }
	defer tx.Rollback()
	var userID int64
	var description,category,kind,frequency string
	var amount float64
	var nextDue time.Time
	var active bool
	err=tx.QueryRowContext(ctx,`SELECT user_id,description,category,kind,amount,frequency,next_due,active FROM recurring_schedules WHERE id=$1 FOR UPDATE`,id).Scan(&userID,&description,&category,&kind,&amount,&frequency,&nextDue,&active)
	if errors.Is(err,sql.ErrNoRows) { return nil }
	if err!=nil { return err }
	if !active { return nil }
	var today time.Time
	if err=tx.QueryRowContext(ctx,"SELECT CURRENT_DATE").Scan(&today);err!=nil { return err }
	processed:=0
	for dateOnly(nextDue).Compare(dateOnly(today))<=0 && processed<366 {
		due:=dateOnly(nextDue)
		var insertedID int64
		err=tx.QueryRowContext(ctx,`INSERT INTO recurring_occurrences(schedule_id,due_date) VALUES($1,$2) ON CONFLICT(schedule_id,due_date) DO NOTHING RETURNING schedule_id`,id,due).Scan(&insertedID)
		if err==nil {
			var transactionID int64
			err=tx.QueryRowContext(ctx,`INSERT INTO transactions(user_id,description,category,kind,amount,date) VALUES($1,$2,$3,$4,$5,$6) RETURNING id`,userID,description,category,kind,amount,due).Scan(&transactionID)
			if err!=nil { return err }
			if _,err=tx.ExecContext(ctx,`UPDATE recurring_occurrences SET transaction_id=$1 WHERE schedule_id=$2 AND due_date=$3`,transactionID,id,due);err!=nil { return err }
		} else if !errors.Is(err,sql.ErrNoRows) { return err }
		nextDue=advanceRecurringDate(due,frequency)
		processed++
	}
	_,err=tx.ExecContext(ctx,`UPDATE recurring_schedules SET next_due=$1 WHERE id=$2`,dateOnly(nextDue),id)
	if err!=nil { return err }
	return tx.Commit()
}

func dateOnly(value time.Time) time.Time {
	return time.Date(value.Year(),value.Month(),value.Day(),0,0,0,0,time.UTC)
}

func advanceRecurringDate(value time.Time, frequency string) time.Time {
	switch frequency {
	case "daily": return value.AddDate(0,0,1)
	case "weekly": return value.AddDate(0,0,7)
	case "yearly":
		month,day:=value.Month(),value.Day()
		next:=time.Date(value.Year()+1,month,1,0,0,0,0,time.UTC)
		last:=time.Date(next.Year(),next.Month()+1,0,0,0,0,0,time.UTC).Day()
		if day>last { day=last }
		return time.Date(next.Year(),next.Month(),day,0,0,0,0,time.UTC)
	default:
		currentLast:=time.Date(value.Year(),value.Month()+1,0,0,0,0,0,time.UTC).Day()
		next:=time.Date(value.Year(),value.Month()+1,1,0,0,0,0,time.UTC)
		last:=time.Date(next.Year(),next.Month()+1,0,0,0,0,0,time.UTC).Day()
		day:=value.Day()
		if day==currentLast { day=last } else if day>last { day=last }
		return time.Date(next.Year(),next.Month(),day,0,0,0,0,time.UTC)
	}
}

func (s *Server) recurringScheduler() {
	ticker:=time.NewTicker(15*time.Minute)
	defer ticker.Stop()
	for {
		ctx,cancel:=context.WithTimeout(context.Background(),2*time.Minute)
		if err:=s.processDueRecurring(ctx,0);err!=nil { log.Printf("recurring scheduler: %v",err) }
		cancel()
		<-ticker.C
	}
}
