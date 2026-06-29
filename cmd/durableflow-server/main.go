package main

import (
	"context"
	"log"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/diaoyuxuan/durableflow/internal/api"
	"github.com/diaoyuxuan/durableflow/internal/engine"
	"github.com/diaoyuxuan/durableflow/internal/executor"
	"github.com/diaoyuxuan/durableflow/internal/modules/campaigns"
	"github.com/diaoyuxuan/durableflow/internal/modules/compliance"
	"github.com/diaoyuxuan/durableflow/internal/modules/credits"
	"github.com/diaoyuxuan/durableflow/internal/modules/growth"
	"github.com/diaoyuxuan/durableflow/internal/modules/membership"
	"github.com/diaoyuxuan/durableflow/internal/modules/shared"
	tasksachievements "github.com/diaoyuxuan/durableflow/internal/modules/tasks_achievements"
	userlifecycle "github.com/diaoyuxuan/durableflow/internal/modules/user_lifecycle"
	"github.com/diaoyuxuan/durableflow/internal/scheduler"
	"github.com/diaoyuxuan/durableflow/internal/storage"
)

func main() {
	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "durableflow.db"
	}
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	workerMode := os.Getenv("WORKER_MODE") == "true"

	db, err := storage.OpenDB(dbPath)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer db.Close()

	if err := storage.Migrate(db); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	wfRepo := storage.NewWorkflowRepository(db)
	runRepo := storage.NewRunRepository(db)
	taskRepo := storage.NewTaskRepository(db)

	var eng *engine.WorkflowEngine
	var registry *executor.Registry

	if workerMode {
		log.Println("running in worker-task mode — steps dispatched to external workers")
		eng = engine.NewWorkflowEngineWithTasks(wfRepo, runRepo, taskRepo)
		// Start task reclaimer.
		reclaimer := engine.NewTaskReclaimer(taskRepo)
		go reclaimer.Run(context.Background())
	} else {
		registry = executor.NewRegistry()
		registry.Register("mock", executor.NewMockExecutor())
		registry.Register("shell", executor.NewShellExecutor())
		registry.Register("http", executor.NewHTTPExecutor())

		// Shared services.
		creditService := shared.NewCreditService(db)

		// User lifecycle module.
		ulRepo := userlifecycle.NewRepository(db)
		userlifecycle.RegisterExecutors(registry, ulRepo, creditService)

		if err := userlifecycle.RegisterWorkflows(context.Background(), wfRepo); err != nil {
			log.Fatalf("register user lifecycle workflows: %v", err)
		}

		// Membership module.
		msRepo := membership.NewRepository(db)
		if err := msRepo.SeedPlans(context.Background()); err != nil {
			log.Fatalf("seed membership plans: %v", err)
		}
		membership.RegisterExecutors(registry, msRepo, creditService)

		if err := membership.RegisterWorkflows(context.Background(), wfRepo); err != nil {
			log.Fatalf("register membership workflows: %v", err)
		}

		// Credits module.
		crRepo := credits.NewRepository(db)
		if err := crRepo.SeedPackages(context.Background()); err != nil {
			log.Fatalf("seed credit packages: %v", err)
		}
		credits.RegisterExecutors(registry, crRepo)
		if err := credits.RegisterWorkflows(context.Background(), wfRepo); err != nil {
			log.Fatalf("register credits workflows: %v", err)
		}

		// Tasks & Achievements module.
		taRepo := tasksachievements.NewRepository(db)
		if err := taRepo.SeedTaskDefinitions(context.Background()); err != nil {
			log.Fatalf("seed task definitions: %v", err)
		}
		tasksachievements.RegisterExecutors(registry, taRepo, creditService)
		if err := tasksachievements.RegisterWorkflows(context.Background(), wfRepo); err != nil {
			log.Fatalf("register tasks workflows: %v", err)
		}

		// Growth module.
		grRepo := growth.NewRepository(db)
		growth.RegisterExecutors(registry, grRepo, creditService)
		if err := growth.RegisterWorkflows(context.Background(), wfRepo); err != nil {
			log.Fatalf("register growth workflows: %v", err)
		}

		// Campaigns module.
		caRepo := campaigns.NewRepository(db)
		campaigns.RegisterExecutors(registry, caRepo, creditService)
		if err := campaigns.RegisterWorkflows(context.Background(), wfRepo); err != nil {
			log.Fatalf("register campaigns workflows: %v", err)
		}

		// Compliance module.
		coRepo := compliance.NewRepository(db)
		compliance.RegisterExecutors(registry, coRepo)
		if err := compliance.RegisterWorkflows(context.Background(), wfRepo); err != nil {
			log.Fatalf("register compliance workflows: %v", err)
		}

		eng = engine.NewWorkflowEngine(wfRepo, runRepo, registry)

		sched := scheduler.NewScheduler(eng)

		// Recover any runs that were in-progress before a crash.
		scanner := engine.NewRecoveryScanner(runRepo, sched)
		if err := scanner.ScanAndRecover(context.Background()); err != nil {
			log.Printf("recovery scan error (non-fatal): %v", err)
		}

		r := chi.NewRouter()
		r.Use(middleware.Logger)
		r.Use(middleware.Recoverer)
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Access-Control-Allow-Origin", "*")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Worker-ID")
				if r.Method == http.MethodOptions {
					w.WriteHeader(http.StatusNoContent)
					return
				}
				next.ServeHTTP(w, r)
			})
		})

		api.NewWorkflowHandler(wfRepo).RegisterRoutes(r)
		api.NewRunHandler(wfRepo, runRepo, sched).RegisterRoutes(r)
		api.NewWorkerHandler(taskRepo).RegisterRoutes(r)

		// Module routes.
		userlifecycle.NewHandler(ulRepo, wfRepo, runRepo, sched).RegisterRoutes(r)
		membership.NewHandler(msRepo, wfRepo, runRepo, sched).RegisterRoutes(r)
		credits.NewHandler(crRepo, wfRepo, runRepo, sched).RegisterRoutes(r)
		tasksachievements.NewHandler(taRepo, wfRepo, runRepo, sched).RegisterRoutes(r)
		growth.NewHandler(grRepo, wfRepo, runRepo, sched).RegisterRoutes(r)
		campaigns.NewHandler(caRepo, wfRepo, runRepo, sched).RegisterRoutes(r)
		compliance.NewHandler(coRepo, wfRepo, runRepo, sched).RegisterRoutes(r)

		log.Printf("durableflow listening on %s", addr)
		if err := http.ListenAndServe(addr, r); err != nil {
			log.Fatalf("server: %v", err)
		}
		return
	}

	sched := scheduler.NewScheduler(eng)

	// Recover any runs that were in-progress before a crash.
	scanner := engine.NewRecoveryScanner(runRepo, sched)
	if err := scanner.ScanAndRecover(context.Background()); err != nil {
		log.Printf("recovery scan error (non-fatal): %v", err)
	}

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Worker-ID")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	})

	api.NewWorkflowHandler(wfRepo).RegisterRoutes(r)
	api.NewRunHandler(wfRepo, runRepo, sched).RegisterRoutes(r)
	api.NewWorkerHandler(taskRepo).RegisterRoutes(r)

	log.Printf("durableflow listening on %s (worker-task mode)", addr)
	if err := http.ListenAndServe(addr, r); err != nil {
		log.Fatalf("server: %v", err)
	}
}
