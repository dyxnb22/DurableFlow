package credits

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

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

// RegisterExecutors registers all credits module executors.
func RegisterExecutors(reg *executor.Registry, repo *Repository) {
	reg.Register("cr:validate-recharge", &validateRechargeExec{repo: repo})
	reg.Register("cr:create-recharge-order", &createRechargeOrderExec{repo: repo})
	reg.Register("cr:await-recharge-payment", &awaitRechargePaymentExec{repo: repo})
	reg.Register("cr:credit-account", &creditAccountExec{repo: repo})
	reg.Register("cr:send-receipt", &sendReceiptExec{repo: repo})
	reg.Register("cr:validate-grant", &validateGrantExec{repo: repo})
	reg.Register("cr:check-idempotency", &checkIdempotencyExec{repo: repo})
	reg.Register("cr:grant-credits", &grantCreditsExec{repo: repo})
}

type validateRechargeExec struct{ repo *Repository }

func (e *validateRechargeExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	pkg, err := e.repo.GetPackage(ctx, rc.PackageID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("package not found: %v", err)}
	}
	if !pkg.IsActive {
		return executor.ExecutionResult{Error: "package is not active"}
	}
	total := pkg.Credits + pkg.BonusCredits
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("pkg=%s total_credits=%d", pkg.Name, total)}
}

type createRechargeOrderExec struct{ repo *Repository }

func (e *createRechargeOrderExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	pkg, err := e.repo.GetPackage(ctx, rc.PackageID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get package: %v", err)}
	}
	total := pkg.Credits + pkg.BonusCredits
	order, err := e.repo.CreateRechargeOrder(ctx, rc.UserID, rc.PackageID, rc.WorkflowRunID, pkg.PriceCents, total)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("create order: %v", err)}
	}
	rc.OrderID = order.ID
	if err := e.repo.SetRunContext(ctx, rc); err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("update run ctx: %v", err)}
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("order_id=%s amount_cents=%d credits=%d", order.ID, order.AmountCents, total)}
}

type awaitRechargePaymentExec struct{ repo *Repository }

func (e *awaitRechargePaymentExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return executor.ExecutionResult{Error: "payment timeout: no payment received"}
		case <-ticker.C:
			order, err := e.repo.GetRechargeOrderByRun(ctx, rc.WorkflowRunID)
			if err != nil {
				continue
			}
			if order.Status == "paid" {
				return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("payment confirmed order=%s", order.ID)}
			}
			log.Printf("cr:await-payment run=%s order=%s status=%s", rc.WorkflowRunID, order.ID, order.Status)
		}
	}
}

type creditAccountExec struct{ repo *Repository }

func (e *creditAccountExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	order, err := e.repo.GetRechargeOrderByRun(ctx, rc.WorkflowRunID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get order: %v", err)}
	}
	if err := e.repo.Grant(ctx, rc.UserID, order.CreditsGranted); err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("grant credits: %v", err)}
	}
	balance, _ := e.repo.Balance(ctx, rc.UserID)
	_ = e.repo.RecordTransaction(ctx, rc.UserID, "recharge", order.CreditsGranted, balance,
		order.ID, "cr-recharge-"+order.ID, "积分充值")
	_ = e.repo.MarkOrderCredited(ctx, order.ID)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("granted=%d balance=%d", order.CreditsGranted, balance)}
}

type sendReceiptExec struct{ repo *Repository }

func (e *sendReceiptExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	balance, _ := e.repo.Balance(ctx, rc.UserID)
	log.Printf("cr:receipt [mock email] user=%s new_balance=%d", rc.UserID, balance)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("receipt sent user=%s", rc.UserID)}
}

type validateGrantExec struct{ repo *Repository }

func (e *validateGrantExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	var cfg struct {
		Amount int    `json:"amount"`
		Reason string `json:"reason"`
	}
	cfg.Amount = 10
	if step.ConfigJSON != "" {
		json.Unmarshal([]byte(step.ConfigJSON), &cfg)
	}
	if cfg.Amount <= 0 {
		return executor.ExecutionResult{Error: "amount must be positive"}
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("user=%s amount=%d reason=%s", rc.UserID, cfg.Amount, cfg.Reason)}
}

type checkIdempotencyExec struct{ repo *Repository }

func (e *checkIdempotencyExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	idem := "cr-grant-" + rc.WorkflowRunID
	txs, _ := e.repo.ListTransactions(ctx, rc.UserID, 500)
	for _, t := range txs {
		if t.IdempotencyKey == idem {
			return executor.ExecutionResult{Success: true, Output: "already_granted_skip"}
		}
	}
	return executor.ExecutionResult{Success: true, Output: "proceed"}
}

type grantCreditsExec struct{ repo *Repository }

func (e *grantCreditsExec) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	rc, err := runCtx(ctx, e.repo)
	if err != nil {
		return executor.ExecutionResult{Error: err.Error()}
	}
	var cfg struct {
		Amount int    `json:"amount"`
		Type   string `json:"type"`
		Note   string `json:"note"`
	}
	cfg.Amount = 10
	cfg.Type = "task_reward"
	if step.ConfigJSON != "" {
		json.Unmarshal([]byte(step.ConfigJSON), &cfg)
	}
	if err := e.repo.Grant(ctx, rc.UserID, cfg.Amount); err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("grant: %v", err)}
	}
	balance, _ := e.repo.Balance(ctx, rc.UserID)
	_ = e.repo.RecordTransaction(ctx, rc.UserID, cfg.Type, cfg.Amount, balance,
		rc.WorkflowRunID, "cr-grant-"+rc.WorkflowRunID, cfg.Note)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("granted=%d balance=%d", cfg.Amount, balance)}
}
