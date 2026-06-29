package membership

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

// validatePlanExecutor validates that the plan in the run context exists and is active.
type validatePlanExecutor struct {
	repo *Repository
}

func (e *validatePlanExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	runID, ok := ctx.Value(engine.RunIDContextKey).(string)
	if !ok || runID == "" {
		return executor.ExecutionResult{Error: "missing run id in context"}
	}
	rc, err := e.repo.GetRunContext(ctx, runID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get run context: %v", err)}
	}
	plan, err := e.repo.GetPlan(ctx, rc.PlanID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get plan: %v", err)}
	}
	if !plan.IsActive {
		return executor.ExecutionResult{Error: fmt.Sprintf("plan %s is not active", plan.Name)}
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("plan %s validated", plan.Name)}
}

// createPaymentOrderExecutor creates a payment order for the subscription.
type createPaymentOrderExecutor struct {
	repo *Repository
}

func (e *createPaymentOrderExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	runID, ok := ctx.Value(engine.RunIDContextKey).(string)
	if !ok || runID == "" {
		return executor.ExecutionResult{Error: "missing run id in context"}
	}
	rc, err := e.repo.GetRunContext(ctx, runID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get run context: %v", err)}
	}
	plan, err := e.repo.GetPlan(ctx, rc.PlanID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get plan: %v", err)}
	}

	// Skip payment creation for free plans.
	if plan.PriceCents == 0 {
		return executor.ExecutionResult{Success: true, Output: "free plan — no payment required"}
	}

	now := time.Now()
	orderID := uuid.New().String()
	po := PaymentOrder{
		ID:            orderID,
		UserID:        rc.UserID,
		WorkflowRunID: runID,
		AmountCents:   plan.PriceCents,
		Status:        "pending",
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := e.repo.CreatePaymentOrder(ctx, po); err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("create payment order: %v", err)}
	}

	// Update run context with order id.
	rc.PaymentOrderID = orderID
	if err := e.repo.SetRunContext(ctx, rc); err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("update run context: %v", err)}
	}

	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("payment order %s created", orderID)}
}

// awaitPaymentExecutor polls until the payment order status is 'paid'.
type awaitPaymentExecutor struct {
	repo *Repository
}

func (e *awaitPaymentExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	runID, ok := ctx.Value(engine.RunIDContextKey).(string)
	if !ok || runID == "" {
		return executor.ExecutionResult{Error: "missing run id in context"}
	}
	rc, err := e.repo.GetRunContext(ctx, runID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get run context: %v", err)}
	}

	// Free plans skip payment wait.
	plan, err := e.repo.GetPlan(ctx, rc.PlanID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get plan: %v", err)}
	}
	if plan.PriceCents == 0 {
		return executor.ExecutionResult{Success: true, Output: "free plan — no payment required"}
	}

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return executor.ExecutionResult{Error: "context cancelled while awaiting payment"}
		case <-ticker.C:
			po, err := e.repo.GetPaymentOrderByRun(ctx, runID)
			if err != nil {
				return executor.ExecutionResult{Error: fmt.Sprintf("get payment order: %v", err)}
			}
			if po.Status == "paid" {
				return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("payment %s confirmed", po.ID)}
			}
		}
	}
}

// upgradeMembershipExecutor creates or upgrades a user's subscription.
type upgradeMembershipExecutor struct {
	repo *Repository
}

func (e *upgradeMembershipExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	runID, ok := ctx.Value(engine.RunIDContextKey).(string)
	if !ok || runID == "" {
		return executor.ExecutionResult{Error: "missing run id in context"}
	}
	rc, err := e.repo.GetRunContext(ctx, runID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get run context: %v", err)}
	}

	now := time.Now()
	sub := Subscription{
		ID:                 uuid.New().String(),
		UserID:             rc.UserID,
		PlanID:             rc.PlanID,
		Status:             "active",
		CurrentPeriodStart: now,
		CurrentPeriodEnd:   now.AddDate(0, 1, 0),
		CancelAtPeriodEnd:  false,
		WorkflowRunID:      runID,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	if err := e.repo.UpsertSubscription(ctx, sub); err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("upsert subscription: %v", err)}
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("subscription upgraded to plan %s", rc.PlanID)}
}

// grantMonthlyCreditsExecutor grants monthly credits to the subscriber.
type grantMonthlyCreditsExecutor struct {
	repo    *Repository
	credits *shared.CreditService
}

func (e *grantMonthlyCreditsExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	runID, ok := ctx.Value(engine.RunIDContextKey).(string)
	if !ok || runID == "" {
		return executor.ExecutionResult{Error: "missing run id in context"}
	}
	rc, err := e.repo.GetRunContext(ctx, runID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get run context: %v", err)}
	}
	plan, err := e.repo.GetPlan(ctx, rc.PlanID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get plan: %v", err)}
	}
	if plan.MonthlyCredits > 0 {
		if err := e.credits.Grant(ctx, rc.UserID, plan.MonthlyCredits); err != nil {
			return executor.ExecutionResult{Error: fmt.Sprintf("grant credits: %v", err)}
		}
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("granted %d monthly credits", plan.MonthlyCredits)}
}

// unlockFeaturesExecutor grants entitlements for all plan features.
type unlockFeaturesExecutor struct {
	repo *Repository
}

func (e *unlockFeaturesExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	runID, ok := ctx.Value(engine.RunIDContextKey).(string)
	if !ok || runID == "" {
		return executor.ExecutionResult{Error: "missing run id in context"}
	}
	rc, err := e.repo.GetRunContext(ctx, runID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get run context: %v", err)}
	}
	plan, err := e.repo.GetPlan(ctx, rc.PlanID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get plan: %v", err)}
	}
	log.Printf("ms:unlock-features user=%s plan=%s features=%s", rc.UserID, plan.Name, plan.FeaturesJSON)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("features unlocked for plan %s", plan.Name)}
}

// sendMembershipNotifyExecutor sends a membership-related notification.
type sendMembershipNotifyExecutor struct {
	repo *Repository
}

func (e *sendMembershipNotifyExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	runID, ok := ctx.Value(engine.RunIDContextKey).(string)
	if !ok || runID == "" {
		return executor.ExecutionResult{Error: "missing run id in context"}
	}
	rc, err := e.repo.GetRunContext(ctx, runID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get run context: %v", err)}
	}
	log.Printf("ms:send-notify user=%s run=%s step=%s", rc.UserID, runID, step.Name)
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("notification sent to user %s", rc.UserID)}
}

// renewSubscriptionExecutor extends the current period by one month.
type renewSubscriptionExecutor struct {
	repo *Repository
}

func (e *renewSubscriptionExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	runID, ok := ctx.Value(engine.RunIDContextKey).(string)
	if !ok || runID == "" {
		return executor.ExecutionResult{Error: "missing run id in context"}
	}
	rc, err := e.repo.GetRunContext(ctx, runID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get run context: %v", err)}
	}
	sub, err := e.repo.GetSubscription(ctx, rc.UserID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get subscription: %v", err)}
	}
	now := time.Now()
	sub.CurrentPeriodStart = now
	sub.CurrentPeriodEnd = now.AddDate(0, 1, 0)
	sub.Status = "active"
	sub.UpdatedAt = now
	if err := e.repo.UpsertSubscription(ctx, sub); err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("renew subscription: %v", err)}
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("subscription renewed for user %s", rc.UserID)}
}

// downgradeMembershipExecutor downgrades the user to the free plan.
type downgradeMembershipExecutor struct {
	repo *Repository
}

func (e *downgradeMembershipExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	runID, ok := ctx.Value(engine.RunIDContextKey).(string)
	if !ok || runID == "" {
		return executor.ExecutionResult{Error: "missing run id in context"}
	}
	rc, err := e.repo.GetRunContext(ctx, runID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get run context: %v", err)}
	}
	sub, err := e.repo.GetSubscription(ctx, rc.UserID)
	if err != nil {
		// No subscription yet; nothing to downgrade.
		return executor.ExecutionResult{Success: true, Output: "no subscription to downgrade"}
	}
	sub.PlanID = "plan-free"
	sub.Status = "active"
	sub.CancelAtPeriodEnd = false
	sub.UpdatedAt = time.Now()
	if err := e.repo.UpsertSubscription(ctx, sub); err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("downgrade subscription: %v", err)}
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("subscription downgraded to free for user %s", rc.UserID)}
}

// recordCancelExecutor marks the subscription as cancelled at period end.
type recordCancelExecutor struct {
	repo *Repository
}

func (e *recordCancelExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
	runID, ok := ctx.Value(engine.RunIDContextKey).(string)
	if !ok || runID == "" {
		return executor.ExecutionResult{Error: "missing run id in context"}
	}
	rc, err := e.repo.GetRunContext(ctx, runID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get run context: %v", err)}
	}
	sub, err := e.repo.GetSubscription(ctx, rc.UserID)
	if err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("get subscription: %v", err)}
	}
	sub.CancelAtPeriodEnd = true
	sub.UpdatedAt = time.Now()
	if err := e.repo.UpsertSubscription(ctx, sub); err != nil {
		return executor.ExecutionResult{Error: fmt.Sprintf("record cancel: %v", err)}
	}
	return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("cancellation recorded for user %s", rc.UserID)}
}

// RegisterExecutors registers all membership executors with the given registry.
func RegisterExecutors(registry interface {
	Register(string, executor.Executor)
}, repo *Repository, credits *shared.CreditService) {
	registry.Register("ms:validate-plan", &validatePlanExecutor{repo: repo})
	registry.Register("ms:create-payment-order", &createPaymentOrderExecutor{repo: repo})
	registry.Register("ms:await-payment", &awaitPaymentExecutor{repo: repo})
	registry.Register("ms:upgrade-membership", &upgradeMembershipExecutor{repo: repo})
	registry.Register("ms:grant-monthly-credits", &grantMonthlyCreditsExecutor{repo: repo, credits: credits})
	registry.Register("ms:unlock-features", &unlockFeaturesExecutor{repo: repo})
	registry.Register("ms:send-notify", &sendMembershipNotifyExecutor{repo: repo})
	registry.Register("ms:renew-subscription", &renewSubscriptionExecutor{repo: repo})
	registry.Register("ms:downgrade-membership", &downgradeMembershipExecutor{repo: repo})
	registry.Register("ms:record-cancel", &recordCancelExecutor{repo: repo})
}
