package wallet_test

import (
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/octaviookumu/payments/internal/wallet"
)

// usd - an amount of US cents
func usd(cents int64) wallet.Money {
	return wallet.Money{Amount: cents, Currency: "USD"}
}

// Opens a USD wallet for a new owner and deposits amount into it.
func newWallet(t *testing.T, svc *wallet.Service, amount int64) uuid.UUID {
	t.Helper()

	w, err := svc.CreateWallet(t.Context(), uuid.NewString(), "USD")
	if err != nil {
		t.Fatalf("create wallet: %v", err)
	}

	if amount > 0 {
		if _, err := svc.Deposit(t.Context(), w.ID, usd(amount)); err != nil {
			t.Fatalf("deposit: %v", err)
		}
	}

	return w.ID
}

// Calls fn n times from n goroutines, released at the same moment, and returns each call's error.
func concurrently(n int, fn func() error) []error {
	errs := make([]error, n)
	start := make(chan struct{})

	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			errs[i] = fn()
		})
	}
	close(start) // the starting gun: every goroutine is waiting on it

	wg.Wait() // starts the goroutine and adds the add and done
	return errs
}

// Counts the transfers that went through, and the ones refused for insufficient funds.
// Any other error fails the test.
func tally(t *testing.T, errs []error) (ok, refused int) {
	t.Helper()

	var failed []error
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, wallet.ErrInsufficientFunds):
			refused++
		default:
			failed = append(failed, err)
		}
	}

	if len(failed) > 0 {
		t.Errorf("%d of %d transfers failed, the first with: %v", len(failed), len(errs), failed[0])
	}

	return ok, refused
}

func TestTransferCannotOverdraw(t *testing.T){
	t.Parallel()
	s := newStore(t)
	svc := wallet.NewService(s)
	alice, bob := newWallet(t, svc, 1000), newWallet(t, svc, 0)

	// Ten transfers of $5 out of a $10 wallet all at once: two can succeed.
	errs := concurrently(10, func () error {
		_, err := s.Transfer(t.Context(), alice, bob, usd(500).Amount, usd(500).Currency)
		return err
	})

	if ok, _ := tally(t, errs);ok != 2{
		t.Errorf("%d transfers succeeded, want 2", ok)
	}

	if got := getAccountBalance(t, s, alice); got != 0{
		t.Errorf("alice's balance = %d, want 0", got)
	}
}
