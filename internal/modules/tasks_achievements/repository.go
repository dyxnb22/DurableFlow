package tasksachievements

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
)

type TaskDefinition struct {
	ID            string
	Name          string
	Type          string // daily | weekly | achievement | onboarding
	TriggerEvent  string
	ConditionJSON string
	RewardJSON    string
	IsActive      bool
	CreatedAt     time.Time
}

type TaskProgress struct {
	ID          string
	UserID      string
	TaskID      string
	PeriodKey   string
	Progress    int
	Status      string // active | completed | rewarded
	CompletedAt *time.Time
	RewardedAt  *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type CheckinRecord struct {
	ID            string
	UserID        string
	CheckinDate   string
	StreakCount   int
	WorkflowRunID string
	CreatedAt     time.Time
}

type AchievementRecord struct {
	ID            string
	UserID        string
	AchievementID string
	WorkflowRunID string
	UnlockedAt    time.Time
}

type RunContext struct {
	WorkflowRunID string
	UserID        string
	TaskID        string
	EventType     string
}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) SeedTaskDefinitions(ctx context.Context) error {
	tasks := []struct {
		id, name, ttype, trigger, cond, reward string
	}{
		{"daily-checkin", "每日签到", "daily", "checkin", `{"count":1}`, `{"credits":5}`},
		{"daily-chat-3", "今日对话3次", "daily", "chat_message", `{"count":3}`, `{"credits":10}`},
		{"daily-share", "每日分享", "daily", "share", `{"count":1}`, `{"credits":15}`},
		{"streak-7", "连续签到7天", "achievement", "checkin_streak", `{"streak":7}`, `{"credits":50}`},
		{"streak-30", "连续签到30天", "achievement", "checkin_streak", `{"streak":30}`, `{"credits":200}`},
		{"chat-100", "累计对话100次", "achievement", "chat_total", `{"total":100}`, `{"credits":200}`},
		{"first-recharge", "首次充值", "achievement", "recharge", `{"count":1}`, `{"credits":100}`},
	}
	now := time.Now().UTC().Format(time.RFC3339)
	for _, t := range tasks {
		_, err := r.db.ExecContext(ctx, `
			INSERT OR IGNORE INTO task_definitions
				(id, name, type, trigger_event, condition_json, reward_json, is_active, created_at)
			VALUES (?, ?, ?, ?, ?, ?, 1, ?)`,
			t.id, t.name, t.ttype, t.trigger, t.cond, t.reward, now,
		)
		if err != nil {
			return fmt.Errorf("seed task %s: %w", t.id, err)
		}
	}
	return nil
}

func (r *Repository) ListTasks(ctx context.Context) ([]TaskDefinition, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, name, type, trigger_event, condition_json, reward_json, is_active, created_at
		 FROM task_definitions WHERE is_active = 1 ORDER BY type, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TaskDefinition
	for rows.Next() {
		var t TaskDefinition
		var createdAt string
		var isActive int
		if err := rows.Scan(&t.ID, &t.Name, &t.Type, &t.TriggerEvent, &t.ConditionJSON, &t.RewardJSON, &isActive, &createdAt); err != nil {
			return nil, err
		}
		t.IsActive = isActive == 1
		t.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		out = append(out, t)
	}
	return out, nil
}

func (r *Repository) GetTask(ctx context.Context, id string) (TaskDefinition, error) {
	var t TaskDefinition
	var createdAt string
	var isActive int
	err := r.db.QueryRowContext(ctx,
		`SELECT id, name, type, trigger_event, condition_json, reward_json, is_active, created_at
		 FROM task_definitions WHERE id = ?`, id,
	).Scan(&t.ID, &t.Name, &t.Type, &t.TriggerEvent, &t.ConditionJSON, &t.RewardJSON, &isActive, &createdAt)
	if err != nil {
		return TaskDefinition{}, fmt.Errorf("get task: %w", err)
	}
	t.IsActive = isActive == 1
	t.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	return t, nil
}

// GetOrCreateProgress returns existing progress or creates a new one.
func (r *Repository) GetOrCreateProgress(ctx context.Context, userID, taskID, periodKey string) (TaskProgress, error) {
	var p TaskProgress
	var createdAt, updatedAt string
	err := r.db.QueryRowContext(ctx,
		`SELECT id, user_id, task_id, period_key, progress, status, created_at, updated_at
		 FROM user_task_progress WHERE user_id = ? AND task_id = ? AND period_key = ?`,
		userID, taskID, periodKey,
	).Scan(&p.ID, &p.UserID, &p.TaskID, &p.PeriodKey, &p.Progress, &p.Status, &createdAt, &updatedAt)
	if err == sql.ErrNoRows {
		// Create new.
		id := uuid.New().String()
		now := time.Now().UTC().Format(time.RFC3339)
		_, err = r.db.ExecContext(ctx, `
			INSERT INTO user_task_progress (id, user_id, task_id, period_key, progress, status, created_at, updated_at)
			VALUES (?, ?, ?, ?, 0, 'active', ?, ?)`,
			id, userID, taskID, periodKey, now, now,
		)
		if err != nil {
			return TaskProgress{}, fmt.Errorf("create progress: %w", err)
		}
		return TaskProgress{ID: id, UserID: userID, TaskID: taskID, PeriodKey: periodKey, Progress: 0, Status: "active"}, nil
	}
	if err != nil {
		return TaskProgress{}, fmt.Errorf("get progress: %w", err)
	}
	p.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	p.UpdatedAt, _ = time.Parse(time.RFC3339, updatedAt)
	return p, nil
}

func (r *Repository) IncrementProgress(ctx context.Context, progressID string) (int, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := r.db.ExecContext(ctx,
		`UPDATE user_task_progress SET progress = progress + 1, updated_at = ? WHERE id = ?`,
		now, progressID,
	)
	if err != nil {
		return 0, err
	}
	var progress int
	r.db.QueryRowContext(ctx, `SELECT progress FROM user_task_progress WHERE id = ?`, progressID).Scan(&progress)
	return progress, nil
}

func (r *Repository) MarkTaskCompleted(ctx context.Context, progressID string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := r.db.ExecContext(ctx,
		`UPDATE user_task_progress SET status = 'completed', completed_at = ?, updated_at = ? WHERE id = ?`,
		now, now, progressID,
	)
	return err
}

func (r *Repository) MarkTaskRewarded(ctx context.Context, progressID string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := r.db.ExecContext(ctx,
		`UPDATE user_task_progress SET status = 'rewarded', rewarded_at = ?, updated_at = ? WHERE id = ?`,
		now, now, progressID,
	)
	return err
}

func (r *Repository) ListUserProgress(ctx context.Context, userID string) ([]TaskProgress, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, user_id, task_id, period_key, progress, status, created_at, updated_at
		 FROM user_task_progress WHERE user_id = ? ORDER BY created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TaskProgress
	for rows.Next() {
		var p TaskProgress
		var createdAt, updatedAt string
		if err := rows.Scan(&p.ID, &p.UserID, &p.TaskID, &p.PeriodKey, &p.Progress, &p.Status, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		p.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		p.UpdatedAt, _ = time.Parse(time.RFC3339, updatedAt)
		out = append(out, p)
	}
	return out, nil
}

// GetLastCheckin returns the most recent checkin record for the user.
func (r *Repository) GetLastCheckin(ctx context.Context, userID string) (CheckinRecord, error) {
	var c CheckinRecord
	var createdAt string
	err := r.db.QueryRowContext(ctx,
		`SELECT id, user_id, checkin_date, streak_count, workflow_run_id, created_at
		 FROM checkin_records WHERE user_id = ? ORDER BY checkin_date DESC LIMIT 1`,
		userID,
	).Scan(&c.ID, &c.UserID, &c.CheckinDate, &c.StreakCount, &c.WorkflowRunID, &createdAt)
	if err == sql.ErrNoRows {
		return CheckinRecord{}, nil
	}
	if err != nil {
		return CheckinRecord{}, fmt.Errorf("get last checkin: %w", err)
	}
	c.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	return c, nil
}

func (r *Repository) RecordCheckin(ctx context.Context, userID, runID string, streak int) (CheckinRecord, error) {
	today := time.Now().UTC().Format("2006-01-02")
	id := uuid.New().String()
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := r.db.ExecContext(ctx, `
		INSERT OR IGNORE INTO checkin_records (id, user_id, checkin_date, streak_count, workflow_run_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		id, userID, today, streak, runID, now,
	)
	if err != nil {
		return CheckinRecord{}, fmt.Errorf("record checkin: %w", err)
	}
	return CheckinRecord{ID: id, UserID: userID, CheckinDate: today, StreakCount: streak, WorkflowRunID: runID}, nil
}

func (r *Repository) HasCheckinToday(ctx context.Context, userID string) (bool, error) {
	today := time.Now().UTC().Format("2006-01-02")
	var count int
	r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM checkin_records WHERE user_id = ? AND checkin_date = ?`,
		userID, today,
	).Scan(&count)
	return count > 0, nil
}

func (r *Repository) RecordAchievement(ctx context.Context, userID, achievementID, runID string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT OR IGNORE INTO achievement_records (id, user_id, achievement_id, workflow_run_id, unlocked_at)
		VALUES (?, ?, ?, ?, ?)`,
		uuid.New().String(), userID, achievementID, runID,
		time.Now().UTC().Format(time.RFC3339),
	)
	return err
}

func (r *Repository) ListAchievements(ctx context.Context, userID string) ([]AchievementRecord, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, user_id, achievement_id, workflow_run_id, unlocked_at
		 FROM achievement_records WHERE user_id = ? ORDER BY unlocked_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AchievementRecord
	for rows.Next() {
		var a AchievementRecord
		var unlockedAt string
		if err := rows.Scan(&a.ID, &a.UserID, &a.AchievementID, &a.WorkflowRunID, &unlockedAt); err != nil {
			return nil, err
		}
		a.UnlockedAt, _ = time.Parse(time.RFC3339, unlockedAt)
		out = append(out, a)
	}
	return out, nil
}

func (r *Repository) SetRunContext(ctx context.Context, rc RunContext) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT OR REPLACE INTO ta_run_context (workflow_run_id, user_id, task_id, event_type)
		VALUES (?, ?, ?, ?)`,
		rc.WorkflowRunID, rc.UserID, rc.TaskID, rc.EventType,
	)
	return err
}

func (r *Repository) GetRunContext(ctx context.Context, runID string) (RunContext, error) {
	var rc RunContext
	err := r.db.QueryRowContext(ctx,
		`SELECT workflow_run_id, user_id, task_id, event_type FROM ta_run_context WHERE workflow_run_id = ?`,
		runID,
	).Scan(&rc.WorkflowRunID, &rc.UserID, &rc.TaskID, &rc.EventType)
	if err != nil {
		return RunContext{}, fmt.Errorf("get ta run context: %w", err)
	}
	return rc, nil
}
