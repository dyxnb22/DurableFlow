package credits

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/diaoyuxuan/durableflow/internal/modules/shared"
)

type Package struct {
	ID           string
	Name         string
	PriceCents   int
	Credits      int
	BonusCredits int
	ValidDays    int
	IsActive     bool
	CreatedAt    time.Time
}

type RechargeOrder struct {
	ID             string
	UserID         string
	PackageID      string
	WorkflowRunID  string
	AmountCents    int
	CreditsGranted int
	Status         string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type Transaction struct {
	ID             string
	UserID         string
	Type           string
	Amount         int
	BalanceAfter   int
	SourceID       string
	IdempotencyKey string
	Note           string
	CreatedAt      time.Time
}

type RunContext struct {
	WorkflowRunID string
	UserID        string
	PackageID     string
	OrderID       string
}

type Repository struct {
	db      *sql.DB
	credits *shared.CreditService
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db, credits: shared.NewCreditService(db)}
}

func (r *Repository) SeedPackages(ctx context.Context) error {
	pkgs := []struct {
		id, name     string
		price, cred  int
		bonus, valid int
	}{
		{"pkg-starter", "体验包", 600, 100, 0, 365},
		{"pkg-standard", "标准包", 1800, 350, 50, 365},
		{"pkg-premium", "大额包", 4800, 1000, 200, 365},
	}
	now := time.Now().UTC().Format(time.RFC3339)
	for _, p := range pkgs {
		_, err := r.db.ExecContext(ctx, `
			INSERT OR IGNORE INTO credit_packages
				(id, name, price_cents, credits, bonus_credits, valid_days, is_active, created_at)
			VALUES (?, ?, ?, ?, ?, ?, 1, ?)`,
			p.id, p.name, p.price, p.cred, p.bonus, p.valid, now,
		)
		if err != nil {
			return fmt.Errorf("seed package %s: %w", p.id, err)
		}
	}
	return nil
}

func (r *Repository) ListPackages(ctx context.Context) ([]Package, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, name, price_cents, credits, bonus_credits, valid_days, is_active, created_at
		 FROM credit_packages WHERE is_active = 1 ORDER BY price_cents`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Package
	for rows.Next() {
		var p Package
		var createdAt string
		var isActive int
		if err := rows.Scan(&p.ID, &p.Name, &p.PriceCents, &p.Credits, &p.BonusCredits, &p.ValidDays, &isActive, &createdAt); err != nil {
			return nil, err
		}
		p.IsActive = isActive == 1
		p.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		out = append(out, p)
	}
	return out, nil
}

func (r *Repository) GetPackage(ctx context.Context, id string) (Package, error) {
	var p Package
	var createdAt string
	var isActive int
	err := r.db.QueryRowContext(ctx,
		`SELECT id, name, price_cents, credits, bonus_credits, valid_days, is_active, created_at
		 FROM credit_packages WHERE id = ?`, id,
	).Scan(&p.ID, &p.Name, &p.PriceCents, &p.Credits, &p.BonusCredits, &p.ValidDays, &isActive, &createdAt)
	if err != nil {
		return Package{}, fmt.Errorf("get package: %w", err)
	}
	p.IsActive = isActive == 1
	p.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	return p, nil
}

func (r *Repository) CreateRechargeOrder(ctx context.Context, userID, pkgID, runID string, amountCents, creditsGranted int) (RechargeOrder, error) {
	id := uuid.New().String()
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO credit_recharge_orders
			(id, user_id, package_id, workflow_run_id, amount_cents, credits_granted, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, 'pending', ?, ?)`,
		id, userID, pkgID, runID, amountCents, creditsGranted, now, now,
	)
	if err != nil {
		return RechargeOrder{}, fmt.Errorf("create recharge order: %w", err)
	}
	return RechargeOrder{
		ID: id, UserID: userID, PackageID: pkgID,
		WorkflowRunID: runID, AmountCents: amountCents,
		CreditsGranted: creditsGranted, Status: "pending",
	}, nil
}

func (r *Repository) GetRechargeOrderByRun(ctx context.Context, runID string) (RechargeOrder, error) {
	var o RechargeOrder
	var createdAt, updatedAt string
	err := r.db.QueryRowContext(ctx,
		`SELECT id, user_id, package_id, workflow_run_id, amount_cents, credits_granted, status, created_at, updated_at
		 FROM credit_recharge_orders WHERE workflow_run_id = ?`, runID,
	).Scan(&o.ID, &o.UserID, &o.PackageID, &o.WorkflowRunID, &o.AmountCents, &o.CreditsGranted, &o.Status, &createdAt, &updatedAt)
	if err != nil {
		return RechargeOrder{}, fmt.Errorf("get recharge order: %w", err)
	}
	o.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	o.UpdatedAt, _ = time.Parse(time.RFC3339, updatedAt)
	return o, nil
}

func (r *Repository) GetRechargeOrderByID(ctx context.Context, id string) (RechargeOrder, error) {
	var o RechargeOrder
	var createdAt, updatedAt string
	err := r.db.QueryRowContext(ctx,
		`SELECT id, user_id, package_id, workflow_run_id, amount_cents, credits_granted, status, created_at, updated_at
		 FROM credit_recharge_orders WHERE id = ?`, id,
	).Scan(&o.ID, &o.UserID, &o.PackageID, &o.WorkflowRunID, &o.AmountCents, &o.CreditsGranted, &o.Status, &createdAt, &updatedAt)
	if err != nil {
		return RechargeOrder{}, fmt.Errorf("get recharge order by id: %w", err)
	}
	o.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	o.UpdatedAt, _ = time.Parse(time.RFC3339, updatedAt)
	return o, nil
}

func (r *Repository) MarkOrderPaid(ctx context.Context, orderID string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE credit_recharge_orders SET status = 'paid', updated_at = ? WHERE id = ?`,
		time.Now().UTC().Format(time.RFC3339), orderID,
	)
	return err
}

func (r *Repository) MarkOrderCredited(ctx context.Context, orderID string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE credit_recharge_orders SET status = 'credited', updated_at = ? WHERE id = ?`,
		time.Now().UTC().Format(time.RFC3339), orderID,
	)
	return err
}

func (r *Repository) RecordTransaction(ctx context.Context, userID, txType string, amount, balanceAfter int, sourceID, idempotencyKey, note string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT OR IGNORE INTO credit_transactions
			(id, user_id, type, amount, balance_after, source_id, idempotency_key, note, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		uuid.New().String(), userID, txType, amount, balanceAfter,
		sourceID, idempotencyKey, note,
		time.Now().UTC().Format(time.RFC3339),
	)
	return err
}

func (r *Repository) ListTransactions(ctx context.Context, userID string, limit int) ([]Transaction, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, user_id, type, amount, balance_after,
		        COALESCE(source_id,''), COALESCE(idempotency_key,''), COALESCE(note,''), created_at
		 FROM credit_transactions WHERE user_id = ? ORDER BY created_at DESC LIMIT ?`,
		userID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Transaction
	for rows.Next() {
		var t Transaction
		var createdAt string
		if err := rows.Scan(&t.ID, &t.UserID, &t.Type, &t.Amount, &t.BalanceAfter,
			&t.SourceID, &t.IdempotencyKey, &t.Note, &createdAt); err != nil {
			return nil, err
		}
		t.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		out = append(out, t)
	}
	return out, nil
}

func (r *Repository) SetRunContext(ctx context.Context, rc RunContext) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT OR REPLACE INTO credits_run_context (workflow_run_id, user_id, package_id, order_id)
		VALUES (?, ?, ?, ?)`,
		rc.WorkflowRunID, rc.UserID, rc.PackageID, rc.OrderID,
	)
	return err
}

func (r *Repository) GetRunContext(ctx context.Context, runID string) (RunContext, error) {
	var rc RunContext
	err := r.db.QueryRowContext(ctx,
		`SELECT workflow_run_id, user_id, package_id, order_id FROM credits_run_context WHERE workflow_run_id = ?`,
		runID,
	).Scan(&rc.WorkflowRunID, &rc.UserID, &rc.PackageID, &rc.OrderID)
	if err != nil {
		return RunContext{}, fmt.Errorf("get credits run context: %w", err)
	}
	return rc, nil
}

func (r *Repository) Balance(ctx context.Context, userID string) (int, error) {
	return r.credits.Balance(ctx, userID)
}

func (r *Repository) Grant(ctx context.Context, userID string, amount int) error {
	return r.credits.Grant(ctx, userID, amount)
}
