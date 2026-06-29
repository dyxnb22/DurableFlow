package growth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"fmt"
	"math/big"
	"time"

	"github.com/google/uuid"
)

type ReferralCode struct {
	ID             string
	UserID         string
	Code           string
	TotalInvited   int
	TotalRewarded  int
	MaxRewardCount int
	CreatedAt      time.Time
}

type ReferralRecord struct {
	ID             string
	InviterUserID  string
	InviteeUserID  string
	WorkflowRunID  string
	Status         string // pending | triggered | completed | expired
	TriggeredAt    *time.Time
	CompletedAt    *time.Time
	ExpiresAt      time.Time
	CreatedAt      time.Time
}

type Promotion struct {
	ID             string
	Name           string
	Type           string // instant | ranking | milestone
	ConfigJSON     string
	EligibilityJSON string
	StartAt        time.Time
	EndAt          time.Time
	Status         string // draft | active | ended | settled
	CreatedAt      time.Time
}

type PromotionParticipation struct {
	ID            string
	PromotionID   string
	UserID        string
	WorkflowRunID string
	Score         int
	RewardStatus  string // pending | granted | skipped
	JoinedAt      time.Time
}

type RunContext struct {
	WorkflowRunID string
	UserID        string
	RefType       string // referral | share | promotion
	RefID         string // referral_record_id | share_token | promotion_id
}

const codeChars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func generateCode() (string, error) {
	b := make([]byte, 8)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(codeChars))))
		if err != nil {
			return "", err
		}
		b[i] = codeChars[n.Int64()]
	}
	return string(b), nil
}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) GetOrCreateReferralCode(ctx context.Context, userID string) (ReferralCode, error) {
	var rc ReferralCode
	var createdAt string
	err := r.db.QueryRowContext(ctx,
		`SELECT id, user_id, code, total_invited, total_rewarded, max_reward_count, created_at
		 FROM referral_codes WHERE user_id = ?`, userID,
	).Scan(&rc.ID, &rc.UserID, &rc.Code, &rc.TotalInvited, &rc.TotalRewarded, &rc.MaxRewardCount, &createdAt)
	if err == nil {
		rc.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		return rc, nil
	}
	if err != sql.ErrNoRows {
		return ReferralCode{}, fmt.Errorf("get referral code: %w", err)
	}
	// Create new code.
	code, err := generateCode()
	if err != nil {
		return ReferralCode{}, fmt.Errorf("generate code: %w", err)
	}
	id := uuid.New().String()
	now := time.Now().UTC().Format(time.RFC3339)
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO referral_codes (id, user_id, code, total_invited, total_rewarded, max_reward_count, created_at)
		VALUES (?, ?, ?, 0, 0, 20, ?)`,
		id, userID, code, now,
	)
	if err != nil {
		return ReferralCode{}, fmt.Errorf("create referral code: %w", err)
	}
	return ReferralCode{ID: id, UserID: userID, Code: code, MaxRewardCount: 20}, nil
}

func (r *Repository) GetReferralCodeByCode(ctx context.Context, code string) (ReferralCode, error) {
	var rc ReferralCode
	var createdAt string
	err := r.db.QueryRowContext(ctx,
		`SELECT id, user_id, code, total_invited, total_rewarded, max_reward_count, created_at
		 FROM referral_codes WHERE code = ?`, code,
	).Scan(&rc.ID, &rc.UserID, &rc.Code, &rc.TotalInvited, &rc.TotalRewarded, &rc.MaxRewardCount, &createdAt)
	if err != nil {
		return ReferralCode{}, fmt.Errorf("get referral code by code: %w", err)
	}
	rc.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	return rc, nil
}

func (r *Repository) CreateReferralRecord(ctx context.Context, inviterID, inviteeID, runID string) (ReferralRecord, error) {
	id := uuid.New().String()
	now := time.Now().UTC()
	expiresAt := now.AddDate(0, 0, 30)
	_, err := r.db.ExecContext(ctx, `
		INSERT OR IGNORE INTO referral_records
			(id, inviter_user_id, invitee_user_id, workflow_run_id, status, expires_at, created_at)
		VALUES (?, ?, ?, ?, 'pending', ?, ?)`,
		id, inviterID, inviteeID, runID,
		expiresAt.Format(time.RFC3339), now.Format(time.RFC3339),
	)
	if err != nil {
		return ReferralRecord{}, fmt.Errorf("create referral record: %w", err)
	}
	return ReferralRecord{
		ID: id, InviterUserID: inviterID, InviteeUserID: inviteeID,
		WorkflowRunID: runID, Status: "pending",
		ExpiresAt: expiresAt, CreatedAt: now,
	}, nil
}

func (r *Repository) GetReferralRecord(ctx context.Context, id string) (ReferralRecord, error) {
	var rec ReferralRecord
	var expiresAt, createdAt string
	err := r.db.QueryRowContext(ctx,
		`SELECT id, inviter_user_id, invitee_user_id, workflow_run_id, status, expires_at, created_at
		 FROM referral_records WHERE id = ?`, id,
	).Scan(&rec.ID, &rec.InviterUserID, &rec.InviteeUserID, &rec.WorkflowRunID, &rec.Status, &expiresAt, &createdAt)
	if err != nil {
		return ReferralRecord{}, fmt.Errorf("get referral record: %w", err)
	}
	rec.ExpiresAt, _ = time.Parse(time.RFC3339, expiresAt)
	rec.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	return rec, nil
}

func (r *Repository) UpdateReferralStatus(ctx context.Context, id, status string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE referral_records SET status = ? WHERE id = ?`, status, id,
	)
	return err
}

func (r *Repository) ListReferralRecords(ctx context.Context, inviterID string) ([]ReferralRecord, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, inviter_user_id, invitee_user_id, workflow_run_id, status, expires_at, created_at
		 FROM referral_records WHERE inviter_user_id = ? ORDER BY created_at DESC`,
		inviterID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ReferralRecord
	for rows.Next() {
		var rec ReferralRecord
		var expiresAt, createdAt string
		if err := rows.Scan(&rec.ID, &rec.InviterUserID, &rec.InviteeUserID, &rec.WorkflowRunID, &rec.Status, &expiresAt, &createdAt); err != nil {
			return nil, err
		}
		rec.ExpiresAt, _ = time.Parse(time.RFC3339, expiresAt)
		rec.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		out = append(out, rec)
	}
	return out, nil
}

func (r *Repository) ListActivePromotions(ctx context.Context) ([]Promotion, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, name, type, config_json, COALESCE(eligibility_json,''), start_at, end_at, status, created_at
		 FROM promotions WHERE status = 'active' AND start_at <= ? AND end_at >= ?
		 ORDER BY start_at DESC`,
		now, now,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Promotion
	for rows.Next() {
		var p Promotion
		var startAt, endAt, createdAt string
		if err := rows.Scan(&p.ID, &p.Name, &p.Type, &p.ConfigJSON, &p.EligibilityJSON, &startAt, &endAt, &p.Status, &createdAt); err != nil {
			return nil, err
		}
		p.StartAt, _ = time.Parse(time.RFC3339, startAt)
		p.EndAt, _ = time.Parse(time.RFC3339, endAt)
		p.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		out = append(out, p)
	}
	return out, nil
}

func (r *Repository) GetPromotion(ctx context.Context, id string) (Promotion, error) {
	var p Promotion
	var startAt, endAt, createdAt string
	err := r.db.QueryRowContext(ctx,
		`SELECT id, name, type, config_json, COALESCE(eligibility_json,''), start_at, end_at, status, created_at
		 FROM promotions WHERE id = ?`, id,
	).Scan(&p.ID, &p.Name, &p.Type, &p.ConfigJSON, &p.EligibilityJSON, &startAt, &endAt, &p.Status, &createdAt)
	if err != nil {
		return Promotion{}, fmt.Errorf("get promotion: %w", err)
	}
	p.StartAt, _ = time.Parse(time.RFC3339, startAt)
	p.EndAt, _ = time.Parse(time.RFC3339, endAt)
	p.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	return p, nil
}

func (r *Repository) CreatePromotion(ctx context.Context, name, ptype, configJSON string, startAt, endAt time.Time) (Promotion, error) {
	id := uuid.New().String()
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO promotions (id, name, type, config_json, start_at, end_at, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?, 'active', ?)`,
		id, name, ptype, configJSON,
		startAt.Format(time.RFC3339), endAt.Format(time.RFC3339), now,
	)
	if err != nil {
		return Promotion{}, fmt.Errorf("create promotion: %w", err)
	}
	return Promotion{ID: id, Name: name, Type: ptype, Status: "active"}, nil
}

func (r *Repository) CreateParticipation(ctx context.Context, promotionID, userID, runID string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT OR IGNORE INTO promotion_participations
			(id, promotion_id, user_id, workflow_run_id, score, reward_status, joined_at)
		VALUES (?, ?, ?, ?, 0, 'pending', ?)`,
		uuid.New().String(), promotionID, userID, runID,
		time.Now().UTC().Format(time.RFC3339),
	)
	return err
}

func (r *Repository) SetRunContext(ctx context.Context, rc RunContext) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT OR REPLACE INTO growth_run_context (workflow_run_id, user_id, ref_type, ref_id)
		VALUES (?, ?, ?, ?)`,
		rc.WorkflowRunID, rc.UserID, rc.RefType, rc.RefID,
	)
	return err
}

func (r *Repository) GetRunContext(ctx context.Context, runID string) (RunContext, error) {
	var rc RunContext
	err := r.db.QueryRowContext(ctx,
		`SELECT workflow_run_id, user_id, ref_type, ref_id FROM growth_run_context WHERE workflow_run_id = ?`,
		runID,
	).Scan(&rc.WorkflowRunID, &rc.UserID, &rc.RefType, &rc.RefID)
	if err != nil {
		return RunContext{}, fmt.Errorf("get growth run context: %w", err)
	}
	return rc, nil
}
