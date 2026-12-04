package main

import (
	"database/sql"
	"encoding/csv"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type mpesaRow struct {
	reference string
	date time.Time
	description string
	kind string
	amount float64
}

func (s *Server) importMPesa(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost { w.Header().Set("Allow","POST"); writeJSON(w,405,map[string]string{"error":"Method not allowed"}); return }
	r.Body = http.MaxBytesReader(w,r.Body,6<<20)
	if err:=r.ParseMultipartForm(6<<20);err!=nil { writeJSON(w,400,map[string]string{"error":"Upload a CSV statement smaller than 6 MB"}); return }
	if r.MultipartForm!=nil { defer r.MultipartForm.RemoveAll() }
	file,_,err:=r.FormFile("file")
	if err!=nil { writeJSON(w,400,map[string]string{"error":"Choose an M-Pesa CSV statement to import"}); return }
	defer file.Close()
	reader:=csv.NewReader(io.LimitReader(file,5<<20))
	reader.FieldsPerRecord=-1
	header,err:=reader.Read()
	if err!=nil { writeJSON(w,400,map[string]string{"error":"The CSV file is empty or unreadable"}); return }
	columns:=map[string]int{}
	for i,name:=range header { columns[normalizeCSVHeader(name)]=i }
	refCol:=findCSVColumn(columns,"receiptno","receiptnumber","transactionid","reference")
	dateCol:=findCSVColumn(columns,"completiontime","transactiondate","date","transactiontime")
	detailsCol:=findCSVColumn(columns,"details","description","transactiondetails")
	paidCol:=findCSVColumn(columns,"paidin","paidinksh","moneyin")
	withdrawnCol:=findCSVColumn(columns,"withdrawn","withdrawnksh","moneyout")
	statusCol:=findCSVColumn(columns,"transactionstatus","status")
	if refCol<0 || dateCol<0 || detailsCol<0 || paidCol<0 || withdrawnCol<0 {
		writeJSON(w,400,map[string]string{"error":"Unsupported statement format. Expected Receipt No., Completion Time, Details, Paid In and Withdrawn columns."}); return
	}

	parsed:=[]mpesaRow{}
	skipped:=0
	for {
		record,readErr:=reader.Read()
		if errors.Is(readErr,io.EOF) { break }
		if readErr!=nil { writeJSON(w,400,map[string]string{"error":"The CSV contains a malformed row"}); return }
		if len(parsed)+skipped>=5000 { writeJSON(w,400,map[string]string{"error":"A statement can contain at most 5,000 rows per import"}); return }
		get:=func(index int) string { if index<0 || index>=len(record) { return "" }; return strings.TrimSpace(record[index]) }
		status:=strings.ToLower(get(statusCol))
		if status!="" && !strings.Contains(status,"complet") && !strings.Contains(status,"success") { skipped++; continue }
		ref:=get(refCol)
		date,ok:=parseMPesaDate(get(dateCol))
		paid,paidOK:=parseStatementAmount(get(paidCol))
		withdrawn,withdrawnOK:=parseStatementAmount(get(withdrawnCol))
		description:=get(detailsCol)
		if ref=="" || !ok || !paidOK || !withdrawnOK || description=="" { skipped++; continue }
		kind,amount:="income",paid
		if withdrawn>0 && paid==0 { kind,amount="expense",withdrawn }
		if amount<=0 || (paid>0 && withdrawn>0) { skipped++; continue }
		parsed=append(parsed,mpesaRow{reference:ref,date:date,description:description,kind:kind,amount:amount})
	}

	user:=currentUser(r)
	tx,err:=s.db.BeginTx(r.Context(),nil)
	if err!=nil { writeJSON(w,500,map[string]string{"error":"Could not start statement import"}); return }
	defer tx.Rollback()
	imported,duplicates:=0,0
	for _,item:=range parsed {
		var marker int64
		err=tx.QueryRowContext(r.Context(),`INSERT INTO imported_transactions(user_id,provider,external_ref) VALUES($1,'mpesa',$2) ON CONFLICT(user_id,provider,external_ref) DO NOTHING RETURNING id`,user.ID,item.reference).Scan(&marker)
		if errors.Is(err,sql.ErrNoRows) { duplicates++; continue }
		if err!=nil { writeJSON(w,500,map[string]string{"error":"Could not register an imported transaction"}); return }
		category:=categorizeMPesa(item.description,item.kind)
		var transactionID int64
		err=tx.QueryRowContext(r.Context(),`INSERT INTO transactions(user_id,description,category,kind,amount,date) VALUES($1,$2,$3,$4,$5,$6) RETURNING id`,user.ID,item.description,category,item.kind,item.amount,item.date.Format("2006-01-02")).Scan(&transactionID)
		if err!=nil { writeJSON(w,500,map[string]string{"error":"Could not save imported transactions"}); return }
		if _,err=tx.ExecContext(r.Context(),`UPDATE imported_transactions SET transaction_id=$1 WHERE id=$2`,transactionID,marker);err!=nil { writeJSON(w,500,map[string]string{"error":"Could not link imported transaction"}); return }
		imported++
	}
	if err=tx.Commit();err!=nil { writeJSON(w,500,map[string]string{"error":"Could not complete statement import"}); return }
	writeJSON(w,200,map[string]int{"imported":imported,"duplicates":duplicates,"skipped":skipped})
}

func normalizeCSVHeader(value string) string {
	value = strings.TrimPrefix(strings.TrimSpace(value), string([]byte{0xEF,0xBB,0xBF}))
	return strings.Map(func(r rune) rune {
		if r>='a' && r<='z' || r>='A' && r<='Z' || r>='0' && r<='9' { return r }
		return -1
	},strings.ToLower(strings.TrimSpace(value)))
}

func findCSVColumn(columns map[string]int, names ...string) int {
	for _,name:=range names { if index,ok:=columns[name];ok { return index } }
	return -1
}

func parseStatementAmount(value string) (float64,bool) {
	value=strings.TrimSpace(value)
	if value=="" || value=="-" { return 0,true }
	value=strings.ReplaceAll(value,",","")
	value=strings.ReplaceAll(value," ","")
	value=strings.ReplaceAll(strings.ToUpper(value),"KSH","")
	value=strings.ReplaceAll(value,"KES","")
	value=strings.TrimPrefix(value,"+")
	amount,err:=strconv.ParseFloat(value,64)
	if err!=nil || amount<0 { return 0,false }
	return amount,true
}

func parseMPesaDate(value string) (time.Time,bool) {
	value=strings.TrimSpace(value)
	layouts:=[]string{
		"02/01/2006 15:04:05","02/01/2006 15:04","2006-01-02 15:04:05",
		"2006-01-02T15:04:05","02-01-2006 15:04:05","02/01/2006",
		"2006-01-02","02-01-2006",
	}
	for _,layout:=range layouts { if parsed,err:=time.Parse(layout,value);err==nil { return parsed,true } }
	return time.Time{},false
}

func categorizeMPesa(description,kind string) string {
	value:=strings.ToLower(description)
	switch {
	case strings.Contains(value,"salary") || strings.Contains(value,"payroll"): return "Salary"
	case strings.Contains(value,"airtime") || strings.Contains(value,"bundle"): return "Bills"
	case strings.Contains(value,"fuel") || strings.Contains(value,"petrol") || strings.Contains(value,"uber") || strings.Contains(value,"taxi"): return "Transport"
	case strings.Contains(value,"rent") || strings.Contains(value,"landlord"): return "Housing"
	case strings.Contains(value,"school") || strings.Contains(value,"tuition"): return "Education"
	case strings.Contains(value,"supermarket") || strings.Contains(value,"grocer") || strings.Contains(value,"market"): return "Food & dining"
	case kind=="income": return "Other income"
	default: return "M-Pesa"
	}
}
