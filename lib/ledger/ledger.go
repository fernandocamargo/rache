// Package ledger provides an in-memory immutable double-entry journal.
package ledger

import (
	"errors"
	"math"
	"sort"
	"strings"
)

type Line struct {
	Account, Currency string
	Amount            int64
}
type Entry struct {
	IdempotencyKey, Currency string
	Lines                    []Line
}
type Balance struct {
	Account, Currency string
	Amount            int64
}
type Ledger struct {
	entries []Entry
	keys    map[string]bool
}

func add(a, b int64) (int64, error) {
	if (b > 0 && a > math.MaxInt64-b) || (b < 0 && a < math.MinInt64-b) {
		return 0, errors.New("amount overflow")
	}
	return a + b, nil
}
func (l *Ledger) Append(e Entry) error {
	if strings.TrimSpace(e.IdempotencyKey) == "" || strings.TrimSpace(e.Currency) == "" || l.keys[e.IdempotencyKey] || len(e.Lines) < 2 {
		return errors.New("invalid or duplicate entry")
	}
	var sum int64
	positive, negative := false, false
	for _, line := range e.Lines {
		if strings.TrimSpace(line.Account) == "" || line.Currency != e.Currency || line.Amount == 0 {
			return errors.New("invalid line")
		}
		positive = positive || line.Amount > 0
		negative = negative || line.Amount < 0
		var err error
		sum, err = add(sum, line.Amount)
		if err != nil {
			return err
		}
	}
	if sum != 0 || !positive || !negative {
		return errors.New("unbalanced entry")
	}
	e.Lines = append([]Line(nil), e.Lines...)
	if l.keys == nil {
		l.keys = make(map[string]bool)
	}
	l.keys[e.IdempotencyKey] = true
	l.entries = append(l.entries, e)
	return nil
}
func (l *Ledger) TrialBalance() ([]Balance, error) {
	totals := make(map[[2]string]int64)
	for _, e := range l.entries {
		for _, line := range e.Lines {
			key := [2]string{line.Currency, line.Account}
			n, err := add(totals[key], line.Amount)
			if err != nil {
				return nil, err
			}
			totals[key] = n
		}
	}
	result := make([]Balance, 0, len(totals))
	for key, n := range totals {
		result = append(result, Balance{Account: key[1], Currency: key[0], Amount: n})
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Currency != result[j].Currency {
			return result[i].Currency < result[j].Currency
		}
		return result[i].Account < result[j].Account
	})
	return result, nil
}
func (l *Ledger) AccountBalance(currency, account string) (int64, error) {
	rows, err := l.TrialBalance()
	if err != nil {
		return 0, err
	}
	for _, r := range rows {
		if r.Currency == currency && r.Account == account {
			return r.Amount, nil
		}
	}
	return 0, nil
}
func Reverse(e Entry, key string) (Entry, error) {
	r := Entry{IdempotencyKey: key, Currency: e.Currency, Lines: make([]Line, len(e.Lines))}
	for i, line := range e.Lines {
		if line.Amount == math.MinInt64 {
			return Entry{}, errors.New("amount overflow")
		}
		line.Amount = -line.Amount
		r.Lines[i] = line
	}
	return r, nil
}
