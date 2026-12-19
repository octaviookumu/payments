package wallet

import (
	"bytes"
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/octaviookumu/payments/internal/platform/apperr"
)

// Returned when a transfer would take a wallet below
// zero. Clients get a 422, with the code insufficient_funds.
var ErrInsufficientFunds = apperr.NewRule("insufficient_funds", "insufficient funds")

// Transfer moves amount from one account to another, as one balanced
// transaction, and fails with ErrInsufficientFunds if from can't cover it.
func (s *Store) Transfer(ctx context.Context, from, to uuid.UUID, amount int64, currency string) (Transaction, error) {
	// Begin the database transaction.
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Transaction{}, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback(ctx)

	// Use queries within the transaction.
	q := s.q.WithTx(tx)

	// Lock both accounts until we commit. Another transfer that touches either one waits right here,
	// so the balance below stays true. Every transfer locks the lower ID first, so two transfers can
	// never each hold the lock the other one is waiting for: no dead locks.
	first, second := from, to
	if bytes.Compare(from[:], to[:]) > 0 {
		first, second = to, from
	}

	for _, id := range []uuid.UUID{first, second} {
		if _, err := q.LockAccount(ctx, id); err != nil {
			return Transaction{}, fmt.Errorf("lock account %s: %w", id, err)
		}
	}

	// Get the sender's balance.
	b, err := q.GetAccountBalance(ctx, from)
	if err != nil {
		return Transaction{}, fmt.Errorf("get balance %s: %w", from, err)
	}

	// Check whether the sender has enough money.
	if b.Balance < amount {
		return Transaction{}, fmt.Errorf(
			"wallet %s: %w", from, ErrInsufficientFunds,
		)
	}

	// Create the transaction and its entries.
	posted, err := insertTransaction(ctx, q, NewTransaction{
		Description: "transfer",
		Postings: []Posting{
			{AccountID: from, Direction: Debit, Amount: amount, Currency: currency},
			{AccountID: to, Direction: Credit, Amount: amount, Currency: currency},
		},
	})
	if err != nil {
		return Transaction{}, fmt.Errorf("transfer: %w", err)
	}

	// Commit the database transaction.
	if err := tx.Commit(ctx); err != nil {
		return Transaction{}, fmt.Errorf("commit: %w", err)
	}

	return posted, nil
}
