package strategy_test

import (
	"testing"

	"github.com/Talos-hub/GoHomeDPI/internal/core/model"
	"github.com/Talos-hub/GoHomeDPI/internal/core/protocol/protocoltest"
	"github.com/Talos-hub/GoHomeDPI/internal/core/strategy"
)

func TestPlanClientHelloCoversWholePayload(t *testing.T) {
	payload, _ := protocoltest.BuildClientHello("www.youtube.com")

	plan, err := strategy.PlanClientHello(payload, model.StrategyConfig{SplitPos: []int{1, 2}})
	if err != nil {
		t.Fatalf("PlanClientHello: %v", err)
	}
	if plan.Host != "www.youtube.com" {
		t.Fatalf("Host = %q", plan.Host)
	}
	if len(plan.Segments) != 3 {
		t.Fatalf("ожидали 3 сегмента, получили %d", len(plan.Segments))
	}

	// Сегменты должны идти подряд и без дырок покрывать весь payload.
	previousEnd := 0
	for _, segment := range plan.Segments {
		if segment.Start != previousEnd {
			t.Fatalf("разрыв между сегментами: начало %d, ожидали %d", segment.Start, previousEnd)
		}
		if segment.End <= segment.Start {
			t.Fatalf("пустой сегмент [%d, %d)", segment.Start, segment.End)
		}
		previousEnd = segment.End
	}
	if previousEnd != len(payload) {
		t.Fatalf("сегменты заканчиваются на %d, payload длиной %d", previousEnd, len(payload))
	}
}

func TestPlanClientHelloSplitsInsideSNI(t *testing.T) {
	payload, sniOffset := protocoltest.BuildClientHello("www.youtube.com")
	// Режем имя хоста пополам: DPI не должен увидеть его целиком в первом сегменте.
	position := sniOffset + 3

	plan, err := strategy.PlanClientHello(payload, model.StrategyConfig{SplitPos: []int{position}})
	if err != nil {
		t.Fatalf("PlanClientHello: %v", err)
	}
	if len(plan.Segments) != 2 {
		t.Fatalf("ожидали 2 сегмента, получили %d", len(plan.Segments))
	}
	if plan.Segments[0].End != position {
		t.Fatalf("первый сегмент заканчивается на %d, ожидали %d", plan.Segments[0].End, position)
	}
}

func TestPlanClientHelloRejectsBadPositions(t *testing.T) {
	payload, _ := protocoltest.BuildClientHello("youtube.com")

	if _, err := strategy.PlanClientHello(payload, model.StrategyConfig{SplitPos: []int{0, len(payload), 99999}}); err == nil {
		t.Fatal("ожидали ошибку при позициях вне payload")
	}
}

func TestPlanClientHelloAddsFake(t *testing.T) {
	payload, _ := protocoltest.BuildClientHello("youtube.com")

	plan, err := strategy.PlanClientHello(payload, model.StrategyConfig{
		TTL:      8,
		SplitPos: []int{1},
		Fooling:  []string{"md5sig"},
		Repeats:  3,
	})
	if err != nil {
		t.Fatalf("PlanClientHello: %v", err)
	}
	if plan.Fake == nil {
		t.Fatal("ожидали фейковый пакет")
	}
	if plan.Fake.TTL != 8 {
		t.Fatalf("TTL = %d", plan.Fake.TTL)
	}
	if plan.Repeats != 3 {
		t.Fatalf("Repeats = %d", plan.Repeats)
	}
}

func TestResolve(t *testing.T) {
	cfg := model.DefaultConfig()

	cases := []struct {
		host        string
		wantProfile string
		wantOK      bool
	}{
		{"www.youtube.com", "youtube", true},
		{"youtube.com", "youtube", true},
		{"rr3---sn-4g5e6nz7.googlevideo.com", "youtube", true},
		{"example.org", "", false},
	}

	for _, testCase := range cases {
		resolution := strategy.Resolve(cfg, testCase.host)
		if resolution.Profile != testCase.wantProfile {
			t.Errorf("%s: профиль %q, ожидали %q", testCase.host, resolution.Profile, testCase.wantProfile)
		}
		if resolution.OK != testCase.wantOK {
			t.Errorf("%s: OK = %v, ожидали %v", testCase.host, resolution.OK, testCase.wantOK)
		}
	}
}

func TestResolvePrefersLongestPattern(t *testing.T) {
	cfg := model.Config{
		Version:  model.CurrentConfigVersion,
		Defaults: model.StrategyConfig{SplitPos: []int{1}},
		Profiles: []model.Profile{
			{Name: "wide", Strategy: model.StrategyConfig{SplitPos: []int{5}}, Hosts: []string{"youtube.com"}},
			{Name: "narrow", Strategy: model.StrategyConfig{SplitPos: []int{9}}, Hosts: []string{"www.youtube.com"}},
		},
	}

	resolution := strategy.Resolve(cfg, "www.youtube.com")
	if resolution.Profile != "narrow" {
		t.Fatalf("профиль %q, ожидали narrow", resolution.Profile)
	}
}

func TestPlanQUIC(t *testing.T) {
	cases := []struct {
		name   string
		mode   string
		verify bool
		failed bool
		want   strategy.QUICTier
	}{
		{"auto старт — фрагментируем", "auto", false, false, strategy.QUICFrag},
		{"auto успех — фрагментируем", "auto", true, false, strategy.QUICFrag},
		{"auto провал — блокируем", "auto", false, true, strategy.QUICBlock},
		{"явный frag не блокирует", "frag", false, true, strategy.QUICFrag},
		{"явный block", "block", true, false, strategy.QUICBlock},
		{"off", "off", true, true, strategy.QUICOFF},
	}

	for _, testCase := range cases {
		got := strategy.PlanQUIC(model.QUICConfig{Mode: testCase.mode}, testCase.verify, testCase.failed)
		if got != testCase.want {
			t.Errorf("%s: получили %v, ожидали %v", testCase.name, got, testCase.want)
		}
	}
}
