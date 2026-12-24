package group

import (
	"fmt"
	"sort"
	"strings"
)

// Transfer represents a single simplified payment from Debtor to Creditor.
type Transfer struct {
	From        string
	To          string
	AmountCents int64
	Currency    string
}

// FormatAmount renders integer cents as a readable currency string (e.g. "USD 15.50").
func FormatAmount(cents int64, currency string) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%s%s %d.%02d", sign, strings.ToUpper(currency), cents/100, cents%100)
}

// CalculateSettlements simplifies unsettled expenses per currency into minimal transfers.
func CalculateSettlements(expenses []Expense) []Transfer {
	byCurrency := make(map[string][]Expense)
	var currencies []string
	for _, e := range expenses {
		if _, exists := byCurrency[e.Currency]; !exists {
			currencies = append(currencies, e.Currency)
		}
		byCurrency[e.Currency] = append(byCurrency[e.Currency], e)
	}
	sort.Strings(currencies)

	var allTransfers []Transfer
	for _, currency := range currencies {
		allTransfers = append(allTransfers, settleCurrency(byCurrency[currency], currency)...)
	}
	return allTransfers
}

type personBalance struct {
	name  string
	cents int64
}

func settleCurrency(expenses []Expense, currency string) []Transfer {
	net := make(map[string]int64)
	displayName := make(map[string]string)

	canonical := func(raw string) string {
		trimmed := strings.TrimSpace(raw)
		key := strings.ToLower(trimmed)
		if _, exists := displayName[key]; !exists && trimmed != "" {
			displayName[key] = trimmed
		}
		return key
	}

	for _, e := range expenses {
		if len(e.Participants) == 0 || e.AmountCents <= 0 {
			continue
		}
		payerKey := canonical(e.Payer)
		net[payerKey] += e.AmountCents

		share := e.AmountCents / int64(len(e.Participants))
		remainder := e.AmountCents % int64(len(e.Participants))
		for i, p := range e.Participants {
			pKey := canonical(p)
			owed := share
			if int64(i) < remainder {
				owed++
			}
			net[pKey] -= owed
		}
	}

	var debtors, creditors []personBalance
	for key, cents := range net {
		if cents < 0 {
			debtors = append(debtors, personBalance{name: displayName[key], cents: -cents})
		} else if cents > 0 {
			creditors = append(creditors, personBalance{name: displayName[key], cents: cents})
		}
	}

	// Deterministic ordering for clean, repeatable output.
	sort.Slice(debtors, func(i, j int) bool { return debtors[i].name < debtors[j].name })
	sort.Slice(creditors, func(i, j int) bool { return creditors[i].name < creditors[j].name })

	var transfers []Transfer
	i, j := 0, 0
	for i < len(debtors) && j < len(creditors) {
		amount := min(debtors[i].cents, creditors[j].cents)
		if amount > 0 {
			transfers = append(transfers, Transfer{
				From:        debtors[i].name,
				To:          creditors[j].name,
				AmountCents: amount,
				Currency:    currency,
			})
		}
		debtors[i].cents -= amount
		creditors[j].cents -= amount
		if debtors[i].cents == 0 {
			i++
		}
		if creditors[j].cents == 0 {
			j++
		}
	}

	return transfers
}
