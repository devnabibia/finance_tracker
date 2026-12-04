package main

import (
	"net/http"
	"time"
)

type FinancialHealth struct {
	Score int `json:"score"`
	Rating string `json:"rating"`
	SavingsRate float64 `json:"savingsRate"`
	BudgetAdherence float64 `json:"budgetAdherence"`
	DebtToAnnualIncome float64 `json:"debtToAnnualIncome"`
	ProjectedSpend float64 `json:"projectedSpend"`
	CurrentSpend float64 `json:"currentSpend"`
	MonthlyIncome float64 `json:"monthlyIncome"`
	DaysRemaining int `json:"daysRemaining"`
	BudgetCount int `json:"budgetCount"`
	Recommendations []string `json:"recommendations"`
}

func (s *Server) financialHealth(w http.ResponseWriter,r *http.Request) {
	if r.Method!=http.MethodGet { w.Header().Set("Allow","GET"); writeJSON(w,405,map[string]string{"error":"Method not allowed"}); return }
	user:=currentUser(r)
	var today time.Time
	var income,expenses,debt float64
	if err:=s.db.QueryRowContext(r.Context(),"SELECT CURRENT_DATE").Scan(&today);err!=nil { writeJSON(w,500,map[string]string{"error":"Could not calculate financial health"}); return }
	start:=time.Date(today.Year(),today.Month(),1,0,0,0,0,time.UTC)
	if err:=s.db.QueryRowContext(r.Context(),`SELECT COALESCE(SUM(amount * exchange_rate_to_kes) FILTER (WHERE kind='income'),0),COALESCE(SUM(amount * exchange_rate_to_kes) FILTER (WHERE kind='expense'),0) FROM transactions WHERE user_id=$1 AND date >= $2 AND date <= $3`,user.ID,start,today).Scan(&income,&expenses);err!=nil { writeJSON(w,500,map[string]string{"error":"Could not calculate monthly cash flow"}); return }
	var budgetCount,withinBudget int
	if err:=s.db.QueryRowContext(r.Context(),`SELECT COUNT(*),COUNT(*) FILTER (WHERE COALESCE(spent.total,0)<=b.amount) FROM budgets b LEFT JOIN LATERAL (SELECT SUM(amount * exchange_rate_to_kes) AS total FROM transactions WHERE user_id=b.user_id AND category=b.category AND kind='expense' AND date >= b.month AND date < b.month + INTERVAL '1 month') spent ON TRUE WHERE b.user_id=$1 AND b.month=$2`,user.ID,start).Scan(&budgetCount,&withinBudget);err!=nil { writeJSON(w,500,map[string]string{"error":"Could not evaluate budgets"}); return }
	if err:=s.db.QueryRowContext(r.Context(),`SELECT COALESCE(SUM(balance),0) FROM debts WHERE user_id=$1 AND balance>0`,user.ID).Scan(&debt);err!=nil { writeJSON(w,500,map[string]string{"error":"Could not evaluate debt"}); return }

	daysInMonth:=time.Date(today.Year(),today.Month()+1,0,0,0,0,0,time.UTC).Day()
	elapsed:=today.Day()
	remaining:=daysInMonth-elapsed
	projected:=expenses
	if elapsed>0 { projected=expenses/float64(elapsed)*float64(daysInMonth) }
	savingsRate:=0.0
	if income>0 { savingsRate=(income-expenses)/income*100 }
	budgetAdherence:=60.0
	if budgetCount>0 { budgetAdherence=float64(withinBudget)/float64(budgetCount)*100 }
	debtRatio:=0.0
	if income>0 { debtRatio=debt/(income*12) } else if debt>0 { debtRatio=10 }

	savingsScore:=50.0
	if income>0 { savingsScore=clampHealth((savingsRate/20)*100) }
	budgetScore:=budgetAdherence
	debtScore:=100.0
	switch { case debtRatio<=0.5: debtScore=100; case debtRatio<=1: debtScore=80; case debtRatio<=2: debtScore=60; case debtRatio<=4: debtScore=40; default: debtScore=20 }
	score:=int((savingsScore*0.4)+(budgetScore*0.3)+(debtScore*0.3)+0.5)
	rating:="Needs attention"
	if score>=85 { rating="Excellent" } else if score>=70 { rating="Good" } else if score>=50 { rating="Fair" }
	recommendations:=[]string{}
	if income==0 { recommendations=append(recommendations,"Record income for this month to make the savings and spending measures more meaningful.") } else if savingsRate<10 { recommendations=append(recommendations,"Aim to keep more of your income by reviewing flexible spending.") }
	if budgetCount==0 { recommendations=append(recommendations,"Create category budgets to make spending limits visible.") } else if withinBudget<budgetCount { recommendations=append(recommendations,"Review categories that have already exceeded their monthly budgets.") }
	if debtRatio>1 { recommendations=append(recommendations,"Compare outstanding debt with income and plan repayments that fit your cash flow.") }
	if len(recommendations)==0 { recommendations=append(recommendations,"Keep reviewing your spending and update your records regularly.") }

	writeJSON(w,200,FinancialHealth{Score:score,Rating:rating,SavingsRate:savingsRate,BudgetAdherence:budgetAdherence,DebtToAnnualIncome:debtRatio*100,ProjectedSpend:projected,CurrentSpend:expenses,MonthlyIncome:income,DaysRemaining:remaining,BudgetCount:budgetCount,Recommendations:recommendations})
}

func clampHealth(value float64) float64 {
	if value<0 { return 0 }
	if value>100 { return 100 }
	return value
}
