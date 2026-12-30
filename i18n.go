package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"

	kit "ihub-plugin-weather/kit"
)

//go:embed locales/zh-CN.json
var zhRaw []byte

//go:embed locales/en.json
var enRaw []byte

//go:embed hero.html
var heroHTML string

var catZH map[string]string
var catEN map[string]string

func init() {
	_ = json.Unmarshal(zhRaw, &catZH)
	_ = json.Unmarshal(enRaw, &catEN)
}

func tr(locale, key string, vars map[string]any) string {
	s := ""
	if kit.IsZh(locale) {
		s = catZH[key]
	}
	if s == "" {
		s = catEN[key]
	}
	if s == "" {
		s = key
	}
	for k, v := range vars {
		s = strings.ReplaceAll(s, "{"+k+"}", fmt.Sprint(v))
	}
	return s
}

func clip80(s string) string {
	r := []rune(s)
	if len(r) <= 80 {
		return s
	}
	return string(r[:79]) + "…"
}

// WMO code -> (emoji, locale text key)
var wmoTable = map[int][2]string{
	0: {"☀️", "wmo.clear"}, 1: {"🌤️", "wmo.mainly_clear"}, 2: {"⛅", "wmo.partly_cloudy"},
	3: {"☁️", "wmo.overcast"}, 45: {"🌫️", "wmo.fog"}, 48: {"🌫️", "wmo.rime"},
	51: {"🌦️", "wmo.drizzle"}, 53: {"🌦️", "wmo.drizzle"}, 55: {"🌦️", "wmo.drizzle"},
	56: {"🌧️", "wmo.freezing_drizzle"}, 57: {"🌧️", "wmo.freezing_drizzle"},
	61: {"🌧️", "wmo.rain"}, 63: {"🌧️", "wmo.rain"}, 65: {"🌧️", "wmo.rain"},
	66: {"🌧️", "wmo.freezing_rain"}, 67: {"🌧️", "wmo.freezing_rain"},
	71: {"🌨️", "wmo.snow"}, 73: {"🌨️", "wmo.snow"}, 75: {"❄️", "wmo.snow"}, 77: {"🌨️", "wmo.snow_grains"},
	80: {"🌦️", "wmo.showers"}, 81: {"🌦️", "wmo.showers"}, 82: {"⛈️", "wmo.showers"},
	85: {"🌨️", "wmo.snow_showers"}, 86: {"🌨️", "wmo.snow_showers"},
	95: {"⛈️", "wmo.thunderstorm"}, 96: {"⛈️", "wmo.thunderstorm"}, 99: {"⛈️", "wmo.thunderstorm"},
}

func codeInt(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	default:
		return -1
	}
}

func wmoEmoji(code any) string {
	if pair, ok := wmoTable[codeInt(code)]; ok {
		return pair[0]
	}
	return "🌡️"
}

func wmoLabel(code any, locale string) string {
	if pair, ok := wmoTable[codeInt(code)]; ok {
		return tr(locale, pair[1], nil)
	}
	return tr(locale, "wmo.unknown", nil)
}

func phaseText(key, locale string) string {
	if key == "" {
		return ""
	}
	return tr(locale, "phase."+key, nil)
}

func moonPhaseText(key, locale string) string {
	// key already looks like "moon.waning_gibbous"
	if key == "" {
		return ""
	}
	return tr(locale, key, nil)
}

func walkText(key, locale string) string {
	// key already looks like "walk.ideal"
	if key == "" {
		return ""
	}
	return tr(locale, key, nil)
}
