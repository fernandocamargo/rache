package ledger

import (
	"math"
	"testing"
)

func TestJournal(t *testing.T) {
	e := Entry{IdempotencyKey: "a", Currency: "BRL", Lines: []Line{{Account: "cash", Currency: "BRL", Amount: 100}, {Account: "income", Currency: "BRL", Amount: -100}}}
	var l Ledger
	if err := l.Append(e); err != nil {
		t.Fatal(err)
	}
	e.Lines[0].Amount = 500
	if n, err := l.AccountBalance("BRL", "cash"); err != nil || n != 100 {
		t.Fatalf("balance %d %v", n, err)
	}
	for _, bad := range []Entry{{IdempotencyKey: "a", Currency: "BRL", Lines: e.Lines}, {IdempotencyKey: "b", Currency: "BRL", Lines: []Line{{"cash", "BRL", 2}, {"x", "BRL", -1}}}, {IdempotencyKey: "b", Currency: "BRL", Lines: []Line{{"cash", "USD", 1}, {"x", "BRL", -1}}}, {IdempotencyKey: "b", Currency: "BRL", Lines: []Line{{"", "BRL", 1}, {"x", "BRL", -1}}}, {IdempotencyKey: "b", Currency: "BRL", Lines: []Line{{"cash", "BRL", 0}, {"x", "BRL", 0}}}} {
		if l.Append(bad) == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
	original := Entry{Currency: "BRL", Lines: []Line{{"cash", "BRL", 100}, {"income", "BRL", -100}}}
	reversal, err := Reverse(original, "reverse")
	if err != nil {
		t.Fatal(err)
	}
	if err = l.Append(reversal); err != nil {
		t.Fatal(err)
	}
	if original.Lines[0].Amount != 100 {
		t.Fatal("mutated original")
	}
	rows, err := l.TrialBalance()
	if err != nil || len(rows) != 2 || rows[0].Amount != 0 || rows[1].Amount != 0 {
		t.Fatalf("balance %+v %v", rows, err)
	}
}

func TestOverflow(t *testing.T) {
	var l Ledger
	bad := Entry{IdempotencyKey: "overflow", Currency: "BRL", Lines: []Line{{"a", "BRL", math.MaxInt64}, {"b", "BRL", 1}, {"c", "BRL", -1}, {"d", "BRL", -math.MaxInt64}}}
	if err := l.Append(bad); err == nil {
		t.Fatal("overflow accepted")
	}
	if _, err := Reverse(Entry{Lines: []Line{{Amount: math.MinInt64}}}, "reverse"); err == nil {
		t.Fatal("overflowing reversal accepted")
	}
}
