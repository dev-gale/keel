package job

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/robfig/cron/v3"

	"keel/server/internal/config"
	"keel/server/internal/shared/apperror"
)

// HandlerFunc is one registered in-process job.
type HandlerFunc func(ctx context.Context, params map[string]any) error

// Scheduler owns the cron loops and executes tasks.
type Scheduler struct {
	repo     Repository
	locker   Locker
	metrics  Metrics
	cfg      config.JobsConfig
	logger   *slog.Logger
	handlers map[string]HandlerFunc
	mu       sync.RWMutex
	cron     *cron.Cron
}

func NewScheduler(repo Repository, locker Locker, metrics Metrics, cfg config.JobsConfig, logger *slog.Logger) *Scheduler {
	return &Scheduler{
		repo: repo, locker: locker, metrics: metrics, cfg: cfg, logger: logger,
		handlers: make(map[string]HandlerFunc), cron: cron.New(cron.WithLocation(time.Local)),
	}
}

// RegisterBuiltin adds an in-process job handler by name.
func (s *Scheduler) RegisterBuiltin(name string, handler HandlerFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.handlers[name] = handler
}

func (s *Scheduler) Start(ctx context.Context) error { return s.Reload(ctx) }

func (s *Scheduler) Stop(ctx context.Context) error {
	stopCtx := s.cron.Stop()
	select {
	case <-stopCtx.Done():
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Reload rebuilds the cron table from enabled tasks.
func (s *Scheduler) Reload(ctx context.Context) error {
	tasks, err := s.repo.ListEnabled(ctx)
	if err != nil {
		return err
	}
	next := cron.New(cron.WithLocation(time.Local))
	for _, task := range tasks {
		task := task
		if !validCron(task.CronExpr) {
			continue
		}
		if _, err := next.AddFunc(task.CronExpr, func() { s.executeScheduled(task) }); err != nil {
			s.logger.Warn("register cron job", "job_id", task.ID, "error", err)
		}
	}
	s.mu.Lock()
	previous := s.cron
	s.cron = next
	s.mu.Unlock()
	previous.Stop()
	s.mu.RLock()
	current := s.cron
	s.mu.RUnlock()
	current.Start()
	return nil
}

// ValidateTarget enforces the Go-registry and HTTP-allowlist constraints.
func (s *Scheduler) ValidateTarget(jobType, target string) error {
	switch jobType {
	case TypeGo:
		s.mu.RLock()
		_, ok := s.handlers[target]
		s.mu.RUnlock()
		if !ok {
			return apperror.Invalid("Go job target is not registered")
		}
	case TypeHTTP:
		if _, ok := s.cfg.HTTPTargets[target]; !ok {
			return apperror.Invalid("HTTP job target is not in the configured allowlist")
		}
	default:
		return apperror.Invalid("job type must be go or http")
	}
	return nil
}

func (s *Scheduler) executeScheduled(task Task) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(task.TimeoutSeconds+30)*time.Second)
	defer cancel()
	now := time.Now()
	lockKey := fmt.Sprintf("lock:job:%d", task.ID)
	token := uuid.NewString()
	locked, err := s.locker.Acquire(ctx, lockKey, token, time.Duration(task.TimeoutSeconds+30)*time.Second)
	if err != nil {
		s.logger.Warn("acquire job lock failed", "job_id", task.ID, "error", err)
		return
	}
	if !locked {
		s.recordSkipped(ctx, task, now, "job is already running")
		return
	}
	defer s.locker.Release(context.WithoutCancel(ctx), lockKey, token)
	run := Run{
		TenantID: task.TenantID, JobID: task.ID, JobName: task.Name, TriggerType: "scheduled",
		ScheduledAt: &now, StartedAt: now, Status: "running",
	}
	if err := s.repo.CreateRun(ctx, &run); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate key") {
			return
		}
		s.logger.Warn("create scheduled job run", "job_id", task.ID, "error", err)
		return
	}
	s.run(context.WithoutCancel(ctx), task, &run)
}

// Trigger runs a task immediately and returns the pending run row.
func (s *Scheduler) Trigger(ctx context.Context, task Task, triggerType string) (*Run, error) {
	lockKey := fmt.Sprintf("lock:job:%d", task.ID)
	token := uuid.NewString()
	locked, err := s.locker.Acquire(ctx, lockKey, token, time.Duration(task.TimeoutSeconds+30)*time.Second)
	if err != nil {
		return nil, apperror.Wrap(apperror.CodeUnavailable, 503, "job lock service unavailable", err)
	}
	now := time.Now()
	if !locked {
		run := Run{
			TenantID: task.TenantID, JobID: task.ID, JobName: task.Name, TriggerType: triggerType,
			StartedAt: now, Status: "skipped", ErrorMessage: "job is already running",
		}
		if err := s.repo.CreateRun(ctx, &run); err != nil {
			return nil, err
		}
		return &run, nil
	}
	run := Run{
		TenantID: task.TenantID, JobID: task.ID, JobName: task.Name, TriggerType: triggerType,
		StartedAt: now, Status: "running",
	}
	if err := s.repo.CreateRun(ctx, &run); err != nil {
		s.locker.Release(context.WithoutCancel(ctx), lockKey, token)
		return nil, err
	}
	go func() {
		defer s.locker.Release(context.Background(), lockKey, token)
		runCtx, cancel := context.WithTimeout(context.Background(), time.Duration(task.TimeoutSeconds)*time.Second)
		defer cancel()
		s.run(runCtx, task, &run)
	}()
	return &run, nil
}

func (s *Scheduler) run(ctx context.Context, task Task, run *Run) {
	start := time.Now()
	status := "success"
	message := ""
	var params map[string]any
	if task.ParamsJSON != "" {
		_ = json.Unmarshal([]byte(task.ParamsJSON), &params)
	}
	timeout := time.Duration(task.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var err error
	switch task.JobType {
	case TypeGo:
		s.mu.RLock()
		handler, ok := s.handlers[task.TargetKey]
		s.mu.RUnlock()
		if !ok {
			err = errors.New("registered Go job is unavailable")
		} else {
			err = handler(runCtx, params)
		}
	case TypeHTTP:
		err = s.runHTTP(runCtx, task.TargetKey)
	default:
		err = errors.New("unsupported job type")
	}
	if err != nil {
		status = "failed"
		message = truncate(err.Error(), 1000)
	}
	finished := time.Now()
	run.FinishedAt = &finished
	run.Status = status
	run.DurationMS = finished.Sub(start).Milliseconds()
	run.ErrorMessage = message
	if updateErr := s.repo.UpdateRun(context.WithoutCancel(ctx), *run); updateErr != nil {
		s.logger.Error("update job run", "job_id", task.ID, "error", updateErr)
	}
	if s.metrics != nil {
		s.metrics.JobFinished(status)
	}
}

func (s *Scheduler) runHTTP(ctx context.Context, targetKey string) error {
	target, ok := s.cfg.HTTPTargets[targetKey]
	if !ok {
		return errors.New("HTTP target is not configured")
	}
	method := strings.ToUpper(strings.TrimSpace(target.Method))
	if method == "" {
		method = http.MethodGet
	}
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return errors.New("HTTP method is not allowed")
	}
	var body io.Reader
	if target.Body != "" {
		body = strings.NewReader(target.Body)
	}
	req, err := http.NewRequestWithContext(ctx, method, target.URL, body)
	if err != nil {
		return err
	}
	for key, value := range target.Headers {
		req.Header.Set(key, value)
	}
	client := &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP target returned status %d", resp.StatusCode)
	}
	return nil
}

func (s *Scheduler) recordSkipped(ctx context.Context, task Task, scheduled time.Time, reason string) {
	run := Run{
		TenantID: task.TenantID, JobID: task.ID, JobName: task.Name, TriggerType: "scheduled",
		ScheduledAt: &scheduled, StartedAt: scheduled, Status: "skipped", ErrorMessage: reason,
	}
	if err := s.repo.CreateRun(ctx, &run); err != nil && !strings.Contains(strings.ToLower(err.Error()), "duplicate key") {
		s.logger.Warn("record skipped job run", "job_id", task.ID, "error", err)
	}
}

func truncate(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return value[:max]
}

func validCron(expr string) bool {
	_, err := parseCron(expr)
	return err == nil
}

func parseCron(expr string) (cron.Schedule, error) {
	// robfig/cron expects a space after a time zone prefix.
	if (strings.HasPrefix(expr, "TZ=") || strings.HasPrefix(expr, "CRON_TZ=")) && !strings.Contains(expr, " ") {
		return nil, errors.New("cron expression is missing after its time zone")
	}
	return cron.ParseStandard(expr)
}
