package membership

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

const timeLayout = time.RFC3339

type Plan struct {
	ID             string
	Name           string
	Level          int
	PriceCents     int
	MonthlyCredits int
	FeaturesJSON   string
	IsActive       bool
	CreatedAt      time.Time
}

type Subscription struct {
	ID                 string
	UserID             string
	PlanID             string
	Status             string
	CurrentPeriodStart time.Time
	CurrentPeriodEnd   time.Time
	CancelAtPeriodEnd  bool
	WorkflowRunID      string
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

type PaymentOrder struct {
	ID            string
	UserID        string
	WorkflowRunID string
	AmountCents   int
	Status        string
	PaidAt        *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type Entitlement struct {
	ID        string
	UserID    string
	Feature   string
	GrantedAt time.Time
	ExpiresAt *time.Time
}

type RunContext struct {
	WorkflowRunID  string
	UserID         string
	PlanID         string
	PaymentOrderID string
}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// SeedPlans inserts the Free, Standard, and Pro plans if they don't exist.
func (r *Repository) SeedPlans(ctx context.Context) error {
	plans := []Plan{
		{
			ID:             "plan-free",
			Name:           "Free",
			Level:          0,
			PriceCents:     0,
			MonthlyCredits: 50,
			FeaturesJSON:   `["basic_access"]`,
			IsActive:       true,
			CreatedAt:      time.Now(),
		},
		{
			ID:             "plan-standard",
			Name:           "Standard",
			Level:          1,
			PriceCents:     999,
			MonthlyCredits: 500,
			FeaturesJSON:   `["basic_access","priority_support"]`,
			IsActive:       true,
			CreatedAt:      time.Now(),
		},
		{
			ID:             "plan-pro",
			Name:           "Pro",
			Level:          2,
			PriceCents:     2999,
			MonthlyCredits: 2000,
			FeaturesJSON:   `["basic_access","priority_support","advanced_features"]`,
			IsActive:       true,
			CreatedAt:      time.Now(),
		},
	}
	for _, p := range plans {
		_, err := r.db.ExecContext(ctx,
			`INSERT OR IGNORE INTO membership_plans (id, name, level, price_cents, monthly_credits, features_json, is_active, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			p.ID, p.Name, p.Level, p.PriceCents, p.MonthlyCredits, p.FeaturesJSON,
			boolToInt(p.IsActive), p.CreatedAt.UTC().Format(timeLayout),
		)
		if err != nil {
			return fmt.Errorf("seed plan %s: %w", p.Name, err)
		}
	}
	return nil
}

func (r *Repository) ListPlans(ctx context.Context) ([]Plan, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, name, level, price_cents, monthly_credits, features_json, is_active, created_at
		 FROM membership_plans WHERE is_active = 1 ORDER BY level ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("list plans: %w", err)
	}
	defer rows.Close()

	var plans []Plan
	for rows.Next() {
		var p Plan
		var isActive int
		var createdAt string
		if err := rows.Scan(&p.ID, &p.Name, &p.Level, &p.PriceCents, &p.MonthlyCredits,
			&p.FeaturesJSON, &isActive, &createdAt); err != nil {
			return nil, fmt.Errorf("scan plan: %w", err)
		}
		p.IsActive = isActive != 0
		p.CreatedAt, _ = time.Parse(timeLayout, createdAt)
		plans = append(plans, p)
	}
	return plans, rows.Err()
}

func (r *Repository) GetPlan(ctx context.Context, id string) (Plan, error) {
	var p Plan
	var isActive int
	var createdAt string
	err := r.db.QueryRowContext(ctx,
		`SELECT id, name, level, price_cents, monthly_credits, features_json, is_active, created_at
		 FROM membership_plans WHERE id = ?`, id,
	).Scan(&p.ID, &p.Name, &p.Level, &p.PriceCents, &p.MonthlyCredits,
		&p.FeaturesJSON, &isActive, &createdAt)
	if err == sql.ErrNoRows {
		return Plan{}, fmt.Errorf("plan %s not found", id)
	}
	if err != nil {
		return Plan{}, fmt.Errorf("get plan: %w", err)
	}
	p.IsActive = isActive != 0
	p.CreatedAt, _ = time.Parse(timeLayout, createdAt)
	return p, nil
}

func (r *Repository) GetSubscription(ctx context.Context, userID string) (Subscription, error) {
	var s Subscription
	var cancelAtPeriodEnd int
	var createdAt, updatedAt, periodStart, periodEnd string
	err := r.db.QueryRowContext(ctx,
		`SELECT id, user_id, plan_id, status, current_period_start, current_period_end,
		        cancel_at_period_end, workflow_run_id, created_at, updated_at
		 FROM user_subscriptions WHERE user_id = ?`, userID,
	).Scan(&s.ID, &s.UserID, &s.PlanID, &s.Status, &periodStart, &periodEnd,
		&cancelAtPeriodEnd, &s.WorkflowRunID, &createdAt, &updatedAt)
	if err == sql.ErrNoRows {
		return Subscription{}, fmt.Errorf("no subscription for user %s", userID)
	}
	if err != nil {
		return Subscription{}, fmt.Errorf("get subscription: %w", err)
	}
	s.CancelAtPeriodEnd = cancelAtPeriodEnd != 0
	s.CurrentPeriodStart, _ = time.Parse(timeLayout, periodStart)
	s.CurrentPeriodEnd, _ = time.Parse(timeLayout, periodEnd)
	s.CreatedAt, _ = time.Parse(timeLayout, createdAt)
	s.UpdatedAt, _ = time.Parse(timeLayout, updatedAt)
	return s, nil
}

func (r *Repository) UpsertSubscription(ctx context.Context, s Subscription) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO user_subscriptions (id, user_id, plan_id, status, current_period_start, current_period_end,
		  cancel_at_period_end, workflow_run_id, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(user_id) DO UPDATE SET
		   plan_id = excluded.plan_id,
		   status = excluded.status,
		   current_period_start = excluded.current_period_start,
		   current_period_end = excluded.current_period_end,
		   cancel_at_period_end = excluded.cancel_at_period_end,
		   workflow_run_id = excluded.workflow_run_id,
		   updated_at = excluded.updated_at`,
		s.ID, s.UserID, s.PlanID, s.Status,
		s.CurrentPeriodStart.UTC().Format(timeLayout),
		s.CurrentPeriodEnd.UTC().Format(timeLayout),
		boolToInt(s.CancelAtPeriodEnd), s.WorkflowRunID,
		s.CreatedAt.UTC().Format(timeLayout),
		s.UpdatedAt.UTC().Format(timeLayout),
	)
	if err != nil {
		return fmt.Errorf("upsert subscription: %w", err)
	}
	return nil
}

func (r *Repository) CreatePaymentOrder(ctx context.Context, po PaymentOrder) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO payment_orders (id, user_id, workflow_run_id, amount_cents, status, paid_at, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		po.ID, po.UserID, po.WorkflowRunID, po.AmountCents, po.Status,
		nullableTimeStr(po.PaidAt),
		po.CreatedAt.UTC().Format(timeLayout),
		po.UpdatedAt.UTC().Format(timeLayout),
	)
	if err != nil {
		return fmt.Errorf("create payment order: %w", err)
	}
	return nil
}

func (r *Repository) GetPaymentOrder(ctx context.Context, id string) (PaymentOrder, error) {
	var po PaymentOrder
	var paidAt sql.NullString
	var createdAt, updatedAt string
	err := r.db.QueryRowContext(ctx,
		`SELECT id, user_id, workflow_run_id, amount_cents, status, paid_at, created_at, updated_at
		 FROM payment_orders WHERE id = ?`, id,
	).Scan(&po.ID, &po.UserID, &po.WorkflowRunID, &po.AmountCents, &po.Status, &paidAt, &createdAt, &updatedAt)
	if err == sql.ErrNoRows {
		return PaymentOrder{}, fmt.Errorf("payment order %s not found", id)
	}
	if err != nil {
		return PaymentOrder{}, fmt.Errorf("get payment order: %w", err)
	}
	po.PaidAt = parseNullableTime(paidAt)
	po.CreatedAt, _ = time.Parse(timeLayout, createdAt)
	po.UpdatedAt, _ = time.Parse(timeLayout, updatedAt)
	return po, nil
}

func (r *Repository) GetPaymentOrderByRun(ctx context.Context, runID string) (PaymentOrder, error) {
	var po PaymentOrder
	var paidAt sql.NullString
	var createdAt, updatedAt string
	err := r.db.QueryRowContext(ctx,
		`SELECT id, user_id, workflow_run_id, amount_cents, status, paid_at, created_at, updated_at
		 FROM payment_orders WHERE workflow_run_id = ?`, runID,
	).Scan(&po.ID, &po.UserID, &po.WorkflowRunID, &po.AmountCents, &po.Status, &paidAt, &createdAt, &updatedAt)
	if err == sql.ErrNoRows {
		return PaymentOrder{}, fmt.Errorf("payment order for run %s not found", runID)
	}
	if err != nil {
		return PaymentOrder{}, fmt.Errorf("get payment order by run: %w", err)
	}
	po.PaidAt = parseNullableTime(paidAt)
	po.CreatedAt, _ = time.Parse(timeLayout, createdAt)
	po.UpdatedAt, _ = time.Parse(timeLayout, updatedAt)
	return po, nil
}

func (r *Repository) MarkPaymentPaid(ctx context.Context, orderID string) error {
	now := time.Now()
	_, err := r.db.ExecContext(ctx,
		`UPDATE payment_orders SET status = 'paid', paid_at = ?, updated_at = ? WHERE id = ?`,
		now.UTC().Format(timeLayout), now.UTC().Format(timeLayout), orderID,
	)
	if err != nil {
		return fmt.Errorf("mark payment paid: %w", err)
	}
	return nil
}

func (r *Repository) UpsertEntitlement(ctx context.Context, e Entitlement) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO user_entitlements (id, user_id, feature, granted_at, expires_at)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(user_id, feature) DO UPDATE SET
		   granted_at = excluded.granted_at,
		   expires_at = excluded.expires_at`,
		e.ID, e.UserID, e.Feature, e.GrantedAt.UTC().Format(timeLayout),
		nullableTimeStr(e.ExpiresAt),
	)
	if err != nil {
		return fmt.Errorf("upsert entitlement: %w", err)
	}
	return nil
}

func (r *Repository) SetRunContext(ctx context.Context, rc RunContext) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT OR REPLACE INTO membership_run_context (workflow_run_id, user_id, plan_id, payment_order_id)
		 VALUES (?, ?, ?, ?)`,
		rc.WorkflowRunID, rc.UserID, rc.PlanID, rc.PaymentOrderID,
	)
	if err != nil {
		return fmt.Errorf("set membership run context: %w", err)
	}
	return nil
}

func (r *Repository) GetRunContext(ctx context.Context, runID string) (RunContext, error) {
	var rc RunContext
	err := r.db.QueryRowContext(ctx,
		`SELECT workflow_run_id, user_id, plan_id, payment_order_id
		 FROM membership_run_context WHERE workflow_run_id = ?`, runID,
	).Scan(&rc.WorkflowRunID, &rc.UserID, &rc.PlanID, &rc.PaymentOrderID)
	if err == sql.ErrNoRows {
		return RunContext{}, fmt.Errorf("no membership run context for run %s", runID)
	}
	if err != nil {
		return RunContext{}, fmt.Errorf("get membership run context: %w", err)
	}
	return rc, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nullableTimeStr(t *time.Time) sql.NullString {
	if t == nil {
		return sql.NullString{Valid: false}
	}
	return sql.NullString{String: t.UTC().Format(timeLayout), Valid: true}
}

func parseNullableTime(ns sql.NullString) *time.Time {
	if !ns.Valid || ns.String == "" {
		return nil
	}
	t, err := time.Parse(timeLayout, ns.String)
	if err != nil {
		return nil
	}
	return &t
}
