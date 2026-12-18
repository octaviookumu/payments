package wallet

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/octaviookumu/payments/internal/wallet/walletdb"
)

// Posting is one line of a transaction: money in or out of one account.
type Posting struct {
	AccountID uuid.UUID
	Direction Direction
	Amount    int64
	Currency  string
}

// NewTransaction is a transaction we want to record.
type NewTransaction struct {
	Description string
	Postings    []Posting
}

// Transaction is a posted journal entry, together with its entries.
type Transaction struct {
	walletdb.Transaction
	Entries []Entry `json:"entries"`
}

// PostTransaction records a transaction and all of its entries atomically:
// either every entry is stored, or none are. Postgres rejects the whole thing
// at commit if its debits and credits don't balance
func (s *Store) PostTransaction(ctx context.Context, nt NewTransaction) (Transaction, error) {
	// Start the database transaction.
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Transaction{}, fmt.Errorf("begin: %w", err)
	}

	// Roll back if anything fails before the commit.
	defer tx.Rollback(ctx)

	// Bind queries to the database transaction.
	q := s.q.WithTx(tx)

	// Insert the transaction and its entries.
	posted, err := insertTransaction(ctx, q, nt)
	if err != nil {
		return Transaction{}, err
	}

	// Save everything.
	if err := tx.Commit(ctx); err != nil {
		return Transaction{}, fmt.Errorf("commit: %w", err)
	}

	return posted, nil
}

// Inserts a transaction and its entries with q, which must be bound
// to a database transaction: on its own, it isn't atomic.
func insertTransaction(ctx context.Context, q *walletdb.Queries, nt NewTransaction) (Transaction, error) {
	journal, err := q.CreateTransaction(ctx, nt.Description)
	if err != nil {
		return Transaction{}, fmt.Errorf("insert transaction: %w", err)
	}

	posted := Transaction{Transaction: journal}
	for _, p := range nt.Postings {
		entry, err := q.CreateEntry(ctx, walletdb.CreateEntryParams{
			TransactionID: journal.ID,
			AccountID:     p.AccountID,
			Direction:     p.Direction,
			Amount:        p.Amount,
			Currency:      p.Currency,
		})
		if err != nil {
			return Transaction{}, fmt.Errorf("insert entry: %w", err)
		}
		posted.Entries = append(posted.Entries, entry)
	}

	return posted, nil
}
