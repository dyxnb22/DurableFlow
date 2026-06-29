package userlifecycle

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"

	"github.com/diaoyuxuan/durableflow/internal/engine"
	"github.com/diaoyuxuan/durableflow/internal/executor"
	"github.com/diaoyuxuan/durableflow/internal/model"
	"github.com/diaoyuxuan/durableflow/internal/modules/shared"
)

// createProfileExecutor creates the user profile record. It expects the user row
// already exists (created by the HTTP handler before triggering the run).
type createProfileExecutor struct {
	repo *Repository
}

func (e *createProfileExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	runID, ok := ctx.Value(engine.RunIDContextKey).(string)
	if !ok || runID == "" {
		return executor.ExecutionResult{Error: "missing run id in context"}
	}
	userID, err := e.repo.GetUserIDByRun(ctx, runID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get user id: %v", err)}
	}
	log.Printf("ul:create-profile user=%s run=%s", userID, runID)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("profile created for user %s", userID)}
}

// sendEmailExecutor simulates sending a verification email.
type sendEmailExecutor struct {
	repo *Repository
}

func (e *sendEmailExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	runID, ok := ctx.Value(engine.RunIDContextKey).(string)
	if !ok || runID == "" {
		return executor.ExecutionResult{Error: "missing run id in context"}
	}
	userID, err := e.repo.GetUserIDByRun(ctx, runID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get user id: %v", err)}
	}
	log.Printf("ul:send-email user=%s run=%s", userID, runID)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("verification email sent to user %s", userID)}
}

// awaitEmailVerificationExecutor polls until the user's email is marked verified.
type awaitEmailVerificationExecutor struct {
	repo *Repository
}

func (e *awaitEmailVerificationExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	runID, ok := ctx.Value(engine.RunIDContextKey).(string)
	if !ok || runID == "" {
		return executor.ExecutionResult{Error: "missing run id in context"}
	}
	userID, err := e.repo.GetUserIDByRun(ctx, runID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get user id: %v", err)}
	}

	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return executor.ExecutionResult{Error: "context cancelled while awaiting email verification"}
		case <-ticker.C:
			u, err := e.repo.GetUser(ctx, userID)
			if err != nil {
				return executor.ExecutionResult{Error: fmt.Sprintf("get user: %v", err)}
			}
			if u.EmailVerified {
				return executor.ExecutionResult{Success: true, Output: "email verified"}
			}
		}
	}
}

// initCreditsExecutor initialises the credit account for a user.
type initCreditsExecutor struct {
	repo    *Repository
	credits *shared.CreditService
}

func (e *initCreditsExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	runID, ok := ctx.Value(engine.RunIDContextKey).(string)
	if !ok || runID == "" {
		return executor.ExecutionResult{Error: "missing run id in context"}
	}
	userID, err := e.repo.GetUserIDByRun(ctx, runID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get user id: %v", err)}
	}
	if err := e.credits.InitAccount(ctx, userID); err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("init credits: %v", err)}
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("credit account initialised for user %s", userID)}
}

// grantCreditsExecutor grants welcome credits to the user.
type grantCreditsExecutor struct {
	repo         *Repository
	credits      *shared.CreditService
	welcomeGrant int
}

func (e *grantCreditsExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	runID, ok := ctx.Value(engine.RunIDContextKey).(string)
	if !ok || runID == "" {
		return executor.ExecutionResult{Error: "missing run id in context"}
	}
	userID, err := e.repo.GetUserIDByRun(ctx, runID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get user id: %v", err)}
	}
	grant := e.welcomeGrant
	if grant == 0 {
		grant = 100
	}
	if err := e.credits.Grant(ctx, userID, grant); err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("grant credits: %v", err)}
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("granted %d credits to user %s", grant, userID)}
}

// sendNotificationExecutor sends a generic notification (logged here).
type sendNotificationExecutor struct {
	repo *Repository
}

func (e *sendNotificationExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	runID, ok := ctx.Value(engine.RunIDContextKey).(string)
	if !ok || runID == "" {
		return executor.ExecutionResult{Error: "missing run id in context"}
	}
	userID, err := e.repo.GetUserIDByRun(ctx, runID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get user id: %v", err)}
	}
	log.Printf("ul:send-notification user=%s run=%s step=%s", userID, runID, step.Name)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("notification sent to user %s", userID)}
}

// freezeAccountExecutor sets user status to suspended.
type freezeAccountExecutor struct {
	repo *Repository
}

func (e *freezeAccountExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	runID, ok := ctx.Value(engine.RunIDContextKey).(string)
	if !ok || runID == "" {
		return executor.ExecutionResult{Error: "missing run id in context"}
	}
	userID, err := e.repo.GetUserIDByRun(ctx, runID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get user id: %v", err)}
	}
	u, err := e.repo.GetUser(ctx, userID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get user: %v", err)}
	}
	u.Status = "suspended"
	u.UpdatedAt = time.Now()
	if err := e.repo.UpdateUser(ctx, u); err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("update user: %v", err)}
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("account frozen for user %s", userID)}
}

// restoreAccountExecutor sets user status back to active.
type restoreAccountExecutor struct {
	repo *Repository
}

func (e *restoreAccountExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	runID, ok := ctx.Value(engine.RunIDContextKey).(string)
	if !ok || runID == "" {
		return executor.ExecutionResult{Error: "missing run id in context"}
	}
	userID, err := e.repo.GetUserIDByRun(ctx, runID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get user id: %v", err)}
	}
	u, err := e.repo.GetUser(ctx, userID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get user: %v", err)}
	}
	u.Status = "active"
	u.SuspensionType = ""
	u.SuspensionUntil = nil
	u.UpdatedAt = time.Now()
	if err := e.repo.UpdateUser(ctx, u); err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("update user: %v", err)}
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("account restored for user %s", userID)}
}

// validateDeletionExecutor validates a deletion request exists.
type validateDeletionExecutor struct {
	repo *Repository
}

func (e *validateDeletionExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	runID, ok := ctx.Value(engine.RunIDContextKey).(string)
	if !ok || runID == "" {
		return executor.ExecutionResult{Error: "missing run id in context"}
	}
	_, err := e.repo.GetUserIDByRun(ctx, runID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get user id: %v", err)}
	}
	_, err = e.repo.GetDeletionRequestByRun(ctx, runID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get deletion request: %v", err)}
	}
	return executor.ExecutionResult{Success: true, Output: "deletion request validated"}
}

// awaitUserConfirmExecutor polls until the deletion is confirmed.
type awaitUserConfirmExecutor struct {
	repo *Repository
}

func (e *awaitUserConfirmExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	runID, ok := ctx.Value(engine.RunIDContextKey).(string)
	if !ok || runID == "" {
		return executor.ExecutionResult{Error: "missing run id in context"}
	}

	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return executor.ExecutionResult{Error: "context cancelled while awaiting user confirmation"}
		case <-ticker.C:
			dr, err := e.repo.GetDeletionRequestByRun(ctx, runID)
			if err != nil {
				return executor.ExecutionResult{Error: fmt.Sprintf("get deletion request: %v", err)}
			}
			if dr.Status == "confirmed" {
				return executor.ExecutionResult{Success: true, Output: "user confirmed deletion"}
			}
		}
	}
}

// archiveDataExecutor simulates archiving user data.
type archiveDataExecutor struct {
	repo *Repository
}

func (e *archiveDataExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	runID, ok := ctx.Value(engine.RunIDContextKey).(string)
	if !ok || runID == "" {
		return executor.ExecutionResult{Error: "missing run id in context"}
	}
	userID, err := e.repo.GetUserIDByRun(ctx, runID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get user id: %v", err)}
	}
	log.Printf("ul:archive-data user=%s run=%s", userID, runID)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("data archived for user %s", userID)}
}

// purgeDataExecutor simulates purging user data and marks user deleted.
type purgeDataExecutor struct {
	repo *Repository
}

func (e *purgeDataExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	runID, ok := ctx.Value(engine.RunIDContextKey).(string)
	if !ok || runID == "" {
		return executor.ExecutionResult{Error: "missing run id in context"}
	}
	userID, err := e.repo.GetUserIDByRun(ctx, runID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get user id: %v", err)}
	}
	u, err := e.repo.GetUser(ctx, userID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get user: %v", err)}
	}
	u.Status = "deleted"
	u.UpdatedAt = time.Now()
	if err := e.repo.UpdateUser(ctx, u); err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("update user status: %v", err)}
	}
	log.Printf("ul:purge-data user=%s run=%s", userID, runID)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("data purged for user %s", userID)}
}

// recordSuspensionExecutor records a suspension entry in the database.
type recordSuspensionExecutor struct {
	repo *Repository
}

func (e *recordSuspensionExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	runID, ok := ctx.Value(engine.RunIDContextKey).(string)
	if !ok || runID == "" {
		return executor.ExecutionResult{Error: "missing run id in context"}
	}
	userID, err := e.repo.GetUserIDByRun(ctx, runID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get user id: %v", err)}
	}
	sr := SuspensionRecord{
		ID:             uuid.New().String(),
		UserID:         userID,
		WorkflowRunID:  runID,
		Reason:         "suspension workflow triggered",
		SuspensionType: "temporary",
		CreatedAt:      time.Now(),
	}
	if err := e.repo.CreateSuspensionRecord(ctx, sr); err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("create suspension record: %v", err)}
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("suspension recorded for user %s", userID)}
}

// revokeSessionsExecutor simulates revoking all active sessions for a user.
type revokeSessionsExecutor struct {
	repo *Repository
}

func (e *revokeSessionsExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	runID, ok := ctx.Value(engine.RunIDContextKey).(string)
	if !ok || runID == "" {
		return executor.ExecutionResult{Error: "missing run id in context"}
	}
	userID, err := e.repo.GetUserIDByRun(ctx, runID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get user id: %v", err)}
	}
	log.Printf("ul:revoke-sessions user=%s run=%s", userID, runID)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("sessions revoked for user %s", userID)}
}

// RegisterExecutors registers all user lifecycle executors with the given registry.
func RegisterExecutors(registry interface {
	Register(string, executor.Executor)
}, repo *Repository, credits *shared.CreditService) {
	registry.Register("ul:create-profile", &createProfileExecutor{repo: repo})
	registry.Register("ul:send-email", &sendEmailExecutor{repo: repo})
	registry.Register("ul:await-email-verification", &awaitEmailVerificationExecutor{repo: repo})
	registry.Register("ul:init-credits", &initCreditsExecutor{repo: repo, credits: credits})
	registry.Register("ul:grant-credits", &grantCreditsExecutor{repo: repo, credits: credits, welcomeGrant: 100})
	registry.Register("ul:send-notification", &sendNotificationExecutor{repo: repo})
	registry.Register("ul:freeze-account", &freezeAccountExecutor{repo: repo})
	registry.Register("ul:restore-account", &restoreAccountExecutor{repo: repo})
	registry.Register("ul:validate-deletion", &validateDeletionExecutor{repo: repo})
	registry.Register("ul:await-user-confirm", &awaitUserConfirmExecutor{repo: repo})
	registry.Register("ul:archive-data", &archiveDataExecutor{repo: repo})
	registry.Register("ul:purge-data", &purgeDataExecutor{repo: repo})
	registry.Register("ul:record-suspension", &recordSuspensionExecutor{repo: repo})
	registry.Register("ul:revoke-sessions", &revokeSessionsExecutor{repo: repo})
}
