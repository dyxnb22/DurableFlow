package campaigns

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
)

type Campaign struct {
	ID                 string
	Name               string
	Type               string // instant_reward | ranking | milestone | lottery
	Status             string // draft | active | settling | settled | aborted
	ConfigJSON         string
	TargetAudienceJSON string
	LaunchAt           *time.Time
	EndAt              time.Time
	WorkflowRunID      string
	CreatedBy          string
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

type CampaignParticipation struct {
	ID           string
	CampaignID   string
	UserID       string
	Score        int
	RewardStatus string // pending | granted | skipped
	JoinedAt     time.Time
}

type NotificationTask struct {
	ID               string
	CampaignID       string
	WorkflowRunID    string
	TotalTargets     int
	ProcessedOffset  int
	SuccessCount     int
	FailureCount     int
	Status           string // running | completed | failed
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

type RunContext struct {
	WorkflowRunID string
	CampaignID    string
	Action        string // launch | notify | settle
}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) CreateCampaign(ctx context.Context, name, ctype, configJSON, createdBy string, endAt time.Time) (Campaign, error) {
	id := uuid.New().String()
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO campaigns
			(id, name, type, status, config_json, end_at, created_by, created_at, updated_at)
		VALUES (?, ?, ?, 'draft', ?, ?, ?, ?, ?)`,
		id, name, ctype, configJSON, endAt.Format(time.RFC3339), createdBy, now, now,
	)
	if err != nil {
		return Campaign{}, fmt.Errorf("create campaign: %w", err)
	}
	return Campaign{ID: id, Name: name, Type: ctype, Status: "draft", CreatedBy: createdBy, EndAt: endAt}, nil
}

func (r *Repository) GetCampaign(ctx context.Context, id string) (Campaign, error) {
	var c Campaign
	var endAt, createdAt, updatedAt string
	var launchAt sql.NullString
	err := r.db.QueryRowContext(ctx,
		`SELECT id, name, type, status, config_json, COALESCE(target_audience_json,''),
		        launch_at, end_at, COALESCE(workflow_run_id,''), created_by, created_at, updated_at
		 FROM campaigns WHERE id = ?`, id,
	).Scan(&c.ID, &c.Name, &c.Type, &c.Status, &c.ConfigJSON, &c.TargetAudienceJSON,
		&launchAt, &endAt, &c.WorkflowRunID, &c.CreatedBy, &createdAt, &updatedAt)
	if err != nil {
		return Campaign{}, fmt.Errorf("get campaign: %w", err)
	}
	c.EndAt, _ = time.Parse(time.RFC3339, endAt)
	c.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	c.UpdatedAt, _ = time.Parse(time.RFC3339, updatedAt)
	if launchAt.Valid && launchAt.String != "" {
		t, _ := time.Parse(time.RFC3339, launchAt.String)
		c.LaunchAt = &t
	}
	return c, nil
}

func (r *Repository) ListCampaigns(ctx context.Context) ([]Campaign, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, name, type, status, config_json, COALESCE(target_audience_json,''),
		        launch_at, end_at, COALESCE(workflow_run_id,''), created_by, created_at, updated_at
		 FROM campaigns ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Campaign
	for rows.Next() {
		var c Campaign
		var endAt, createdAt, updatedAt string
		var launchAt sql.NullString
		if err := rows.Scan(&c.ID, &c.Name, &c.Type, &c.Status, &c.ConfigJSON, &c.TargetAudienceJSON,
			&launchAt, &endAt, &c.WorkflowRunID, &c.CreatedBy, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		c.EndAt, _ = time.Parse(time.RFC3339, endAt)
		c.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		c.UpdatedAt, _ = time.Parse(time.RFC3339, updatedAt)
		out = append(out, c)
	}
	return out, nil
}

func (r *Repository) UpdateCampaignStatus(ctx context.Context, id, status string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE campaigns SET status = ?, updated_at = ? WHERE id = ?`,
		status, time.Now().UTC().Format(time.RFC3339), id,
	)
	return err
}

func (r *Repository) UpdateCampaignWorkflowRun(ctx context.Context, id, runID string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE campaigns SET workflow_run_id = ?, updated_at = ? WHERE id = ?`,
		runID, time.Now().UTC().Format(time.RFC3339), id,
	)
	return err
}

func (r *Repository) CreateNotificationTask(ctx context.Context, campaignID, runID string, totalTargets int) (NotificationTask, error) {
	id := uuid.New().String()
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO notification_tasks
			(id, campaign_id, workflow_run_id, total_targets, processed_offset, success_count, failure_count, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, 0, 0, 0, 'running', ?, ?)`,
		id, campaignID, runID, totalTargets, now, now,
	)
	if err != nil {
		return NotificationTask{}, fmt.Errorf("create notification task: %w", err)
	}
	return NotificationTask{ID: id, CampaignID: campaignID, WorkflowRunID: runID, TotalTargets: totalTargets, Status: "running"}, nil
}

func (r *Repository) GetNotificationTask(ctx context.Context, id string) (NotificationTask, error) {
	var t NotificationTask
	var createdAt, updatedAt string
	err := r.db.QueryRowContext(ctx,
		`SELECT id, campaign_id, workflow_run_id, total_targets, processed_offset,
		        success_count, failure_count, status, created_at, updated_at
		 FROM notification_tasks WHERE id = ?`, id,
	).Scan(&t.ID, &t.CampaignID, &t.WorkflowRunID, &t.TotalTargets, &t.ProcessedOffset,
		&t.SuccessCount, &t.FailureCount, &t.Status, &createdAt, &updatedAt)
	if err != nil {
		return NotificationTask{}, fmt.Errorf("get notification task: %w", err)
	}
	t.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	t.UpdatedAt, _ = time.Parse(time.RFC3339, updatedAt)
	return t, nil
}

func (r *Repository) GetNotificationTaskByRun(ctx context.Context, runID string) (NotificationTask, error) {
	var t NotificationTask
	var createdAt, updatedAt string
	err := r.db.QueryRowContext(ctx,
		`SELECT id, campaign_id, workflow_run_id, total_targets, processed_offset,
		        success_count, failure_count, status, created_at, updated_at
		 FROM notification_tasks WHERE workflow_run_id = ?`, runID,
	).Scan(&t.ID, &t.CampaignID, &t.WorkflowRunID, &t.TotalTargets, &t.ProcessedOffset,
		&t.SuccessCount, &t.FailureCount, &t.Status, &createdAt, &updatedAt)
	if err != nil {
		return NotificationTask{}, fmt.Errorf("get notification task by run: %w", err)
	}
	t.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	t.UpdatedAt, _ = time.Parse(time.RFC3339, updatedAt)
	return t, nil
}

func (r *Repository) UpdateNotificationOffset(ctx context.Context, taskID string, offset, success, failure int) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE notification_tasks SET processed_offset = ?, success_count = ?, failure_count = ?, updated_at = ? WHERE id = ?`,
		offset, success, failure, time.Now().UTC().Format(time.RFC3339), taskID,
	)
	return err
}

func (r *Repository) CompleteNotificationTask(ctx context.Context, taskID string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE notification_tasks SET status = 'completed', updated_at = ? WHERE id = ?`,
		time.Now().UTC().Format(time.RFC3339), taskID,
	)
	return err
}

func (r *Repository) ListPendingParticipants(ctx context.Context, campaignID string, limit, offset int) ([]CampaignParticipation, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, campaign_id, user_id, score, reward_status, joined_at
		 FROM campaign_participations
		 WHERE campaign_id = ? AND reward_status = 'pending'
		 ORDER BY joined_at LIMIT ? OFFSET ?`,
		campaignID, limit, offset,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CampaignParticipation
	for rows.Next() {
		var p CampaignParticipation
		var joinedAt string
		if err := rows.Scan(&p.ID, &p.CampaignID, &p.UserID, &p.Score, &p.RewardStatus, &joinedAt); err != nil {
			return nil, err
		}
		p.JoinedAt, _ = time.Parse(time.RFC3339, joinedAt)
		out = append(out, p)
	}
	return out, nil
}

func (r *Repository) AddParticipant(ctx context.Context, campaignID, userID string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT OR IGNORE INTO campaign_participations
			(id, campaign_id, user_id, score, reward_status, joined_at)
		VALUES (?, ?, ?, 0, 'pending', ?)`,
		uuid.New().String(), campaignID, userID,
		time.Now().UTC().Format(time.RFC3339),
	)
	return err
}

func (r *Repository) MarkParticipantRewarded(ctx context.Context, participationID string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE campaign_participations SET reward_status = 'granted' WHERE id = ?`, participationID,
	)
	return err
}

func (r *Repository) SetRunContext(ctx context.Context, rc RunContext) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT OR REPLACE INTO campaign_run_context (workflow_run_id, campaign_id, action)
		VALUES (?, ?, ?)`,
		rc.WorkflowRunID, rc.CampaignID, rc.Action,
	)
	return err
}

func (r *Repository) GetRunContext(ctx context.Context, runID string) (RunContext, error) {
	var rc RunContext
	err := r.db.QueryRowContext(ctx,
		`SELECT workflow_run_id, campaign_id, action FROM campaign_run_context WHERE workflow_run_id = ?`,
		runID,
	).Scan(&rc.WorkflowRunID, &rc.CampaignID, &rc.Action)
	if err != nil {
		return RunContext{}, fmt.Errorf("get campaign run context: %w", err)
	}
	return rc, nil
}
