package runtime

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

var errBoom = errors.New("boom")

func newService(plan Plan, migrations Migrations, journal *journal) (*RuntimeService, *manualClock) {
	clock := newManualClock()
	return NewRuntimeService(plan, migrations, clock, loggerSpy{journal: journal}), clock
}

func TestServe_OpensSharedResourcesOnceAndClosesInReverse(t *testing.T) {
	journal := &journal{}
	tracing, database := &resourceSpy{name: "tracing", journal: journal}, &resourceSpy{name: "database", journal: journal}
	failing := func(context.Context) error { return errBoom }
	plan := Plan{
		Always: Role{Resources: []Resource{tracing}, Tasks: map[string]Task{"metrics": waitForCancel}},
		Roles: map[string]Role{
			"collector": {Resources: []Resource{database}, Tasks: map[string]Task{"collector": failing}},
			"api":       {Resources: []Resource{database}, Tasks: map[string]Task{"api": waitForCancel}},
		},
	}
	service, _ := newService(plan, Migrations{}, journal)

	err := service.Serve(context.Background(), []string{"collector", "api"})

	if !errors.Is(err, errBoom) || err.Error() != "collector: boom" {
		t.Errorf("Serve = %v, want collector: boom", err)
	}
	if want := []string{"open tracing", "open database", "close database", "close tracing"}; !slices.Equal(journal.list(), want) {
		t.Errorf("journal = %v, want %v", journal.list(), want)
	}
}

func TestServe_UnknownRole_Fails(t *testing.T) {
	service, _ := newService(Plan{}, Migrations{}, &journal{})

	if err := service.Serve(context.Background(), []string{"web"}); !errors.Is(err, ErrUnknownRole) {
		t.Errorf("Serve = %v, want ErrUnknownRole", err)
	}
}

func TestServe_OpenFails_ClosesOnlyWhatOpened(t *testing.T) {
	journal := &journal{}
	first := &resourceSpy{name: "first", journal: journal, closeErr: errors.New("close first")}
	broken := &resourceSpy{name: "broken", journal: journal, openErr: errBoom}
	never := &resourceSpy{name: "never", journal: journal}
	plan := Plan{Always: Role{Resources: []Resource{first, broken, never}, Tasks: map[string]Task{"metrics": waitForCancel}}}
	service, _ := newService(plan, Migrations{}, journal)

	err := service.Serve(context.Background(), nil)

	if !errors.Is(err, errBoom) || err.Error() != "boom\nclose first" {
		t.Errorf("Serve = %q, want boom and the close failure", err)
	}
	if want := []string{"open first", "open broken", "close first"}; !slices.Equal(journal.list(), want) {
		t.Errorf("journal = %v, want %v", journal.list(), want)
	}
}

func TestServe_JobRunsAtStartAndOnEveryTick(t *testing.T) {
	journal := &journal{}
	runs := make(chan struct{}, 10)
	job := Job{Name: "forget salts", Interval: time.Hour, Run: func(context.Context) error {
		runs <- struct{}{}
		return errBoom
	}}
	service, clock := newService(Plan{Always: Role{Jobs: []Job{job}}}, Migrations{}, journal)
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)

	go func() { served <- service.Serve(ctx, nil) }()
	<-runs
	clock.ticks <- time.Time{}
	<-runs
	cancel()

	if err := <-served; err != nil {
		t.Fatalf("Serve = %v, want nil", err)
	}
	if logged := journal.list(); len(logged) != 2 || logged[0] != "forget saltserrorboom" {
		t.Errorf("logged = %v, want the job failure twice", logged)
	}
}

func TestServe_JobFailureAfterCancel_IsNotLogged(t *testing.T) {
	journal := &journal{}
	ctx, cancel := context.WithCancel(context.Background())
	job := Job{Name: "refresh sites", Run: func(context.Context) error {
		cancel()
		return context.Canceled
	}}
	service, _ := newService(Plan{Always: Role{Jobs: []Job{job}}}, Migrations{}, journal)

	if err := service.Serve(ctx, nil); err != nil {
		t.Fatalf("Serve = %v, want nil", err)
	}
	if logged := journal.list(); len(logged) != 0 {
		t.Errorf("logged = %v, want nothing", logged)
	}
}

func TestMigrate_RunsEveryStepAndCloses(t *testing.T) {
	journal := &journal{}
	database := &resourceSpy{name: "database", journal: journal}
	service, _ := newService(Plan{}, Migrations{
		Resources:  []Resource{database},
		Postgres:   migratorStub{count: 2},
		ClickHouse: migratorStub{count: 1},
		Topic:      topicStub{created: true},
	}, journal)

	migration, err := service.Migrate(context.Background())

	if err != nil || migration != (Migration{Postgres: 2, ClickHouse: 1, TopicCreated: true}) {
		t.Errorf("Migrate = %+v, %v", migration, err)
	}
	if want := []string{"open database", "close database"}; !slices.Equal(journal.list(), want) {
		t.Errorf("journal = %v, want %v", journal.list(), want)
	}
}

func TestMigrate_StepFails_ReturnsErr(t *testing.T) {
	cases := map[string]Migrations{
		"open":       {Resources: []Resource{&resourceSpy{journal: &journal{}, openErr: errBoom}}},
		"postgres":   {Postgres: migratorStub{err: errBoom}},
		"clickhouse": {Postgres: migratorStub{}, ClickHouse: migratorStub{err: errBoom}},
		"topic":      {Postgres: migratorStub{}, ClickHouse: migratorStub{}, Topic: topicStub{err: errBoom}},
	}
	for name, migrations := range cases {
		service, _ := newService(Plan{}, migrations, &journal{})

		migration, err := service.Migrate(context.Background())

		if !errors.Is(err, errBoom) || migration != (Migration{}) {
			t.Errorf("%s: Migrate = %+v, %v, want boom", name, migration, err)
		}
	}
}
