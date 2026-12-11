// Package wallet is the wallet service: accounts, balances and the ledger
package wallet

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/octaviookumu/payments/internal/platform/apperr"
	"github.com/octaviookumu/payments/internal/wallet/walletdb"
)

// The generated models double as our domain types for now.
// The aliases mean callers only ever import package wallet, never walletdb
type (
	Account        = walletdb.Account
	AccountBalance = walletdb.AccountBalance
	Entry          = walletdb.Entry
	NewAccount     = walletdb.CreateAccountParams
	Direction      = walletdb.EntryDirection
	Kind           = walletdb.AccountKind
)

const (
	Debit  = walletdb.EntryDirectionDebit
	Credit = walletdb.EntryDirectionCredit

	KindWallet = walletdb.AccountKindWallet
	KindSystem = walletdb.AccountKindSystem
)

// ErrAccountNotFound is returned when an account does not exist.
// It wraps apperr.ErrNotFound so the HTTP layer answers with a 404.
var ErrAccountNotFound = fmt.Errorf("account %w", apperr.ErrNotFound)

// ErrAccountExists is returned when an account would break a uniqueness rule:
// one wallet per owner and currency, one system account per name and currency.
var ErrAccountExists = fmt.Errorf("%w: account already exists", apperr.ErrConflict)

// Store is the wallet's data access layer (repository)
// It wraps the sqlc queries and owns database transactions
type Store struct {
	pool *pgxpool.Pool
	q    *walletdb.Queries
}

// NewStore returns a Store that runs its queries on pool.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool, q: walletdb.New(pool)}
}

// CreateAccount opens a new account. OwnerID is nil for system accounts.
func (s *Store) CreateAccount(ctx context.Context, a NewAccount) (Account, error) {
	acc, err := s.q.CreateAccount(ctx, a)
	if isUniqueViolation(err) {
		return Account{}, ErrAccountExists
	}
	if err != nil {
		return Account{}, fmt.Errorf("create account: %w", err)
	}
	return acc, nil
}

// GetAccount returns the account with the given id.
func (s *Store) GetAccount(ctx context.Context, id uuid.UUID) (Account, error) {
	acc, err := s.q.GetAccount(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, ErrAccountNotFound
	}
	if err != nil {
		return Account{}, fmt.Errorf("get account %s: %w", id, err)
	}
	return acc, nil
}

// SystemAccount returns one of our own accounts by name and currency, like the settlement account for USD
func (s *Store) SystemAccount(ctx context.Context, name, currency string) (Account, error) {
	acc, err := s.q.GetSystemAccount(ctx, walletdb.GetSystemAccountParams{Name: name, Currency: currency})
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, ErrAccountNotFound
	}
	if err != nil {
		return Account{}, fmt.Errorf("get system account %s %s: %w", name, currency, err)
	}
	return acc, nil
}

// GetAccountBalance returns an account's balance, derived from its entries by the account_balance view.
// Amounts are minor units of the account's currency.
func (s *Store) GetAccountBalance(ctx context.Context, accountID uuid.UUID) (AccountBalance, error) {
	balance, err := s.q.GetAccountBalance(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return AccountBalance{}, ErrAccountNotFound
	}
	if err != nil {
		return AccountBalance{}, fmt.Errorf("get account %s: %w", accountID, err)
	}
	return balance, nil
}

// GetEntries returns a page of an account's entries, newest first. Pass 0 as before
// for the first page, then the id of the last entry you received.
func (s *Store) GetEntries(ctx context.Context, accountID uuid.UUID, before int64, limit int32) ([]Entry, error) {
	if before <= 0 {
		before = math.MaxInt64 // replace with that very large value
	}
	entries, err := s.q.ListEntriesByAccount(ctx, walletdb.ListEntriesByAccountParams{
		AccountID: accountID,
		BeforeID:  before,
		PageSize:  limit,
	})
	if err != nil {
		return nil, fmt.Errorf("list entries %s: %w", accountID, err)
	}
	return entries, nil
}

// reports whether err is Postgres rejecting a duplicate.
func isUniqueViolation(err error) bool {
	pgErr, exists := errors.AsType[*pgconn.PgError](err)
	return exists && pgErr.Code == "23505" // unique_violation
}
