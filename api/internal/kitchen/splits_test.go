package kitchen_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/tesserix/tiffin-service/api/internal/kitchen"
)

func TestCompetingRepaymentsCannotSpendOneBalanceTwice(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	a, b := f.userIDs["Asha"], f.userIDs["Ben"]
	purchase := kitchen.Entry{ID: a, Day: "2020-12-01", Kind: "expense", Label: "Fuel", Cents: 1600, Shares: map[string]int64{a: 600, b: 1000}}
	for range 2 {
		if err := f.k.Record(ctx, a, purchase); err != nil {
			t.Fatal(err)
		}
	}
	for _, shares := range []map[string]int64{{a: 0, b: 1600}, {a: 500, b: 1000}, {a: 600, "unknown": 1000}, {f.dayIDs["Asha"]: 1600}} {
		edit := kitchen.Entry{ID: a, Kind: "split", Revision: 1, PayerID: a, Shares: shares}
		if err := f.k.Record(ctx, a, edit); !errors.Is(err, kitchen.ErrSplit) {
			t.Fatalf("accepted invalid shares %v: %v", shares, err)
		}
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, id := range []string{a, b} {
		go func(id string) {
			<-start
			results <- f.k.Record(ctx, a, kitchen.Entry{ID: id, Kind: "settle", From: b, To: a, Cents: 700})
		}(id)
	}
	close(start)
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, kitchen.ErrSettlement) {
		t.Fatalf("expected exactly one repayment, got %v and %v", first, second)
	}
	raw, err := f.k.MyExpenses(ctx, b, "b@x.com")
	var mine struct{ Balance struct{ Balance int } }
	if err != nil || json.Unmarshal(raw, &mine) != nil || mine.Balance.Balance != -300 {
		t.Fatalf("wrong outstanding balance: %s %v", raw, err)
	}
}

func TestApprovedStockCanBeSplitLaterWithoutCountingItTwice(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	a, b := f.userIDs["Asha"], f.userIDs["Ben"]
	item := kitchen.Entry{ID: b, Day: "2020-12-01", Kind: "purchase", Label: "Rice", Cents: 995, Unit: "kg", Milli: 2000}
	for range 2 {
		if err := f.k.SubmitExpense(ctx, b, item); err != nil {
			t.Fatal(err)
		}
	}
	item.Cents++
	if err := f.k.SubmitExpense(ctx, b, item); !errors.Is(err, kitchen.ErrLedger) {
		t.Fatal("retry replaced the original amount")
	}
	raw, err := f.k.ExpenseInbox(ctx, a, "a@x.com")
	var inbox struct{ Pending []struct{ ID string } }
	if err != nil || json.Unmarshal(raw, &inbox) != nil || len(inbox.Pending) != 1 {
		t.Fatalf("pending: %s %v", raw, err)
	}
	id := inbox.Pending[0].ID
	for range 2 {
		if err := f.k.Record(ctx, a, kitchen.Entry{ID: id, Kind: "approve"}); err != nil {
			t.Fatal(err)
		}
	}
	edit := kitchen.Entry{ID: id, Kind: "split", PayerID: b, Shares: map[string]int64{a: 498, b: 497}}
	for range 2 {
		if err := f.k.Record(ctx, a, edit); err != nil {
			t.Fatal(err)
		}
	}
	edit.PayerID = a
	if err := f.k.Record(ctx, a, edit); !errors.Is(err, kitchen.ErrSplit) {
		t.Fatal("split reassigned a known payer")
	}
	payment := kitchen.Entry{ID: a, Kind: "settle", From: a, To: b, Cents: 498}
	for range 2 {
		if err := f.k.Record(ctx, a, payment); err != nil {
			t.Fatal(err)
		}
	}
	raw, err = f.k.Statement(ctx, "2020")
	var report struct {
		Costs       int
		Stock       []struct{ Milli int }
		Balances    []struct{ Balance int }
		Settlements []struct{ Cents int }
	}
	if err != nil || json.Unmarshal(raw, &report) != nil || report.Costs != 995 || len(report.Stock) != 1 || report.Stock[0].Milli != 2000 ||
		len(report.Settlements) != 1 || report.Settlements[0].Cents != 498 || len(report.Balances) != 2 {
		t.Fatalf("report: %s %v", raw, err)
	}
	for _, row := range report.Balances {
		if row.Balance != 0 {
			t.Fatal("repayment did not clear both balances")
		}
	}
}
