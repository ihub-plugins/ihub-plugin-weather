package main

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"sync"
	"time"

	kit "ihub-plugin-weather/kit"
)

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(io.LimitReader(r.Body, 512*1024)).Decode(dst); err != nil && err != io.EOF {
		kit.WriteJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return false
	}
	return true
}

func writeToolErr(w http.ResponseWriter, terr *toolError) {
	kit.WriteJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": terr.Msg, "hint": terr.Hint})
}

func NewHandler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/settings", func(w http.ResponseWriter, r *http.Request) {
		kit.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "settings": map[string]any{"ui_language": kit.ConfiguredLocale()}})
	})

	mux.HandleFunc("GET /tile/cells", func(w http.ResponseWriter, r *http.Request) {
		locale := kit.Locale(r)
		cfg := loadWeatherConfig()
		cells := make([]kit.Cell, len(cfg.Locations))
		nowUnix := time.Now().Unix()
		var wg sync.WaitGroup
		for i, loc := range cfg.Locations {
			wg.Add(1)
			go func(idx int, l map[string]any) {
				defer wg.Done()
				locID := mapStr(l, "id")
				title := clipRunes(nameOfMap(l), 16)
				cell := kit.Cell{
					ID: "weather." + locID, Title: title, Zone: "status", Order: 60 + idx,
					StaleAfter: 2700, Source: "weather:" + locID, Href: "/?tool=weather", UpdatedAt: nowUnix,
				}
				data, err := fetchWeatherData(l)
				if err != nil {
					msg := tr(locale, "err.fetch", nil)
					cell.Status = "warn"
					cell.Summary = clip80(msg)
					cell.SourceError = &kit.SourceError{Message: msg, Hint: tr(locale, "err.fetch_hint", nil)}
					cells[idx] = cell
					return
				}
				unit := cfg.Unit
				now := mapMap(data, "now")
				days := data["days"].([]map[string]any)
				today := map[string]any{}
				if len(days) > 0 {
					today = days[0]
				}
				dial, _ := buildDaylight(data, l, cfg, locale)
				summary := tr(locale, "cell.header", map[string]any{
					"text": wmoLabel(now["code"], locale), "hi": tempStr(today["hi"], unit), "lo": tempStr(today["lo"], unit),
				})
				detail := []kit.DetailItem{}
				end := minI(4, len(days))
				for j := 1; j < end; j++ {
					day := days[j]
					dt := mapStr(day, "date")
					shortDate := dt
					if len(dt) >= 5 {
						shortDate = dt[5:]
					}
					var pop any = "—"
					if day["pop"] != nil {
						pop = day["pop"]
					}
					detail = append(detail, kit.DetailItem{Text: tr(locale, "cell.detail.day", map[string]any{
						"date": shortDate, "text": wmoLabel(day["code"], locale),
						"hi": tempStr(day["hi"], unit), "lo": tempStr(day["lo"], unit), "pop": pop,
					})})
				}
				cell.Status = "ok"
				cell.Summary = clip80(summary)
				cell.Detail = detail
				cell.Blocks = []kit.Block{
					{Label: tr(locale, "cell.block.temp", nil), Value: tempStr(now["temp"], unit)},
					{Label: tr(locale, "cell.block.hi", nil), Value: tempStr(today["hi"], unit)},
					{Label: tr(locale, "cell.block.lo", nil), Value: tempStr(today["lo"], unit)},
				}
				cell.Embed = &kit.CellEmbed{HTML: heroHTML, Data: heroData(data, l, unit, dial, locale)}
				cells[idx] = cell
			}(i, loc)
		}
		wg.Wait()
		kit.WriteJSON(w, http.StatusOK, map[string]any{"cells": cells})
	})

	mux.HandleFunc("GET /api/weather/config", func(w http.ResponseWriter, r *http.Request) {
		kit.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "config": loadWeatherConfig(), "path": configPath()})
	})

	mux.HandleFunc("POST /api/weather/config", func(w http.ResponseWriter, r *http.Request) {
		locale := kit.Locale(r)
		var body map[string]any
		if !decodeJSONBody(w, r, &body) {
			return
		}
		cfg := loadWeatherConfig()
		if u, ok := body["unit"].(string); ok && (u == "c" || u == "f") {
			cfg.Unit = u
		}
		if rawLocs, exists := body["locations"]; exists {
			if s, ok := rawLocs.(string); ok {
				var parsed any
				if json.Unmarshal([]byte(s), &parsed) != nil {
					kit.WriteJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": tr(locale, "err.config", nil), "hint": tr(locale, "err.config_hint", nil)})
					return
				}
				rawLocs = parsed
			}
			if list, ok := rawLocs.([]any); ok {
				locs := []map[string]any{}
				for _, item := range list {
					im, ok := item.(map[string]any)
					if !ok {
						kit.WriteJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": tr(locale, "err.config", nil), "hint": tr(locale, "err.config_hint", nil)})
						return
					}
					lat, ok1 := toF(im["lat"])
					lon, ok2 := toF(im["lon"])
					if !ok1 || !ok2 {
						kit.WriteJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": tr(locale, "err.config", nil), "hint": tr(locale, "err.config_hint", nil)})
						return
					}
					name, _ := im["name"].(string)
					locID, _ := im["id"].(string)
					tz, _ := im["tz"].(string)
					loc, err := makeLocation(name, lat, lon, locID, tz)
					if err != nil {
						kit.WriteJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": tr(locale, "err.config", nil), "hint": tr(locale, "err.config_hint", nil)})
						return
					}
					locs = append(locs, loc)
				}
				cfg.Locations = locs
			}
		}
		if err := saveWeatherConfig(cfg); err != nil {
			kit.WriteJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		kit.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "config": loadWeatherConfig(), "path": configPath()})
	})

	mux.HandleFunc("GET /api/weather/search", func(w http.ResponseWriter, r *http.Request) {
		locale := kit.Locale(r)
		q := r.URL.Query().Get("q")
		res, terr := places(q, 8, locale)
		if terr != nil {
			writeToolErr(w, terr)
			return
		}
		kit.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "query": q, "results": res})
	})

	mux.HandleFunc("POST /api/weather/locations", func(w http.ResponseWriter, r *http.Request) {
		locale := kit.Locale(r)
		var body map[string]any
		if !decodeJSONBody(w, r, &body) {
			return
		}
		name := mapStr(body, "name")
		lat, okLat := toF(body["lat"])
		lon, okLon := toF(body["lon"])
		region, tz := "", ""
		if !okLat || !okLon {
			if name == "" {
				kit.WriteJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": tr(locale, "err.config", nil), "hint": tr(locale, "err.config_hint", nil)})
				return
			}
			found, terr := places(name, 1, locale)
			if terr != nil {
				writeToolErr(w, terr)
				return
			}
			if len(found) == 0 {
				kit.WriteJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": tr(locale, "search.none", map[string]any{"q": name}), "hint": tr(locale, "search.hint", nil)})
				return
			}
			lat, _ = toF(found[0]["lat"])
			lon, _ = toF(found[0]["lon"])
			region = mapStr(found[0], "region")
			tz = mapStr(found[0], "tz")
		}
		loc, err := makeLocation(name, lat, lon, "", tz)
		if err != nil {
			kit.WriteJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": tr(locale, "err.config", nil), "hint": tr(locale, "err.config_hint", nil)})
			return
		}
		cfg := addLocationTo(loadWeatherConfig(), loc)
		if saveErr := saveWeatherConfig(cfg); saveErr != nil {
			kit.WriteJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": saveErr.Error()})
			return
		}
		kit.WriteJSON(w, http.StatusOK, map[string]any{
			"ok": true, "location": loc, "region": region, "config": loadWeatherConfig(), "path": configPath(),
		})
	})

	mux.HandleFunc("DELETE /api/weather/locations", func(w http.ResponseWriter, r *http.Request) {
		locale := kit.Locale(r)
		locKey := r.URL.Query().Get("location")
		cfg, removed := dropLocationFrom(loadWeatherConfig(), locKey)
		if !removed {
			kit.WriteJSON(w, http.StatusBadRequest, map[string]any{
				"ok": false, "error": tr(locale, "err.unknown_location", map[string]any{"id": locKey}), "hint": tr(locale, "err.unknown_location_hint", nil),
			})
			return
		}
		_ = saveWeatherConfig(cfg)
		kit.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "removed": locKey, "config": loadWeatherConfig(), "path": configPath()})
	})

	mux.HandleFunc("POST /api/weather/companions", func(w http.ResponseWriter, r *http.Request) {
		locale := kit.Locale(r)
		var body map[string]any
		if !decodeJSONBody(w, r, &body) {
			return
		}
		name, label, tz := mapStr(body, "name"), mapStr(body, "label"), mapStr(body, "tz")
		lat, okLat := toF(body["lat"])
		lon, okLon := toF(body["lon"])
		if !okLat || !okLon {
			if name == "" {
				kit.WriteJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": tr(locale, "err.config", nil), "hint": tr(locale, "err.config_hint", nil)})
				return
			}
			found, terr := places(name, 1, locale)
			if terr != nil {
				writeToolErr(w, terr)
				return
			}
			if len(found) == 0 {
				kit.WriteJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": tr(locale, "search.none", map[string]any{"q": name}), "hint": tr(locale, "search.hint", nil)})
				return
			}
			lat, _ = toF(found[0]["lat"])
			lon, _ = toF(found[0]["lon"])
			if tz == "" {
				tz = mapStr(found[0], "tz")
			}
		}
		lb := label
		if lb == "" {
			lb = name
		}
		comp, err := makeCompanion(name, lat, lon, lb, tz, "")
		if err != nil {
			kit.WriteJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": tr(locale, "err.config", nil), "hint": tr(locale, "err.config_hint", nil)})
			return
		}
		cfg := addCompanionTo(loadWeatherConfig(), comp)
		_ = saveWeatherConfig(cfg)
		kit.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "companion": comp, "config": loadWeatherConfig(), "path": configPath()})
	})

	mux.HandleFunc("DELETE /api/weather/companions", func(w http.ResponseWriter, r *http.Request) {
		locale := kit.Locale(r)
		compKey := r.URL.Query().Get("companion")
		cfg, removed := dropCompanionFrom(loadWeatherConfig(), compKey)
		if !removed {
			kit.WriteJSON(w, http.StatusBadRequest, map[string]any{
				"ok": false, "error": tr(locale, "err.unknown_companion", map[string]any{"id": compKey}), "hint": tr(locale, "err.config_hint", nil),
			})
			return
		}
		_ = saveWeatherConfig(cfg)
		kit.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "removed": compKey, "config": loadWeatherConfig(), "path": configPath()})
	})

	mux.HandleFunc("GET /api/weather", func(w http.ResponseWriter, r *http.Request) {
		locale := kit.Locale(r)
		loc, terr := pickLocation(r.URL.Query().Get("location"), locale)
		if terr != nil {
			writeToolErr(w, terr)
			return
		}
		data, err := fetchWeatherData(loc)
		if err != nil {
			writeToolErr(w, &toolError{Msg: tr(locale, "err.fetch", nil), Hint: tr(locale, "err.fetch_hint", nil)})
			return
		}
		cfg := loadWeatherConfig()
		unit := cfg.Unit
		dial, companions := buildDaylight(data, loc, cfg, locale)

		days := data["days"].([]map[string]any)
		for _, day := range days {
			day["text"] = wmoLabel(day["code"], locale)
			day["icon"] = wmoEmoji(day["code"])
			day["hi"] = shownInt(day["hi"], unit)
			day["lo"] = shownInt(day["lo"], unit)
		}
		hours := data["hours"].([]map[string]any)
		for _, hr := range hours {
			hr["icon"] = wmoEmoji(hr["code"])
			hr["temp"] = shownInt(hr["temp"], unit)
		}
		now := mapMap(data, "now")
		now["temp"] = shownInt(now["temp"], unit)
		now["apparent"] = shownInt(now["apparent"], unit)
		now["text"] = wmoLabel(now["code"], locale)
		now["icon"] = wmoEmoji(now["code"])
		data["unit"] = unitLabel(unit)
		data["daylight"] = dial
		data["companions"] = companions
		data["ok"] = true
		kit.WriteJSON(w, http.StatusOK, data)
	})

	return mux
}

func main() {
	if err := kit.Run("weather", NewHandler()); err != nil {
		log.Fatal(err)
	}
}
