package shared

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type CreditService struct {
	db *sql.DB
}

func NewCreditService(db *sql.DB) *CreditService {
	return &CreditService{db: db}
}

// InitAccount creates a zero-balance credit account for the user if one does not already exist.
func (s *CreditService) InitAccount(ctx context.Context, userID string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO user_credits (user_id, balance, updated_at) VALUES (?, 0, ?)`,
		userID, time.Now().UTC().Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("init credit account: %w", err)
	}
	return nil
}

// Grant adds delta credits to the user's balance. Delta may be negative to deduct.
func (s *CreditService) Grant(ctx context.Context, userID string, delta int) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE user_credits SET balance = balance + ?, updated_at = ? WHERE user_id = ?`,
		delta, time.Now().UTC().Format(time.RFC3339), userID,
	)
	if err != nil {
		return fmt.Errorf("grant credits: %w", err)
	}
	return nil
}

// Balance returns the current credit balance for the user.
func (s *CreditService) Balance(ctx context.Context, userID string) (int, error) {
	var balance int
	err := s.db.QueryRowContext(ctx,
		`SELECT balance FROM user_credits WHERE user_id = ?`, userID,
	).Scan(&balance)
	if err == sql.ErrNoRows {
		return 0, fmt.Errorf("no credit account for user %s", userID)
	}
	if err != nil {
		return 0, fmt.Errorf("get balance: %w", err)
	}
	return balance, nil
}
