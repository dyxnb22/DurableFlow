package storage

import (
	"database/sql"
	"fmt"
)

func Migrate(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS workflows (
			id          TEXT PRIMARY KEY,
			name        TEXT NOT NULL UNIQUE,
			description TEXT NOT NULL DEFAULT '',
			created_at  TEXT NOT NULL,
			updated_at  TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS workflow_steps (
			id              TEXT PRIMARY KEY,
			workflow_id     TEXT NOT NULL REFERENCES workflows(id),
			name            TEXT NOT NULL,
			step_order      INTEGER NOT NULL,
			type            TEXT NOT NULL,
			timeout_seconds INTEGER NOT NULL DEFAULT 30,
			max_attempts    INTEGER NOT NULL DEFAULT 1,
			backoff_seconds INTEGER NOT NULL DEFAULT 0,
			config_json     TEXT NOT NULL DEFAULT '',
			created_at      TEXT NOT NULL,
			updated_at      TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS workflow_runs (
			id                  TEXT PRIMARY KEY,
			workflow_id         TEXT NOT NULL REFERENCES workflows(id),
			status              TEXT NOT NULL DEFAULT 'pending',
			current_step_index  INTEGER NOT NULL DEFAULT 0,
			started_at          TEXT,
			finished_at         TEXT,
			error_message       TEXT NOT NULL DEFAULT '',
			created_at          TEXT NOT NULL,
			updated_at          TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS step_runs (
			id              TEXT PRIMARY KEY,
			workflow_run_id TEXT NOT NULL REFERENCES workflow_runs(id),
			step_id         TEXT NOT NULL REFERENCES workflow_steps(id),
			status          TEXT NOT NULL DEFAULT 'pending',
			attempt         INTEGER NOT NULL DEFAULT 0,
			started_at      TEXT,
			finished_at     TEXT,
			error_message   TEXT NOT NULL DEFAULT '',
			output          TEXT NOT NULL DEFAULT '',
			created_at      TEXT NOT NULL,
			updated_at      TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS execution_events (
			id              TEXT PRIMARY KEY,
			workflow_run_id TEXT NOT NULL REFERENCES workflow_runs(id),
			step_run_id     TEXT NOT NULL DEFAULT '',
			event_type      TEXT NOT NULL,
			message         TEXT NOT NULL DEFAULT '',
			created_at      TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS tasks (
			id               TEXT PRIMARY KEY,
			workflow_run_id  TEXT NOT NULL REFERENCES workflow_runs(id),
			step_run_id      TEXT NOT NULL REFERENCES step_runs(id),
			step_id          TEXT NOT NULL REFERENCES workflow_steps(id),
			step_type        TEXT NOT NULL,
			config_json      TEXT NOT NULL DEFAULT '',
			attempt          INTEGER NOT NULL DEFAULT 1,
			status           TEXT NOT NULL DEFAULT 'pending',
			worker_id        TEXT NOT NULL DEFAULT '',
			lease_expires_at TEXT,
			result_output    TEXT NOT NULL DEFAULT '',
			result_error     TEXT NOT NULL DEFAULT '',
			created_at       TEXT NOT NULL,
			updated_at       TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_tasks_status ON tasks(status, created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_workflow_steps_workflow_id ON workflow_steps(workflow_id)`,
		`CREATE INDEX IF NOT EXISTS idx_workflow_runs_workflow_id ON workflow_runs(workflow_id)`,
		`CREATE INDEX IF NOT EXISTS idx_step_runs_workflow_run_id ON step_runs(workflow_run_id)`,
		`CREATE INDEX IF NOT EXISTS idx_execution_events_workflow_run_id ON execution_events(workflow_run_id)`,
		`CREATE TABLE IF NOT EXISTS user_credits (
			user_id    TEXT PRIMARY KEY,
			balance    INTEGER NOT NULL DEFAULT 0,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS users (
			id                TEXT PRIMARY KEY,
			email             TEXT NOT NULL UNIQUE,
			username          TEXT NOT NULL,
			status            TEXT NOT NULL DEFAULT 'pending',
			email_verified    INTEGER NOT NULL DEFAULT 0,
			suspension_type   TEXT NOT NULL DEFAULT '',
			suspension_until  TEXT,
			created_at        TEXT NOT NULL,
			updated_at        TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS user_run_context (
			workflow_run_id TEXT PRIMARY KEY,
			user_id         TEXT NOT NULL,
			extra_json      TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE TABLE IF NOT EXISTS deletion_requests (
			id              TEXT PRIMARY KEY,
			user_id         TEXT NOT NULL,
			workflow_run_id TEXT NOT NULL,
			status          TEXT NOT NULL DEFAULT 'pending',
			confirmed_at    TEXT,
			created_at      TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS suspension_records (
			id               TEXT PRIMARY KEY,
			user_id          TEXT NOT NULL,
			workflow_run_id  TEXT NOT NULL,
			reason           TEXT NOT NULL,
			suspension_type  TEXT NOT NULL DEFAULT 'temporary',
			suspended_until  TEXT,
			created_at       TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS membership_plans (
			id              TEXT PRIMARY KEY,
			name            TEXT NOT NULL,
			level           INTEGER NOT NULL UNIQUE,
			price_cents     INTEGER NOT NULL DEFAULT 0,
			monthly_credits INTEGER NOT NULL DEFAULT 0,
			features_json   TEXT NOT NULL DEFAULT '[]',
			is_active       INTEGER NOT NULL DEFAULT 1,
			created_at      TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS user_subscriptions (
			id                    TEXT PRIMARY KEY,
			user_id               TEXT NOT NULL UNIQUE,
			plan_id               TEXT NOT NULL,
			status                TEXT NOT NULL DEFAULT 'active',
			current_period_start  TEXT NOT NULL,
			current_period_end    TEXT NOT NULL,
			cancel_at_period_end  INTEGER NOT NULL DEFAULT 0,
			workflow_run_id       TEXT NOT NULL DEFAULT '',
			created_at            TEXT NOT NULL,
			updated_at            TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS payment_orders (
			id           TEXT PRIMARY KEY,
			user_id      TEXT NOT NULL,
			workflow_run_id TEXT NOT NULL,
			amount_cents INTEGER NOT NULL,
			status       TEXT NOT NULL DEFAULT 'pending',
			paid_at      TEXT,
			created_at   TEXT NOT NULL,
			updated_at   TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS user_entitlements (
			id         TEXT PRIMARY KEY,
			user_id    TEXT NOT NULL,
			feature    TEXT NOT NULL,
			granted_at TEXT NOT NULL,
			expires_at TEXT,
			UNIQUE(user_id, feature)
		)`,
		`CREATE TABLE IF NOT EXISTS membership_run_context (
			workflow_run_id  TEXT PRIMARY KEY,
			user_id          TEXT NOT NULL,
			plan_id          TEXT NOT NULL DEFAULT '',
			payment_order_id TEXT NOT NULL DEFAULT ''
		)`,
		// Credits module tables.
		`CREATE TABLE IF NOT EXISTS credit_transactions (
			id              TEXT PRIMARY KEY,
			user_id         TEXT NOT NULL,
			type            TEXT NOT NULL,
			amount          INTEGER NOT NULL,
			balance_after   INTEGER NOT NULL,
			source_id       TEXT,
			idempotency_key TEXT UNIQUE,
			note            TEXT,
			expires_at      TEXT,
			created_at      TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_credit_transactions_user_id ON credit_transactions(user_id, created_at)`,
		`CREATE TABLE IF NOT EXISTS credit_packages (
			id            TEXT PRIMARY KEY,
			name          TEXT NOT NULL,
			price_cents   INTEGER NOT NULL,
			credits       INTEGER NOT NULL,
			bonus_credits INTEGER NOT NULL DEFAULT 0,
			valid_days    INTEGER NOT NULL DEFAULT 365,
			is_active     INTEGER NOT NULL DEFAULT 1,
			created_at    TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS credit_recharge_orders (
			id                    TEXT PRIMARY KEY,
			user_id               TEXT NOT NULL,
			package_id            TEXT NOT NULL REFERENCES credit_packages(id),
			workflow_run_id       TEXT NOT NULL,
			amount_cents          INTEGER NOT NULL,
			credits_granted       INTEGER NOT NULL,
			status                TEXT NOT NULL DEFAULT 'pending',
			created_at            TEXT NOT NULL,
			updated_at            TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS credits_run_context (
			workflow_run_id TEXT PRIMARY KEY,
			user_id         TEXT NOT NULL,
			package_id      TEXT NOT NULL DEFAULT '',
			order_id        TEXT NOT NULL DEFAULT ''
		)`,
		// Tasks & Achievements module tables.
		`CREATE TABLE IF NOT EXISTS task_definitions (
			id             TEXT PRIMARY KEY,
			name           TEXT NOT NULL,
			type           TEXT NOT NULL,
			trigger_event  TEXT NOT NULL,
			condition_json TEXT NOT NULL DEFAULT '{}',
			reward_json    TEXT NOT NULL DEFAULT '{}',
			is_active      INTEGER NOT NULL DEFAULT 1,
			created_at     TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS user_task_progress (
			id           TEXT PRIMARY KEY,
			user_id      TEXT NOT NULL,
			task_id      TEXT NOT NULL REFERENCES task_definitions(id),
			period_key   TEXT NOT NULL,
			progress     INTEGER NOT NULL DEFAULT 0,
			status       TEXT NOT NULL DEFAULT 'active',
			completed_at TEXT,
			rewarded_at  TEXT,
			created_at   TEXT NOT NULL,
			updated_at   TEXT NOT NULL,
			UNIQUE(user_id, task_id, period_key)
		)`,
		`CREATE TABLE IF NOT EXISTS checkin_records (
			id             TEXT PRIMARY KEY,
			user_id        TEXT NOT NULL,
			checkin_date   TEXT NOT NULL,
			streak_count   INTEGER NOT NULL DEFAULT 1,
			workflow_run_id TEXT NOT NULL,
			created_at     TEXT NOT NULL,
			UNIQUE(user_id, checkin_date)
		)`,
		`CREATE TABLE IF NOT EXISTS achievement_records (
			id             TEXT PRIMARY KEY,
			user_id        TEXT NOT NULL,
			achievement_id TEXT NOT NULL,
			workflow_run_id TEXT NOT NULL,
			unlocked_at    TEXT NOT NULL,
			UNIQUE(user_id, achievement_id)
		)`,
		`CREATE TABLE IF NOT EXISTS ta_run_context (
			workflow_run_id TEXT PRIMARY KEY,
			user_id         TEXT NOT NULL,
			task_id         TEXT NOT NULL DEFAULT '',
			event_type      TEXT NOT NULL DEFAULT ''
		)`,
		// Growth module tables.
		`CREATE TABLE IF NOT EXISTS referral_codes (
			id               TEXT PRIMARY KEY,
			user_id          TEXT NOT NULL UNIQUE,
			code             TEXT NOT NULL UNIQUE,
			total_invited    INTEGER NOT NULL DEFAULT 0,
			total_rewarded   INTEGER NOT NULL DEFAULT 0,
			max_reward_count INTEGER NOT NULL DEFAULT 20,
			created_at       TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS referral_records (
			id              TEXT PRIMARY KEY,
			inviter_user_id TEXT NOT NULL,
			invitee_user_id TEXT NOT NULL UNIQUE,
			workflow_run_id TEXT NOT NULL,
			status          TEXT NOT NULL DEFAULT 'pending',
			triggered_at    TEXT,
			completed_at    TEXT,
			expires_at      TEXT NOT NULL,
			created_at      TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS promotions (
			id               TEXT PRIMARY KEY,
			name             TEXT NOT NULL,
			type             TEXT NOT NULL,
			config_json      TEXT NOT NULL DEFAULT '{}',
			eligibility_json TEXT,
			start_at         TEXT NOT NULL,
			end_at           TEXT NOT NULL,
			status           TEXT NOT NULL DEFAULT 'active',
			created_at       TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS promotion_participations (
			id             TEXT PRIMARY KEY,
			promotion_id   TEXT NOT NULL REFERENCES promotions(id),
			user_id        TEXT NOT NULL,
			workflow_run_id TEXT NOT NULL,
			score          INTEGER NOT NULL DEFAULT 0,
			reward_status  TEXT NOT NULL DEFAULT 'pending',
			joined_at      TEXT NOT NULL,
			UNIQUE(promotion_id, user_id)
		)`,
		`CREATE TABLE IF NOT EXISTS growth_run_context (
			workflow_run_id TEXT PRIMARY KEY,
			user_id         TEXT NOT NULL,
			ref_type        TEXT NOT NULL DEFAULT '',
			ref_id          TEXT NOT NULL DEFAULT ''
		)`,
		// Campaigns module tables.
		`CREATE TABLE IF NOT EXISTS campaigns (
			id                   TEXT PRIMARY KEY,
			name                 TEXT NOT NULL,
			type                 TEXT NOT NULL,
			status               TEXT NOT NULL DEFAULT 'draft',
			config_json          TEXT NOT NULL DEFAULT '{}',
			target_audience_json TEXT,
			launch_at            TEXT,
			end_at               TEXT NOT NULL,
			workflow_run_id      TEXT NOT NULL DEFAULT '',
			created_by           TEXT NOT NULL,
			created_at           TEXT NOT NULL,
			updated_at           TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS campaign_participations (
			id            TEXT PRIMARY KEY,
			campaign_id   TEXT NOT NULL REFERENCES campaigns(id),
			user_id       TEXT NOT NULL,
			score         INTEGER NOT NULL DEFAULT 0,
			reward_status TEXT NOT NULL DEFAULT 'pending',
			joined_at     TEXT NOT NULL,
			UNIQUE(campaign_id, user_id)
		)`,
		`CREATE TABLE IF NOT EXISTS notification_tasks (
			id               TEXT PRIMARY KEY,
			campaign_id      TEXT REFERENCES campaigns(id),
			workflow_run_id  TEXT NOT NULL,
			total_targets    INTEGER NOT NULL DEFAULT 0,
			processed_offset INTEGER NOT NULL DEFAULT 0,
			success_count    INTEGER NOT NULL DEFAULT 0,
			failure_count    INTEGER NOT NULL DEFAULT 0,
			status           TEXT NOT NULL DEFAULT 'running',
			created_at       TEXT NOT NULL,
			updated_at       TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS campaign_run_context (
			workflow_run_id TEXT PRIMARY KEY,
			campaign_id     TEXT NOT NULL,
			action          TEXT NOT NULL DEFAULT ''
		)`,
		// Compliance module tables.
		`CREATE TABLE IF NOT EXISTS moderation_records (
			id             TEXT PRIMARY KEY,
			user_id        TEXT NOT NULL,
			workflow_run_id TEXT NOT NULL,
			content_type   TEXT NOT NULL,
			content_hash   TEXT NOT NULL,
			keyword_hit    INTEGER NOT NULL DEFAULT 0,
			ai_score       REAL NOT NULL DEFAULT 0.0,
			decision       TEXT NOT NULL DEFAULT 'pending',
			reviewed_by    TEXT,
			created_at     TEXT NOT NULL,
			expires_at     TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS violation_records (
			id             TEXT PRIMARY KEY,
			user_id        TEXT NOT NULL,
			moderation_id  TEXT,
			violation_type TEXT NOT NULL,
			severity       TEXT NOT NULL DEFAULT 'low',
			action_taken   TEXT,
			created_at     TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS complaints (
			id                  TEXT PRIMARY KEY,
			complainant_user_id TEXT NOT NULL,
			target_type         TEXT NOT NULL,
			target_id           TEXT,
			category            TEXT NOT NULL,
			description         TEXT NOT NULL,
			evidence_json       TEXT,
			status              TEXT NOT NULL DEFAULT 'pending',
			assigned_to         TEXT,
			resolution          TEXT,
			workflow_run_id     TEXT NOT NULL DEFAULT '',
			created_at          TEXT NOT NULL,
			resolved_at         TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS data_export_requests (
			id              TEXT PRIMARY KEY,
			user_id         TEXT NOT NULL,
			workflow_run_id TEXT NOT NULL,
			status          TEXT NOT NULL DEFAULT 'pending',
			download_token  TEXT UNIQUE,
			file_path       TEXT,
			expires_at      TEXT,
			created_at      TEXT NOT NULL,
			completed_at    TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS compliance_run_context (
			workflow_run_id TEXT PRIMARY KEY,
			user_id         TEXT NOT NULL,
			target_type     TEXT NOT NULL DEFAULT '',
			target_id       TEXT NOT NULL DEFAULT ''
		)`,
	}

	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	return nil
}
