package app_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Talos-hub/GoHomeDPI/internal/app"
	"github.com/Talos-hub/GoHomeDPI/internal/core/model"
	"github.com/Talos-hub/GoHomeDPI/internal/ports"
)

type fakeProber struct {
	result model.CheckResult
	err    error
}

func (p fakeProber) Check(context.Context, model.CheckTarget) (model.CheckResult, error) {
	return p.result, p.err
}

type fakeLogger struct{}

func (fakeLogger) Debug(string, ...ports.Attr) {}
func (fakeLogger) Info(string, ...ports.Attr)  {}
func (fakeLogger) Warn(string, ...ports.Attr)  {}
func (fakeLogger) Error(string, ...ports.Attr) {}

type fakeRepo struct {
	cfg model.Config
	err error
}

func (r fakeRepo) Load(context.Context) (model.Config, error) { return r.cfg, r.err }
func (r fakeRepo) Save(context.Context, model.Config) error   { return nil }
func (r fakeRepo) Path() string                               { return "fake-config.json" }

func TestCheckRun(t *testing.T) {
	checker := &app.Check{
		Prober: fakeProber{result: model.CheckResult{Target: "https://www.youtube.com/", OK: true, StatusCode: 200}},
		Log:    fakeLogger{},
	}

	results, err := checker.Run(context.Background(), []model.CheckTarget{{URL: "https://www.youtube.com/"}})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(results) != 1 || !results[0].OK {
		t.Fatalf("неожиданный результат: %+v", results)
	}
}

func TestCheckRunPropagatesError(t *testing.T) {
	sentinel := errors.New("сеть недоступна")
	checker := &app.Check{Prober: fakeProber{err: sentinel}, Log: fakeLogger{}}

	if _, err := checker.Run(context.Background(), []model.CheckTarget{{URL: "https://example.org/"}}); !errors.Is(err, sentinel) {
		t.Fatalf("ошибка потерялась: %v", err)
	}
}

func TestStartReportsUnsupported(t *testing.T) {
	starter := &app.Start{Config: fakeRepo{cfg: model.DefaultConfig()}, Log: fakeLogger{}}

	err := starter.Run(context.Background())
	if !errors.Is(err, ports.ErrUnsupported) {
		t.Fatalf("ожидали ErrUnsupported, получили %v", err)
	}
}

func TestStartRejectsInvalidConfig(t *testing.T) {
	cfg := model.DefaultConfig()
	cfg.Defaults.TTL = -5

	starter := &app.Start{Config: fakeRepo{cfg: cfg}, Log: fakeLogger{}}
	if err := starter.Run(context.Background()); err == nil {
		t.Fatal("ожидали ошибку валидации")
	}
}
