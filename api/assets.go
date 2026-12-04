package main

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type Asset struct {
	ID int64 `json:"id"`
	Name string `json:"name"`
	Category string `json:"category"`
	CurrentValue float64 `json:"currentValue"`
	ValuationDate string `json:"valuationDate"`
	CreatedAt time.Time `json:"createdAt"`
}

type NetWorthSummary struct {
	CashPosition float64 `json:"cashPosition"`
	Assets float64 `json:"assets"`
	Liabilities float64 `json:"liabilities"`
	NetWorth float64 `json:"netWorth"`
	AssetCount int `json:"assetCount"`
	DebtCount int `json:"debtCount"`
}

var assetCategories = map[string]bool{
	"property":true,"vehicle":true,"investment":true,"equipment":true,"other":true,
}

func (s *Server) assets(w http.ResponseWriter,r *http.Request) {
	user:=currentUser(r)
	switch r.Method {
	case http.MethodGet:
		rows,err:=s.db.QueryContext(r.Context(),`SELECT a.id,a.name,a.category,COALESCE(v.value,0),COALESCE(TO_CHAR(v.valuation_date,'YYYY-MM-DD'),''),a.created_at FROM assets a LEFT JOIN LATERAL (SELECT value,valuation_date FROM asset_valuations WHERE asset_id=a.id ORDER BY valuation_date DESC,id DESC LIMIT 1) v ON TRUE WHERE a.user_id=$1 ORDER BY a.created_at DESC`,user.ID)
		if err!=nil { writeJSON(w,500,map[string]string{"error":"Could not load assets"}); return }
		defer rows.Close()
		items:=[]Asset{}
		for rows.Next() { var item Asset; if err:=rows.Scan(&item.ID,&item.Name,&item.Category,&item.CurrentValue,&item.ValuationDate,&item.CreatedAt);err!=nil { writeJSON(w,500,map[string]string{"error":"Could not read assets"}); return }; items=append(items,item) }
		if err:=rows.Err();err!=nil { writeJSON(w,500,map[string]string{"error":"Could not read assets"}); return }
		writeJSON(w,200,items)
	case http.MethodPost:
		var input struct { Name string `json:"name"`; Category string `json:"category"`; Value float64 `json:"value"`; ValuationDate string `json:"valuationDate"` }
		if err:=decodeJSON(w,r,&input);err!=nil { writeJSON(w,400,map[string]string{"error":"Invalid request body"}); return }
		input.Name=strings.TrimSpace(input.Name); input.Category=strings.ToLower(strings.TrimSpace(input.Category))
		if input.Name=="" || len(input.Name)>120 || !assetCategories[input.Category] || input.Value<0 { writeJSON(w,400,map[string]string{"error":"Provide an asset name, supported category and non-negative value"}); return }
		date,err:=parseOptionalDate(input.ValuationDate)
		if err!=nil { writeJSON(w,400,map[string]string{"error":"Valuation date must use YYYY-MM-DD"}); return }
		tx,err:=s.db.BeginTx(r.Context(),nil)
		if err!=nil { writeJSON(w,500,map[string]string{"error":"Could not create asset"}); return }
		defer tx.Rollback()
		var item Asset
		err=tx.QueryRowContext(r.Context(),`INSERT INTO assets(user_id,name,category) VALUES($1,$2,$3) RETURNING id,name,category,created_at`,user.ID,input.Name,input.Category).Scan(&item.ID,&item.Name,&item.Category,&item.CreatedAt)
		if err==nil { _,err=tx.ExecContext(r.Context(),`INSERT INTO asset_valuations(asset_id,value,valuation_date) VALUES($1,$2,$3)`,item.ID,input.Value,date) }
		if err!=nil { writeJSON(w,500,map[string]string{"error":"Could not save asset valuation"}); return }
		if err=tx.Commit();err!=nil { writeJSON(w,500,map[string]string{"error":"Could not save asset"}); return }
		item.CurrentValue=input.Value; item.ValuationDate=date.Format("2006-01-02")
		writeJSON(w,201,item)
	default:
		w.Header().Set("Allow","GET, POST"); writeJSON(w,405,map[string]string{"error":"Method not allowed"})
	}
}

func (s *Server) assetByID(w http.ResponseWriter,r *http.Request) {
	parts:=strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path,"/api/assets/"),"/"),"/")
	id,err:=strconv.ParseInt(parts[0],10,64)
	if err!=nil || id<1 { writeJSON(w,400,map[string]string{"error":"Invalid asset ID"}); return }
	user:=currentUser(r)
	if len(parts)==2 && parts[1]=="valuations" && r.Method==http.MethodPost {
		var input struct { Value float64 `json:"value"`; Date string `json:"date"` }
		if err:=decodeJSON(w,r,&input);err!=nil || input.Value<0 { writeJSON(w,400,map[string]string{"error":"Enter a non-negative valuation"}); return }
		date,err:=parseOptionalDate(input.Date)
		if err!=nil { writeJSON(w,400,map[string]string{"error":"Valuation date must use YYYY-MM-DD"}); return }
		tx,err:=s.db.BeginTx(r.Context(),nil)
		if err!=nil { writeJSON(w,500,map[string]string{"error":"Could not update valuation"}); return }
		defer tx.Rollback()
		var exists bool
		err=tx.QueryRowContext(r.Context(),`SELECT EXISTS(SELECT 1 FROM assets WHERE id=$1 AND user_id=$2)`,id,user.ID).Scan(&exists)
		if err!=nil { writeJSON(w,500,map[string]string{"error":"Could not verify asset"}); return }
		if !exists { writeJSON(w,404,map[string]string{"error":"Asset not found"}); return }
		_,err=tx.ExecContext(r.Context(),`INSERT INTO asset_valuations(asset_id,value,valuation_date) VALUES($1,$2,$3) ON CONFLICT(asset_id,valuation_date) DO UPDATE SET value=EXCLUDED.value`,id,input.Value,date)
		if err!=nil { writeJSON(w,500,map[string]string{"error":"Could not save valuation"}); return }
		var item Asset
		err=tx.QueryRowContext(r.Context(),`SELECT a.id,a.name,a.category,v.value,TO_CHAR(v.valuation_date,'YYYY-MM-DD'),a.created_at FROM assets a JOIN LATERAL (SELECT value,valuation_date FROM asset_valuations WHERE asset_id=a.id ORDER BY valuation_date DESC,id DESC LIMIT 1) v ON TRUE WHERE a.id=$1 AND a.user_id=$2`,id,user.ID).Scan(&item.ID,&item.Name,&item.Category,&item.CurrentValue,&item.ValuationDate,&item.CreatedAt)
		if err!=nil { writeJSON(w,500,map[string]string{"error":"Could not load updated asset"}); return }
		if err=tx.Commit();err!=nil { writeJSON(w,500,map[string]string{"error":"Could not save valuation"}); return }
		writeJSON(w,200,item); return
	}
	if r.Method!=http.MethodDelete { w.Header().Set("Allow","DELETE, POST"); writeJSON(w,405,map[string]string{"error":"Method not allowed"}); return }
	res,err:=s.db.ExecContext(r.Context(),`DELETE FROM assets WHERE id=$1 AND user_id=$2`,id,user.ID)
	if err!=nil { writeJSON(w,500,map[string]string{"error":"Could not delete asset"}); return }
	n,_:=res.RowsAffected(); if n==0 { writeJSON(w,404,map[string]string{"error":"Asset not found"}); return }
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) netWorth(w http.ResponseWriter,r *http.Request) {
	if r.Method!=http.MethodGet { w.Header().Set("Allow","GET"); writeJSON(w,405,map[string]string{"error":"Method not allowed"}); return }
	user:=currentUser(r)
	var item NetWorthSummary
	err:=s.db.QueryRowContext(r.Context(),`SELECT COALESCE(SUM(CASE WHEN kind='income' THEN amount * exchange_rate_to_kes ELSE -(amount * exchange_rate_to_kes) END),0) FROM transactions WHERE user_id=$1`,user.ID).Scan(&item.CashPosition)
	if err==nil { err=s.db.QueryRowContext(r.Context(),`SELECT COALESCE(SUM(latest.value),0),COUNT(*) FROM assets a LEFT JOIN LATERAL (SELECT value FROM asset_valuations WHERE asset_id=a.id ORDER BY valuation_date DESC,id DESC LIMIT 1) latest ON TRUE WHERE a.user_id=$1`,user.ID).Scan(&item.Assets,&item.AssetCount) }
	if err==nil { err=s.db.QueryRowContext(r.Context(),`SELECT COALESCE(SUM(balance),0),COUNT(*) FROM debts WHERE user_id=$1 AND balance>0`,user.ID).Scan(&item.Liabilities,&item.DebtCount) }
	if err!=nil { writeJSON(w,500,map[string]string{"error":"Could not calculate net worth"}); return }
	item.NetWorth=item.CashPosition+item.Assets-item.Liabilities
	writeJSON(w,200,item)
}

func parseOptionalDate(value string) (time.Time,error) {
	if strings.TrimSpace(value)=="" { return time.Now().UTC().Truncate(24*time.Hour),nil }
	parsed,err:=time.Parse("2006-01-02",value)
	if err!=nil || parsed.Format("2006-01-02")!=value { return time.Time{},errors.New("invalid date") }
	return parsed,nil
}

