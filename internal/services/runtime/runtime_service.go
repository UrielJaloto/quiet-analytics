package runtime

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"
)

var ErrUnknownRole = errors.New("unknown role")

type Resource interface {
	Open(ctx context.Context) error
	Close() error
}

type Task func(ctx context.Context) error

type Job struct {
	Name     string
	Interval time.Duration
	Run      func(ctx context.Context) error
}

type Role struct {
	Resources []Resource
	Tasks     map[string]Task
	Jobs      []Job
}

type Plan struct {
	Always Role
	Roles  map[string]Role
}

type SchemaMigrator interface {
	Migrate(ctx context.Context) (int, error)
}

type TopicCreator interface {
	CreateTopic(ctx context.Context) (bool, error)
}

type Migrations struct {
	Resources  []Resource
	Postgres   SchemaMigrator
	ClickHouse SchemaMigrator
	Topic      TopicCreator
}

type Migration struct {
	Postgres     int
	ClickHouse   int
	TopicCreated bool
}

type Clock interface {
	Tick(ctx context.Context, interval time.Duration) <-chan time.Time
}

type Logger interface {
	Error(message string, arguments ...any)
}

type RuntimeService struct {
	plan       Plan
	migrations Migrations
	clock      Clock
	log        Logger
}

func NewRuntimeService(plan Plan, migrations Migrations, clock Clock, log Logger) *RuntimeService {
	return &RuntimeService{plan: plan, migrations: migrations, clock: clock, log: log}
}

func (s *RuntimeService) Serve(ctx context.Context, roles []string) (err error) {
	selected, err := s.selectRoles(roles)
	if err != nil {
		return err
	}
	opened, err := openResources(ctx, collectResources(selected))
	defer func() { err = errors.Join(err, closeResources(opened)) }()
	if err != nil {
		return err
	}
	return runTasks(ctx, s.collectTasks(selected))
}

func (s *RuntimeService) Migrate(ctx context.Context) (migration Migration, err error) {
	opened, err := openResources(ctx, s.migrations.Resources)
	defer func() { err = errors.Join(err, closeResources(opened)) }()
	if err != nil {
		return Migration{}, err
	}
	if migration.Postgres, err = s.migrations.Postgres.Migrate(ctx); err != nil {
		return Migration{}, err
	}
	if migration.ClickHouse, err = s.migrations.ClickHouse.Migrate(ctx); err != nil {
		return Migration{}, err
	}
	if migration.TopicCreated, err = s.migrations.Topic.CreateTopic(ctx); err != nil {
		return Migration{}, err
	}
	return migration, nil
}

func (s *RuntimeService) selectRoles(names []string) ([]Role, error) {
	selected := []Role{s.plan.Always}
	for _, name := range names {
		role, found := s.plan.Roles[name]
		if !found {
			return nil, fmt.Errorf("%w: %s", ErrUnknownRole, name)
		}
		selected = append(selected, role)
	}
	return selected, nil
}

func (s *RuntimeService) collectTasks(roles []Role) map[string]Task {
	tasks := map[string]Task{}
	for _, role := range roles {
		maps.Copy(tasks, role.Tasks)
		s.addJobs(tasks, role.Jobs)
	}
	return tasks
}

func (s *RuntimeService) addJobs(tasks map[string]Task, jobs []Job) {
	for _, job := range jobs {
		tasks[job.Name] = s.repeatJob(job)
	}
}

func (s *RuntimeService) repeatJob(job Job) Task {
	return func(ctx context.Context) error {
		ticks := s.clock.Tick(ctx, job.Interval)
		for {
			s.runJobOnce(ctx, job)
			select {
			case <-ctx.Done():
				return nil
			case <-ticks:
			}
		}
	}
}

func (s *RuntimeService) runJobOnce(ctx context.Context, job Job) {
	if err := job.Run(ctx); err != nil && ctx.Err() == nil {
		s.log.Error(job.Name, "error", err.Error())
	}
}

func collectResources(roles []Role) []Resource {
	var resources []Resource
	for _, role := range roles {
		resources = appendMissing(resources, role.Resources)
	}
	return resources
}

func appendMissing(resources, candidates []Resource) []Resource {
	for _, candidate := range candidates {
		if !slices.Contains(resources, candidate) {
			resources = append(resources, candidate)
		}
	}
	return resources
}

func openResources(ctx context.Context, resources []Resource) ([]Resource, error) {
	opened := make([]Resource, 0, len(resources))
	for _, resource := range resources {
		if err := resource.Open(ctx); err != nil {
			return opened, err
		}
		opened = append(opened, resource)
	}
	return opened, nil
}

func closeResources(resources []Resource) error {
	var failures []error
	for index := len(resources) - 1; index >= 0; index-- {
		failures = append(failures, resources[index].Close())
	}
	return errors.Join(failures...)
}
