package compliance

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
)

type ModerationRecord struct {
	ID          string
	UserID      string
	RunID       string
	ContentType string // user_input | ai_output
	ContentHash string
	KeywordHit  bool
	AIScore     float64
	Decision    string // pass | human_review | reject
	ReviewedBy  string
	CreatedAt   time.Time
	ExpiresAt   time.Time
}

type ViolationRecord struct {
	ID             string
	UserID         string
	ModerationID   string
	ViolationType  string
	Severity       string // low | medium | high | critical
	ActionTaken    string // warn | suspend_7d | suspend_permanent
	CreatedAt      time.Time
}

type Complaint struct {
	ID                 string
	ComplainantUserID  string
	TargetType         string // ai_output | user | billing | other
	TargetID           string
	Category           string // ai_quality | privacy | abuse | billing | other
	Description        string
	EvidenceJSON       string
	Status             string // pending | assigned | resolved | rejected | escalated
	AssignedTo         string
	Resolution         string
	WorkflowRunID      string
	CreatedAt          time.Time
	ResolvedAt         *time.Time
}

type DataExportRequest struct {
	ID            string
	UserID        string
	WorkflowRunID string
	Status        string // pending | collecting | packaging | ready | downloaded | expired
	DownloadToken string
	FilePath      string
	ExpiresAt     *time.Time
	CreatedAt     time.Time
	CompletedAt   *time.Time
}

type RunContext struct {
	WorkflowRunID string
	UserID        string
	TargetType    string // moderation | complaint | data_export
	TargetID      string
}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) CreateModerationRecord(ctx context.Context, userID, runID, contentType, contentHash string) (ModerationRecord, error) {
	id := uuid.New().String()
	now := time.Now().UTC()
	expiresAt := now.AddDate(0, 0, 90)
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO moderation_records
			(id, user_id, workflow_run_id, content_type, content_hash, keyword_hit, ai_score, decision, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, 0, 0.0, 'pending', ?, ?)`,
		id, userID, runID, contentType, contentHash,
		now.Format(time.RFC3339), expiresAt.Format(time.RFC3339),
	)
	if err != nil {
		return ModerationRecord{}, fmt.Errorf("create moderation record: %w", err)
	}
	return ModerationRecord{
		ID: id, UserID: userID, RunID: runID,
		ContentType: contentType, ContentHash: contentHash,
		Decision: "pending", CreatedAt: now, ExpiresAt: expiresAt,
	}, nil
}

func (r *Repository) UpdateModerationDecision(ctx context.Context, id, decision string, aiScore float64, keywordHit bool) error {
	kh := 0
	if keywordHit {
		kh = 1
	}
	_, err := r.db.ExecContext(ctx,
		`UPDATE moderation_records SET decision = ?, ai_score = ?, keyword_hit = ? WHERE id = ?`,
		decision, aiScore, kh, id,
	)
	return err
}

func (r *Repository) GetModerationRecord(ctx context.Context, id string) (ModerationRecord, error) {
	var m ModerationRecord
	var createdAt, expiresAt string
	var keywordHit int
	err := r.db.QueryRowContext(ctx,
		`SELECT id, user_id, workflow_run_id, content_type, content_hash, keyword_hit, ai_score, decision, created_at, expires_at
		 FROM moderation_records WHERE id = ?`, id,
	).Scan(&m.ID, &m.UserID, &m.RunID, &m.ContentType, &m.ContentHash,
		&keywordHit, &m.AIScore, &m.Decision, &createdAt, &expiresAt)
	if err != nil {
		return ModerationRecord{}, fmt.Errorf("get moderation record: %w", err)
	}
	m.KeywordHit = keywordHit == 1
	m.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	m.ExpiresAt, _ = time.Parse(time.RFC3339, expiresAt)
	return m, nil
}

func (r *Repository) GetModerationRecordByRun(ctx context.Context, runID string) (ModerationRecord, error) {
	var m ModerationRecord
	var createdAt, expiresAt string
	var keywordHit int
	err := r.db.QueryRowContext(ctx,
		`SELECT id, user_id, workflow_run_id, content_type, content_hash, keyword_hit, ai_score, decision, created_at, expires_at
		 FROM moderation_records WHERE workflow_run_id = ?`, runID,
	).Scan(&m.ID, &m.UserID, &m.RunID, &m.ContentType, &m.ContentHash,
		&keywordHit, &m.AIScore, &m.Decision, &createdAt, &expiresAt)
	if err != nil {
		return ModerationRecord{}, fmt.Errorf("get moderation record by run: %w", err)
	}
	m.KeywordHit = keywordHit == 1
	m.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	m.ExpiresAt, _ = time.Parse(time.RFC3339, expiresAt)
	return m, nil
}

func (r *Repository) CountViolations(ctx context.Context, userID string) (int, error) {
	var count int
	r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM violation_records WHERE user_id = ?`, userID,
	).Scan(&count)
	return count, nil
}

func (r *Repository) CreateViolation(ctx context.Context, userID, moderationID, violationType, severity, action string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO violation_records (id, user_id, moderation_id, violation_type, severity, action_taken, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		uuid.New().String(), userID, moderationID, violationType, severity, action,
		time.Now().UTC().Format(time.RFC3339),
	)
	return err
}

func (r *Repository) CreateComplaint(ctx context.Context, complainantID, targetType, targetID, category, description, runID string) (Complaint, error) {
	id := uuid.New().String()
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO complaints
			(id, complainant_user_id, target_type, target_id, category, description, status, workflow_run_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, 'pending', ?, ?)`,
		id, complainantID, targetType, targetID, category, description, runID, now,
	)
	if err != nil {
		return Complaint{}, fmt.Errorf("create complaint: %w", err)
	}
	return Complaint{
		ID: id, ComplainantUserID: complainantID,
		TargetType: targetType, TargetID: targetID,
		Category: category, Description: description,
		Status: "pending", WorkflowRunID: runID,
	}, nil
}

func (r *Repository) GetComplaintByRun(ctx context.Context, runID string) (Complaint, error) {
	var c Complaint
	var createdAt string
	var targetID, assignedTo, resolution sql.NullString
	err := r.db.QueryRowContext(ctx,
		`SELECT id, complainant_user_id, target_type, COALESCE(target_id,''), category, description,
		        status, COALESCE(assigned_to,''), COALESCE(resolution,''), workflow_run_id, created_at
		 FROM complaints WHERE workflow_run_id = ?`, runID,
	).Scan(&c.ID, &c.ComplainantUserID, &c.TargetType, &targetID, &c.Category, &c.Description,
		&c.Status, &assignedTo, &resolution, &c.WorkflowRunID, &createdAt)
	if err != nil {
		return Complaint{}, fmt.Errorf("get complaint by run: %w", err)
	}
	_ = targetID
	_ = assignedTo
	_ = resolution
	c.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	return c, nil
}

func (r *Repository) UpdateComplaintStatus(ctx context.Context, id, status string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE complaints SET status = ? WHERE id = ?`, status, id,
	)
	return err
}

func (r *Repository) ResolveComplaint(ctx context.Context, id, resolution string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := r.db.ExecContext(ctx,
		`UPDATE complaints SET status = 'resolved', resolution = ?, resolved_at = ? WHERE id = ?`,
		resolution, now, id,
	)
	return err
}

func (r *Repository) ListComplaintsByUser(ctx context.Context, userID string) ([]Complaint, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, complainant_user_id, target_type, COALESCE(target_id,''), category,
		        description, status, COALESCE(assigned_to,''), COALESCE(resolution,''), workflow_run_id, created_at
		 FROM complaints WHERE complainant_user_id = ? ORDER BY created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Complaint
	for rows.Next() {
		var c Complaint
		var createdAt string
		if err := rows.Scan(&c.ID, &c.ComplainantUserID, &c.TargetType, &c.TargetID, &c.Category,
			&c.Description, &c.Status, &c.AssignedTo, &c.Resolution, &c.WorkflowRunID, &createdAt); err != nil {
			return nil, err
		}
		c.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		out = append(out, c)
	}
	return out, nil
}

func (r *Repository) CreateDataExportRequest(ctx context.Context, userID, runID string) (DataExportRequest, error) {
	id := uuid.New().String()
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO data_export_requests (id, user_id, workflow_run_id, status, created_at)
		VALUES (?, ?, ?, 'pending', ?)`,
		id, userID, runID, now,
	)
	if err != nil {
		return DataExportRequest{}, fmt.Errorf("create data export request: %w", err)
	}
	return DataExportRequest{ID: id, UserID: userID, WorkflowRunID: runID, Status: "pending"}, nil
}

func (r *Repository) GetDataExportByRun(ctx context.Context, runID string) (DataExportRequest, error) {
	var req DataExportRequest
	var createdAt string
	var downloadToken, filePath sql.NullString
	err := r.db.QueryRowContext(ctx,
		`SELECT id, user_id, workflow_run_id, status, COALESCE(download_token,''), COALESCE(file_path,''), created_at
		 FROM data_export_requests WHERE workflow_run_id = ?`, runID,
	).Scan(&req.ID, &req.UserID, &req.WorkflowRunID, &req.Status, &downloadToken, &filePath, &createdAt)
	if err != nil {
		return DataExportRequest{}, fmt.Errorf("get data export by run: %w", err)
	}
	_ = downloadToken
	_ = filePath
	req.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	return req, nil
}

func (r *Repository) UpdateDataExportStatus(ctx context.Context, id, status, token, filePath string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE data_export_requests SET status = ?, download_token = ?, file_path = ? WHERE id = ?`,
		status, token, filePath, id,
	)
	return err
}

func (r *Repository) GetDataExportByToken(ctx context.Context, token string) (DataExportRequest, error) {
	var req DataExportRequest
	var createdAt string
	err := r.db.QueryRowContext(ctx,
		`SELECT id, user_id, workflow_run_id, status, COALESCE(download_token,''), COALESCE(file_path,''), created_at
		 FROM data_export_requests WHERE download_token = ?`, token,
	).Scan(&req.ID, &req.UserID, &req.WorkflowRunID, &req.Status, &req.DownloadToken, &req.FilePath, &createdAt)
	if err != nil {
		return DataExportRequest{}, fmt.Errorf("get data export by token: %w", err)
	}
	req.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	return req, nil
}

func (r *Repository) SetRunContext(ctx context.Context, rc RunContext) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT OR REPLACE INTO compliance_run_context (workflow_run_id, user_id, target_type, target_id)
		VALUES (?, ?, ?, ?)`,
		rc.WorkflowRunID, rc.UserID, rc.TargetType, rc.TargetID,
	)
	return err
}

func (r *Repository) GetRunContext(ctx context.Context, runID string) (RunContext, error) {
	var rc RunContext
	err := r.db.QueryRowContext(ctx,
		`SELECT workflow_run_id, user_id, target_type, target_id FROM compliance_run_context WHERE workflow_run_id = ?`,
		runID,
	).Scan(&rc.WorkflowRunID, &rc.UserID, &rc.TargetType, &rc.TargetID)
	if err != nil {
		return RunContext{}, fmt.Errorf("get compliance run context: %w", err)
	}
	return rc, nil
}
