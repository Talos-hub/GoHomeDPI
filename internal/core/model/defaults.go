package model

// DefaultConfig возвращает конфигурацию по умолчанию.
//
// Значения подобраны как стартовая точка для российских провайдеров: TTL
// фейка 8 (уточняется автоподбором), разрез ClientHello на 1-м и 2-м байте,
// QUIC — гибрид «сначала фрагментация, при неудаче блок».
func DefaultConfig() Config {
	youtube := []string{
		"youtube.com",
		"googlevideo.com",
		"ytimg.com",
		"ggpht.com",
		"youtube-nocookie.com",
	}

	base := StrategyConfig{
		TTL:      8,
		SplitPos: []int{1, 2},
		Fooling:  []string{"md5sig"},
		Repeats:  1,
	}

	return Config{
		Version:  CurrentConfigVersion,
		Log:      LogConfig{Level: "info", MaxAgeDays: 30},
		Defaults: base,
		Profiles: []Profile{{
			Name:     "youtube",
			Strategy: base,
			Hosts:    youtube,
		}},
		Hosts:   []HostRule{},
		QUIC:    QUICConfig{Mode: "auto", ProbeWindowMS: 1500, StickyTTLMin: 10},
		Autottl: AutottlConfig{Enabled: true, Min: 1, Max: 12},
	}
}
