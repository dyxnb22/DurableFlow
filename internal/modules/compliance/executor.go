package compliance

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/diaoyuxuan/durableflow/internal/engine"
	"github.com/diaoyuxuan/durableflow/internal/executor"
	"github.com/diaoyuxuan/durableflow/internal/model"
)

func runIDFromCtx(ctx context.Context) (string, bool) {
	v, ok := ctx.Value(engine.RunIDContextKey).(string)
	return v, ok && v != ""
}

func runCtx(ctx context.Context, repo *Repository) (RunContext, error) {
	runID, ok := runIDFromCtx(ctx)
	if !ok {
		return RunContext{}, fmt.Errorf("missing run id in context")
	}
	return repo.GetRunContext(ctx, runID)
}

// RegisterExecutors registers all compliance module executors.
func RegisterExecutors(reg *executor.Registry, repo *Repository) {
	reg.Register("co:keyword-precheck", &keywordPrecheckExec{repo: repo})
	reg.Register("co:ai-moderation-api", &aiModerationAPIExec{repo: repo})
	reg.Register("co:evaluate-moderation", &evaluateModerationExec{repo: repo})
	reg.Register("co:handle-high-risk", &handleHighRiskExec{repo: repo})
	reg.Register("co:queue-human-review", &queueHumanReviewExec{repo: repo})
	reg.Register("co:validate-complaint", &validateComplaintExec{repo: repo})
	reg.Register("co:auto-classify-complaint", &autoClassifyComplaintExec{repo: repo})
	reg.Register("co:assign-to-handler", &assignToHandlerExec{repo: repo})
	reg.Register("co:await-handler-decision", &awaitHandlerDecisionExec{repo: repo})
	reg.Register("co:execute-complaint-decision", &executeComplaintDecisionExec{repo: repo})
	reg.Register("co:send-complaint-result", &sendComplaintResultExec{repo: repo})
	reg.Register("co:validate-export-request", &validateExportRequestExec{repo: repo})
	reg.Register("co:notify-export-received", &notifyExportReceivedExec{repo: repo})
	reg.Register("co:collect-user-data", &collectUserDataExec{repo: repo})
	reg.Register("co:package-export-file", &packageExportFileExec{repo: repo})
	reg.Register("co:send-download-link", &sendDownloadLinkExec{repo: repo})
	reg.Register("co:schedule-link-expiry", &scheduleLinkExpiryExec{repo: repo})
}

// Sensitive keywords for local precheck (mock subset).
var sensitiveKeywords = []string{"spam", "hate", "violence", "abuse", "illegal"}

// --- Content moderation executors ---

type keywordPrecheckExec struct{ repo *Repository }

func (e *keywordPrecheckExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	record, err := e.repo.GetModerationRecordByRun(ctx, rc.WorkflowRunID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get moderation record: %v", err)}
	}
	// Check hash against known bad hashes (mock: just check content type label in hash).
	hit := false
	for _, kw := range sensitiveKeywords {
		if strings.Contains(strings.ToLower(record.ContentHash), kw) {
			hit = true
			break
		}
	}
	if hit {
		_ = e.repo.UpdateModerationDecision(ctx, record.ID, "reject", 1.0, true)
		return executor.ExecutionResult{Success: true, Output: "keyword_hit=true decision=reject"}
	}
	return executor.ExecutionResult{Success: true, Output: "keyword_hit=false"}
}

type aiModerationAPIExec struct{ repo *Repository }

func (e *aiModerationAPIExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	// Mock AI moderation: simulate a 500ms call that returns a safe score.
	select {
	case <-ctx.Done():
		// API timeout — fail open (don't block user).
		return executor.ExecutionResult{Success: true, Output: `score=0.0 decision=pass reason=api_timeout`}
	case <-time.After(100 * time.Millisecond):
	}
	// Mock: return score based on hash characteristics.
	score := 0.1
	record, _ := e.repo.GetModerationRecordByRun(ctx, rc.WorkflowRunID)
	if strings.Contains(strings.ToLower(record.ContentHash), "risk") {
		score = 0.8
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("score=%.2f", score)}
}

type evaluateModerationExec struct{ repo *Repository }

func (e *evaluateModerationExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	record, err := e.repo.GetModerationRecordByRun(ctx, rc.WorkflowRunID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get record: %v", err)}
	}
	// If already decided by keyword check, skip.
	if record.Decision == "reject" {
		return executor.ExecutionResult{Success: true, Output: "decision=reject (from keyword)"}
	}
	decision := "pass"
	if record.AIScore > 0.7 {
		decision = "reject"
	} else if record.AIScore > 0.3 {
		decision = "human_review"
	}
	_ = e.repo.UpdateModerationDecision(ctx, record.ID, decision, record.AIScore, record.KeywordHit)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("decision=%s score=%.2f", decision, record.AIScore)}
}

type handleHighRiskExec struct{ repo *Repository }

func (e *handleHighRiskExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	record, err := e.repo.GetModerationRecordByRun(ctx, rc.WorkflowRunID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get record: %v", err)}
	}
	if record.Decision != "reject" {
		return executor.ExecutionResult{Success: true, Output: "not_high_risk_skip"}
	}
	count, _ := e.repo.CountViolations(ctx, rc.UserID)
	action := "warn"
	if count >= 5 {
		action = "suspend_7d"
	}
	if count >= 10 {
		action = "suspend_permanent"
	}
	_ = e.repo.CreateViolation(ctx, rc.UserID, record.ID, "content_violation", "high", action)
	log.Printf("co:high-risk user=%s action=%s violations=%d", rc.UserID, action, count+1)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("action=%s violations=%d", action, count+1)}
}

type queueHumanReviewExec struct{ repo *Repository }

func (e *queueHumanReviewExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	record, err := e.repo.GetModerationRecordByRun(ctx, rc.WorkflowRunID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get record: %v", err)}
	}
	if record.Decision != "human_review" {
		return executor.ExecutionResult{Success: true, Output: "not_human_review_skip"}
	}
	log.Printf("co:queue-review [mock] record=%s user=%s queued for human review", record.ID, rc.UserID)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("queued record=%s", record.ID)}
}

// --- Complaint handling executors ---

type validateComplaintExec struct{ repo *Repository }

func (e *validateComplaintExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	complaint, err := e.repo.GetComplaintByRun(ctx, rc.WorkflowRunID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get complaint: %v", err)}
	}
	if complaint.Description == "" {
		return executor.ExecutionResult{Error: "complaint description is empty"}
	}
	if complaint.Category == "" {
		return executor.ExecutionResult{Error: "complaint category is required"}
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("complaint=%s category=%s", complaint.ID, complaint.Category)}
}

type autoClassifyComplaintExec struct{ repo *Repository }

func (e *autoClassifyComplaintExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	complaint, err := e.repo.GetComplaintByRun(ctx, rc.WorkflowRunID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get complaint: %v", err)}
	}
	// Simple keyword-based classification (mock).
	desc := strings.ToLower(complaint.Description)
	category := complaint.Category
	if category == "other" || category == "" {
		switch {
		case strings.Contains(desc, "bill") || strings.Contains(desc, "charge") || strings.Contains(desc, "payment"):
			category = "billing"
		case strings.Contains(desc, "privacy") || strings.Contains(desc, "data"):
			category = "privacy"
		case strings.Contains(desc, "abuse") || strings.Contains(desc, "harass"):
			category = "abuse"
		default:
			category = "ai_quality"
		}
	}
	log.Printf("co:classify complaint=%s category=%s", complaint.ID, category)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("classified=%s", category)}
}

type assignToHandlerExec struct{ repo *Repository }

func (e *assignToHandlerExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	complaint, err := e.repo.GetComplaintByRun(ctx, rc.WorkflowRunID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get complaint: %v", err)}
	}
	_ = e.repo.UpdateComplaintStatus(ctx, complaint.ID, "assigned")
	log.Printf("co:assign complaint=%s assigned to support team", complaint.ID)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("assigned complaint=%s", complaint.ID)}
}

type awaitHandlerDecisionExec struct{ repo *Repository }

func (e *awaitHandlerDecisionExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			// 72h timeout → auto-escalate.
			complaint, _ := e.repo.GetComplaintByRun(ctx, rc.WorkflowRunID)
			_ = e.repo.UpdateComplaintStatus(ctx, complaint.ID, "escalated")
			return executor.ExecutionResult{Error: "handler decision timeout: complaint auto-escalated"}
		case <-ticker.C:
			complaint, err := e.repo.GetComplaintByRun(ctx, rc.WorkflowRunID)
			if err != nil {
				continue
			}
			if complaint.Status == "resolved" || complaint.Status == "rejected" {
				return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("decision=%s", complaint.Status)}
			}
			log.Printf("co:await-decision complaint=%s status=%s", complaint.ID, complaint.Status)
		}
	}
}

type executeComplaintDecisionExec struct{ repo *Repository }

func (e *executeComplaintDecisionExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	complaint, err := e.repo.GetComplaintByRun(ctx, rc.WorkflowRunID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get complaint: %v", err)}
	}
	log.Printf("co:execute-decision complaint=%s status=%s resolution=%s", complaint.ID, complaint.Status, complaint.Resolution)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("decision_executed complaint=%s", complaint.ID)}
}

type sendComplaintResultExec struct{ repo *Repository }

func (e *sendComplaintResultExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	complaint, _ := e.repo.GetComplaintByRun(ctx, rc.WorkflowRunID)
	log.Printf("co:complaint-result [mock email] user=%s complaint=%s status=%s", rc.UserID, complaint.ID, complaint.Status)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("notified user=%s", rc.UserID)}
}

// --- Data export executors ---

type validateExportRequestExec struct{ repo *Repository }

func (e *validateExportRequestExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	if rc.UserID == "" {
		return executor.ExecutionResult{Error: "user_id is required"}
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("export request valid user=%s", rc.UserID)}
}

type notifyExportReceivedExec struct{ repo *Repository }

func (e *notifyExportReceivedExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	log.Printf("co:export-received [mock] user=%s notified of request acceptance", rc.UserID)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("notified user=%s", rc.UserID)}
}

type collectUserDataExec struct{ repo *Repository }

func (e *collectUserDataExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	// Mock data collection — in production this calls each module's export endpoint.
	log.Printf("co:collect-data [mock] collecting data for user=%s", rc.UserID)
	req, err := e.repo.GetDataExportByRun(ctx, rc.WorkflowRunID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get export request: %v", err)}
	}
	_ = e.repo.UpdateDataExportStatus(ctx, req.ID, "collecting", "", "")
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("data_collected user=%s", rc.UserID)}
}

type packageExportFileExec struct{ repo *Repository }

func (e *packageExportFileExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	token := uuid.New().String()
	filePath := fmt.Sprintf("/tmp/exports/%s.json", rc.UserID)
	req, err := e.repo.GetDataExportByRun(ctx, rc.WorkflowRunID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get export request: %v", err)}
	}
	_ = e.repo.UpdateDataExportStatus(ctx, req.ID, "ready", token, filePath)
	log.Printf("co:package-export [mock] user=%s token=%s file=%s", rc.UserID, token, filePath)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("token=%s file=%s", token, filePath)}
}

type sendDownloadLinkExec struct{ repo *Repository }

func (e *sendDownloadLinkExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	req, _ := e.repo.GetDataExportByRun(ctx, rc.WorkflowRunID)
	log.Printf("co:download-link [mock email] user=%s token=%s link valid 7 days", rc.UserID, req.DownloadToken)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("link_sent user=%s token=%s", rc.UserID, req.DownloadToken)}
}

type scheduleLinkExpiryExec struct{ repo *Repository }

func (e *scheduleLinkExpiryExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	req, _ := e.repo.GetDataExportByRun(ctx, rc.WorkflowRunID)
	expiresAt := time.Now().AddDate(0, 0, 7)
	log.Printf("co:link-expiry scheduled: export=%s expires=%s", req.ID, expiresAt.Format(time.RFC3339))
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("expiry scheduled expires=%s", expiresAt.Format(time.RFC3339))}
}
