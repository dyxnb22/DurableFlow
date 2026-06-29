package userlifecycle

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

const timeLayout = time.RFC3339

type User struct {
	ID              string
	Email           string
	Username        string
	Status          string
	EmailVerified   bool
	SuspensionType  string
	SuspensionUntil *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type UserRunContext struct {
	WorkflowRunID string
	UserID        string
	ExtraJSON     string
}

type DeletionRequest struct {
	ID            string
	UserID        string
	WorkflowRunID string
	Status        string
	ConfirmedAt   *time.Time
	CreatedAt     time.Time
}

type SuspensionRecord struct {
	ID             string
	UserID         string
	WorkflowRunID  string
	Reason         string
	SuspensionType string
	SuspendedUntil *time.Time
	CreatedAt      time.Time
}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) CreateUser(ctx context.Context, u User) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO users (id, email, username, status, email_verified, suspension_type, suspension_until, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		u.ID, u.Email, u.Username, u.Status, boolToInt(u.EmailVerified),
		u.SuspensionType, nullableTimeStr(u.SuspensionUntil),
		u.CreatedAt.UTC().Format(timeLayout),
		u.UpdatedAt.UTC().Format(timeLayout),
	)
	if err != nil {
		return fmt.Errorf("create user: %w", err)
	}
	return nil
}

func (r *Repository) GetUser(ctx context.Context, id string) (User, error) {
	var u User
	var emailVerified int
	var suspUntil sql.NullString
	var createdAt, updatedAt string

	err := r.db.QueryRowContext(ctx,
		`SELECT id, email, username, status, email_verified, suspension_type, suspension_until, created_at, updated_at
		 FROM users WHERE id = ?`, id,
	).Scan(&u.ID, &u.Email, &u.Username, &u.Status, &emailVerified,
		&u.SuspensionType, &suspUntil, &createdAt, &updatedAt)
	if err == sql.ErrNoRows {
		return User{}, fmt.Errorf("user %s not found", id)
	}
	if err != nil {
		return User{}, fmt.Errorf("get user: %w", err)
	}
	u.EmailVerified = emailVerified != 0
	u.SuspensionUntil = parseNullableTime(suspUntil)
	u.CreatedAt, _ = time.Parse(timeLayout, createdAt)
	u.UpdatedAt, _ = time.Parse(timeLayout, updatedAt)
	return u, nil
}

func (r *Repository) UpdateUser(ctx context.Context, u User) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE users SET email=?, username=?, status=?, email_verified=?, suspension_type=?, suspension_until=?, updated_at=? WHERE id=?`,
		u.Email, u.Username, u.Status, boolToInt(u.EmailVerified),
		u.SuspensionType, nullableTimeStr(u.SuspensionUntil),
		u.UpdatedAt.UTC().Format(timeLayout), u.ID,
	)
	if err != nil {
		return fmt.Errorf("update user: %w", err)
	}
	return nil
}

func (r *Repository) SetUserRunContext(ctx context.Context, urc UserRunContext) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT OR REPLACE INTO user_run_context (workflow_run_id, user_id, extra_json) VALUES (?, ?, ?)`,
		urc.WorkflowRunID, urc.UserID, urc.ExtraJSON,
	)
	if err != nil {
		return fmt.Errorf("set user run context: %w", err)
	}
	return nil
}

func (r *Repository) GetUserIDByRun(ctx context.Context, runID string) (string, error) {
	var userID string
	err := r.db.QueryRowContext(ctx,
		`SELECT user_id FROM user_run_context WHERE workflow_run_id = ?`, runID,
	).Scan(&userID)
	if err == sql.ErrNoRows {
		return "", fmt.Errorf("no run context for run %s", runID)
	}
	if err != nil {
		return "", fmt.Errorf("get user id by run: %w", err)
	}
	return userID, nil
}

func (r *Repository) CreateDeletionRequest(ctx context.Context, dr DeletionRequest) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO deletion_requests (id, user_id, workflow_run_id, status, confirmed_at, created_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		dr.ID, dr.UserID, dr.WorkflowRunID, dr.Status,
		nullableTimeStr(dr.ConfirmedAt),
		dr.CreatedAt.UTC().Format(timeLayout),
	)
	if err != nil {
		return fmt.Errorf("create deletion request: %w", err)
	}
	return nil
}

func (r *Repository) GetDeletionRequestByRun(ctx context.Context, runID string) (DeletionRequest, error) {
	var dr DeletionRequest
	var confirmedAt sql.NullString
	var createdAt string

	err := r.db.QueryRowContext(ctx,
		`SELECT id, user_id, workflow_run_id, status, confirmed_at, created_at
		 FROM deletion_requests WHERE workflow_run_id = ?`, runID,
	).Scan(&dr.ID, &dr.UserID, &dr.WorkflowRunID, &dr.Status, &confirmedAt, &createdAt)
	if err == sql.ErrNoRows {
		return DeletionRequest{}, fmt.Errorf("deletion request for run %s not found", runID)
	}
	if err != nil {
		return DeletionRequest{}, fmt.Errorf("get deletion request: %w", err)
	}
	dr.ConfirmedAt = parseNullableTime(confirmedAt)
	dr.CreatedAt, _ = time.Parse(timeLayout, createdAt)
	return dr, nil
}

func (r *Repository) ConfirmDeletion(ctx context.Context, runID string) error {
	now := time.Now().UTC().Format(timeLayout)
	_, err := r.db.ExecContext(ctx,
		`UPDATE deletion_requests SET status = 'confirmed', confirmed_at = ? WHERE workflow_run_id = ?`,
		now, runID,
	)
	if err != nil {
		return fmt.Errorf("confirm deletion: %w", err)
	}
	return nil
}

func (r *Repository) CreateSuspensionRecord(ctx context.Context, sr SuspensionRecord) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO suspension_records (id, user_id, workflow_run_id, reason, suspension_type, suspended_until, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		sr.ID, sr.UserID, sr.WorkflowRunID, sr.Reason, sr.SuspensionType,
		nullableTimeStr(sr.SuspendedUntil),
		sr.CreatedAt.UTC().Format(timeLayout),
	)
	if err != nil {
		return fmt.Errorf("create suspension record: %w", err)
	}
	return nil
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
