package job

import (
	"context"
	"strconv"
	"time"

	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/validate"
)

// Actor carries the acting principal for auditing columns.
type Actor struct {
	UserID   int64
	TenantID int64
}

// Service implements the task management use cases.
type Service struct {
	repo      Repository
	scheduler *Scheduler
}

func NewService(repo Repository, scheduler *Scheduler) *Service {
	return &Service{repo: repo, scheduler: scheduler}
}

// Scheduler exposes the scheduler for builtin registration and lifecycle.
func (s *Service) Scheduler() *Scheduler { return s.scheduler }

// ValidateTarget delegates to the scheduler allowlist checks.
func (s *Service) ValidateTarget(jobType, target string) error {
	return s.scheduler.ValidateTarget(jobType, target)
}

const idempotencyTTL = 5 * time.Minute

func itoa(value int64) string { return strconv.FormatInt(value, 10) }

func (s *Service) List(ctx context.Context, actor Actor, scope Filter) (Page, error) {
	scope.TenantID = actor.TenantID
	page, err := s.repo.List(ctx, scope)
	if err != nil {
		return Page{}, err
	}
	now := time.Now()
	for i := range page.Items {
		task := &page.Items[i]
		if task.Status != validate.StatusEnabled {
			continue
		}
		schedule, err := parseCron(task.CronExpr)
		if err != nil {
			continue
		}
		if next := schedule.Next(now); !next.IsZero() {
			task.NextRunAt = &next
		}
	}
	return page, nil
}

func (s *Service) Create(ctx context.Context, actor Actor, input Input) (int64, error) {
	if err := input.Validate(); err != nil {
		return 0, err
	}
	if err := s.ValidateTarget(input.JobType, input.TargetKey); err != nil {
		return 0, err
	}
	task := Task{
		TenantID: actor.TenantID, Name: input.Name, JobType: input.JobType, TargetKey: input.TargetKey,
		ParamsJSON: input.ParamsJSON, CronExpr: input.CronExpr, TimeoutSeconds: input.TimeoutSeconds,
		Status: input.Status, CreatedBy: actor.UserID, UpdatedBy: actor.UserID,
	}
	if err := s.repo.Create(ctx, &task); err != nil {
		return 0, err
	}
	if err := s.scheduler.Reload(ctx); err != nil {
		return 0, err
	}
	return task.ID, nil
}

func (s *Service) Update(ctx context.Context, actor Actor, id int64, input Input, scope Filter) error {
	if err := input.Validate(); err != nil {
		return err
	}
	if err := s.ValidateTarget(input.JobType, input.TargetKey); err != nil {
		return err
	}
	scope.TenantID = actor.TenantID
	current, err := s.repo.GetScoped(ctx, actor.TenantID, id, scope)
	if err != nil {
		return err
	}
	current.Name = input.Name
	current.JobType = input.JobType
	current.TargetKey = input.TargetKey
	current.ParamsJSON = input.ParamsJSON
	current.CronExpr = input.CronExpr
	current.TimeoutSeconds = input.TimeoutSeconds
	current.Status = input.Status
	current.UpdatedBy = actor.UserID
	if err := s.repo.Update(ctx, current); err != nil {
		return err
	}
	return s.scheduler.Reload(ctx)
}

func (s *Service) Delete(ctx context.Context, actor Actor, id int64, scope Filter) error {
	scope.TenantID = actor.TenantID
	if _, err := s.repo.GetScoped(ctx, actor.TenantID, id, scope); err != nil {
		return err
	}
	if err := s.repo.Delete(ctx, actor.TenantID, id); err != nil {
		return err
	}
	return s.scheduler.Reload(ctx)
}

func (s *Service) SetStatus(ctx context.Context, actor Actor, id int64, input StatusInput, scope Filter) error {
	if err := input.Normalize(); err != nil {
		return err
	}
	scope.TenantID = actor.TenantID
	if _, err := s.repo.GetScoped(ctx, actor.TenantID, id, scope); err != nil {
		return err
	}
	affected, err := s.repo.SetStatus(ctx, actor.TenantID, id, input.Status, actor.UserID)
	if err != nil {
		return err
	}
	if affected == 0 {
		return jobNotFound()
	}
	return s.scheduler.Reload(ctx)
}

func (s *Service) Trigger(ctx context.Context, actor Actor, id int64, scope Filter) (*Run, error) {
	scope.TenantID = actor.TenantID
	task, err := s.repo.GetScoped(ctx, actor.TenantID, id, scope)
	if err != nil {
		return nil, err
	}
	return s.scheduler.Trigger(ctx, task, "manual")
}

func (s *Service) ListRuns(ctx context.Context, actor Actor, id int64, scope Filter, page, pageSize int) (RunPage, error) {
	scope.TenantID = actor.TenantID
	if _, err := s.repo.GetScoped(ctx, actor.TenantID, id, scope); err != nil {
		return RunPage{}, err
	}
	return s.repo.ListRuns(ctx, RunFilter{TenantID: actor.TenantID, JobID: id, Page: page, PageSize: pageSize})
}

func (s *Service) GetRun(ctx context.Context, actor Actor, id int64, scope Filter) (Run, error) {
	run, err := s.repo.GetRun(ctx, actor.TenantID, id)
	if err != nil {
		return Run{}, err
	}
	scope.TenantID = actor.TenantID
	if _, err := s.repo.GetScoped(ctx, actor.TenantID, run.JobID, scope); err != nil {
		return Run{}, err
	}
	return run, nil
}

// TriggerIdempotency reserves an idempotency key for one manual trigger.
func (s *Service) TriggerIdempotency(ctx context.Context, actor Actor, key string) error {
	if key == "" {
		return nil
	}
	if len(key) > 128 {
		return apperror.Invalid("invalid idempotency key")
	}
	redisKey := "job:trigger:" + itoa(actor.TenantID) + ":" + itoa(actor.UserID) + ":" + key
	ok, err := s.scheduler.locker.SetNX(ctx, redisKey, "1", idempotencyTTL)
	if err != nil {
		return apperror.Wrap(apperror.CodeUnavailable, 503, "idempotency service unavailable", err)
	}
	if !ok {
		return apperror.Conflict("this idempotency key has already been used")
	}
	return nil
}
