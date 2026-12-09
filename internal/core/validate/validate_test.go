package validate_test

import (
	"strings"
	"testing"

	"github.com/Talos-hub/GoHomeDPI/internal/core/model"
	"github.com/Talos-hub/GoHomeDPI/internal/core/validate"
)

func TestDefaultConfigIsValid(t *testing.T) {
	if err := validate.Config(model.DefaultConfig()); err != nil {
		t.Fatalf("конфигурация по умолчанию невалидна: %v", err)
	}
}

func TestConfigRejectsBrokenValues(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*model.Config)
		contain string
	}{
		{"версия схемы", func(cfg *model.Config) { cfg.Version = 99 }, "version"},
		{"уровень логов", func(cfg *model.Config) { cfg.Log.Level = "trace" }, "log.level"},
		{"срок хранения логов", func(cfg *model.Config) { cfg.Log.MaxAgeDays = -1 }, "max_age_days"},
		{"ttl", func(cfg *model.Config) { cfg.Defaults.TTL = 300 }, "ttl"},
		{"позиция разреза", func(cfg *model.Config) { cfg.Defaults.SplitPos = []int{0} }, "split_pos"},
		{"приём обмана", func(cfg *model.Config) { cfg.Defaults.Fooling = []string{"магия"} }, "fooling"},
		{"повторы", func(cfg *model.Config) { cfg.Defaults.Repeats = 99 }, "repeats"},
		{"режим quic", func(cfg *model.Config) { cfg.QUIC.Mode = "fast" }, "quic.mode"},
		{"окно quic", func(cfg *model.Config) { cfg.QUIC.ProbeWindowMS = 5 }, "probe_window_ms"},
		{"профиль не найден", func(cfg *model.Config) {
			cfg.Hosts = []model.HostRule{{Host: "youtube.com", Profile: "нет-такого"}}
		}, "не найден"},
		{"пустой хост", func(cfg *model.Config) {
			cfg.Hosts = []model.HostRule{{Host: "", Profile: "youtube"}}
		}, "пустым"},
		{"autottl min больше max", func(cfg *model.Config) {
			cfg.Autottl.Min = 50
			cfg.Autottl.Max = 10
		}, "autottl"},
		{"повтор профиля", func(cfg *model.Config) {
			cfg.Profiles = append(cfg.Profiles, cfg.Profiles[0])
		}, "повторно"},
		{"хост со схемой", func(cfg *model.Config) {
			cfg.Profiles[0].Hosts = []string{"https://youtube.com/"}
		}, "не является именем хоста"},
	}

	for _, testCase := range cases {
		cfg := model.DefaultConfig()
		testCase.mutate(&cfg)

		err := validate.Config(cfg)
		if err == nil {
			t.Fatalf("%s: ожидали ошибку", testCase.name)
		}
		if !strings.Contains(err.Error(), testCase.contain) {
			t.Fatalf("%s: ошибка %q не содержит %q", testCase.name, err, testCase.contain)
		}
	}
}
