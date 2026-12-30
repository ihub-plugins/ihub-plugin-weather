package main

import (
	"strings"

	kit "ihub-plugin-weather/kit"
)

type toolError struct {
	Msg  string
	Hint string
}

func (e *toolError) Error() string { return e.Msg }

func geoLang(locale string) string {
	if kit.IsZh(locale) {
		return "zh"
	}
	return "en"
}

func places(query string, count int, locale string) ([]map[string]any, *toolError) {
	if strings.TrimSpace(query) == "" {
		return []map[string]any{}, nil
	}
	lang := geoLang(locale)
	found, err := geocode(query, count, lang)
	if err != nil {
		return nil, &toolError{Msg: tr(locale, "err.geocode", nil), Hint: tr(locale, "err.geocode_hint", nil)}
	}
	if len(found) > 0 {
		return found, nil
	}
	other := "en"
	if lang == "en" {
		other = "zh"
	}
	found, err = geocode(query, count, other)
	if err != nil {
		return nil, &toolError{Msg: tr(locale, "err.geocode", nil), Hint: tr(locale, "err.geocode_hint", nil)}
	}
	if found == nil {
		found = []map[string]any{}
	}
	return found, nil
}

func addLocationTo(cfg weatherConfig, loc map[string]any) weatherConfig {
	id, _ := loc["id"].(string)
	out := make([]map[string]any, len(cfg.Locations))
	copy(out, cfg.Locations)
	replaced := false
	for i, ex := range out {
		if ex["id"] == id {
			out[i] = loc
			replaced = true
			break
		}
	}
	if !replaced {
		out = append(out, loc)
	}
	cfg.Locations = out
	return cfg
}

func dropLocationFrom(cfg weatherConfig, key string) (weatherConfig, bool) {
	kept := []map[string]any{}
	for _, x := range cfg.Locations {
		id, _ := x["id"].(string)
		nm, _ := x["name"].(string)
		if key != id && key != nm {
			kept = append(kept, x)
		}
	}
	changed := len(kept) != len(cfg.Locations)
	cfg.Locations = kept
	return cfg, changed
}

func addCompanionTo(cfg weatherConfig, comp map[string]any) weatherConfig {
	id, _ := comp["id"].(string)
	comps := make([]map[string]any, len(cfg.Companions))
	copy(comps, cfg.Companions)
	for i, ex := range comps {
		if ex["id"] == id {
			comps[i] = comp
			cfg.Companions = comps
			return cfg
		}
	}
	if len(comps) >= maxCompanions {
		comps = comps[len(comps)-(maxCompanions-1):]
	}
	comps = append(comps, comp)
	cfg.Companions = comps
	return cfg
}

func dropCompanionFrom(cfg weatherConfig, key string) (weatherConfig, bool) {
	kept := []map[string]any{}
	for _, x := range cfg.Companions {
		id, _ := x["id"].(string)
		lb, _ := x["label"].(string)
		nm, _ := x["name"].(string)
		if key != id && key != lb && key != nm {
			kept = append(kept, x)
		}
	}
	changed := len(kept) != len(cfg.Companions)
	cfg.Companions = kept
	return cfg, changed
}

func pickLocation(location, locale string) (map[string]any, *toolError) {
	cfg := loadWeatherConfig()
	if location == "" {
		if len(cfg.Locations) == 0 {
			return nil, &toolError{Msg: tr(locale, "status.none", nil), Hint: tr(locale, "err.config_hint", nil)}
		}
		return cfg.Locations[0], nil
	}
	for _, loc := range cfg.Locations {
		if loc["id"] == location || loc["name"] == location {
			return loc, nil
		}
	}
	found, terr := places(location, 1, locale)
	if terr != nil {
		return nil, terr
	}
	if len(found) == 0 {
		return nil, &toolError{
			Msg:  tr(locale, "err.unknown_location", map[string]any{"id": location}),
			Hint: tr(locale, "err.unknown_location_hint", nil),
		}
	}
	lat, _ := toF(found[0]["lat"])
	lon, _ := toF(found[0]["lon"])
	tz, _ := found[0]["tz"].(string)
	loc, err := makeLocation(nameOfMap(found[0]), lat, lon, "", tz)
	if err != nil {
		return nil, &toolError{
			Msg:  tr(locale, "err.unknown_location", map[string]any{"id": location}),
			Hint: tr(locale, "err.unknown_location_hint", nil),
		}
	}
	return loc, nil
}

func heroData(data map[string]any, loc map[string]any, unit string, dial map[string]any, locale string) map[string]any {
	now := mapMap(data, "now")
	today := map[string]any{}
	if days, ok := data["days"].([]map[string]any); ok && len(days) > 0 {
		today = days[0]
	}
	shown := func(v any) any {
		n, ok := toF(v)
		if !ok {
			return nil
		}
		return pyRound(n)
	}
	shownTemp := func(v any) any {
		n, ok := tempNumber(v, unit)
		if !ok {
			return nil
		}
		return pyRound(n)
	}
	sun := dial["sun"].(map[string]any)
	bands := dial["bands"].(map[string]any)
	moon := dial["moon"].(map[string]any)

	return map[string]any{
		"name":       loc["name"],
		"icon":       wmoEmoji(now["code"]),
		"text":       wmoLabel(now["code"], locale),
		"temp":       shownTemp(now["temp"]),
		"feels":      shownTemp(now["apparent"]),
		"humidity":   now["humidity"],
		"wind":       shown(now["wind"]),
		"pop":        today["pop"],
		"hi":         shownTemp(today["hi"]),
		"lo":         shownTemp(today["lo"]),
		"unit":       unitLabel(unit),
		"now_min":    dial["now_min"],
		"phase":      sun["phase"],
		"bands":      bands,
		"sunrise":    bands["sunrise"],
		"sunset":     bands["sunset"],
		"moon_icon":  moon["icon"],
		"moon_illum": moon["illumination"],
		"labels": map[string]any{
			"feels":    tr(locale, "hero.feels", nil),
			"humidity": tr(locale, "hero.humidity", nil),
			"wind":     tr(locale, "hero.wind", nil),
			"pop":      tr(locale, "hero.pop", nil),
		},
	}
}
