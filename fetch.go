package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var (
	weatherAPI = "https://api.open-meteo.com/v1/forecast"
	geoAPI     = "https://geocoding-api.open-meteo.com/v1/search"
)

func httpGetJSON(rawURL string, dst any) error {
	client := &http.Client{Timeout: 8 * time.Second}
	req, _ := http.NewRequest(http.MethodGet, rawURL, nil)
	req.Header.Set("User-Agent", "ihub-weather-go/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, dst)
}

func geocode(query string, count int, language string) ([]map[string]any, error) {
	text := strings.TrimSpace(query)
	if text == "" {
		return []map[string]any{}, nil
	}
	if count < 1 {
		count = 1
	}
	if count > 20 {
		count = 20
	}
	q := url.Values{}
	q.Set("name", text)
	q.Set("count", strconv.Itoa(count))
	q.Set("language", language)
	q.Set("format", "json")
	var doc struct {
		Results []map[string]any `json:"results"`
	}
	if err := httpGetJSON(geoAPI+"?"+q.Encode(), &doc); err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, item := range doc.Results {
		lat, ok1 := toF(item["latitude"])
		lon, ok2 := toF(item["longitude"])
		name, _ := item["name"].(string)
		if !ok1 || !ok2 || name == "" {
			continue
		}
		parts := []string{}
		if a, _ := item["admin1"].(string); a != "" {
			parts = append(parts, a)
		}
		if c, _ := item["country"].(string); c != "" {
			parts = append(parts, c)
		}
		tz, _ := item["timezone"].(string)
		out = append(out, map[string]any{
			"name": clipRunes(name, 40), "region": clipRunes(strings.Join(parts, ", "), 60),
			"lat": roundDigits(lat, 4), "lon": roundDigits(lon, 4), "tz": clipRunes(tz, 64),
		})
	}
	return out, nil
}

func atIdx(arr []any, i int) any {
	if arr == nil || i < 0 || i >= len(arr) {
		return nil
	}
	return arr[i]
}

func arrOf(m map[string]any, k string) []any {
	a, _ := m[k].([]any)
	return a
}

func fetchWeatherData(loc map[string]any) (map[string]any, error) {
	q := url.Values{}
	q.Set("latitude", strconv.FormatFloat(loc["lat"].(float64), 'f', -1, 64))
	q.Set("longitude", strconv.FormatFloat(loc["lon"].(float64), 'f', -1, 64))
	q.Set("current", "temperature_2m,apparent_temperature,relative_humidity_2m,weather_code,wind_speed_10m")
	q.Set("hourly", "temperature_2m,precipitation_probability,weather_code")
	q.Set("daily", "weather_code,temperature_2m_max,temperature_2m_min,precipitation_probability_max,sunrise,sunset")
	q.Set("timezone", "auto")
	q.Set("forecast_days", "7")

	var data map[string]any
	if err := httpGetJSON(weatherAPI+"?"+q.Encode(), &data); err != nil {
		return nil, err
	}
	cur, _ := data["current"].(map[string]any)
	if cur == nil {
		cur = map[string]any{}
	}
	hourly, _ := data["hourly"].(map[string]any)
	if hourly == nil {
		hourly = map[string]any{}
	}
	now := mapStr(cur, "time")
	times := arrOf(hourly, "time")
	start := 0
	prefix := ""
	if len(now) >= 13 {
		prefix = now[:13] + ":00"
	}
	for i, tv := range times {
		if s, _ := tv.(string); s >= prefix {
			start = i
			break
		}
	}
	temps := arrOf(hourly, "temperature_2m")
	pops := arrOf(hourly, "precipitation_probability")
	codes := arrOf(hourly, "weather_code")
	hours := []map[string]any{}
	end := minI(start+24, len(times))
	for i := start; i < end; i++ {
		hours = append(hours, map[string]any{
			"t":    times[i],
			"temp": atIdx(temps, i),
			"pop":  atIdx(pops, i),
			"code": atIdx(codes, i),
		})
	}

	d, _ := data["daily"].(map[string]any)
	if d == nil {
		d = map[string]any{}
	}
	dTimes := arrOf(d, "time")
	dCodes, dHi, dLo, dPop, dSr, dSs := arrOf(d, "weather_code"), arrOf(d, "temperature_2m_max"), arrOf(d, "temperature_2m_min"), arrOf(d, "precipitation_probability_max"), arrOf(d, "sunrise"), arrOf(d, "sunset")
	days := []map[string]any{}
	for i, dv := range dTimes {
		days = append(days, map[string]any{
			"date":    fmt.Sprint(dv),
			"code":    atIdx(dCodes, i),
			"hi":      atIdx(dHi, i),
			"lo":      atIdx(dLo, i),
			"pop":     atIdx(dPop, i),
			"sunrise": atIdx(dSr, i),
			"sunset":  atIdx(dSs, i),
		})
	}
	var tz any = ""
	if s, ok := data["timezone"].(string); ok {
		tz = s
	}
	return map[string]any{
		"location":           loc,
		"timezone":           tz,
		"utc_offset_seconds": data["utc_offset_seconds"],
		"now": map[string]any{
			"time": now, "temp": cur["temperature_2m"], "apparent": cur["apparent_temperature"],
			"humidity": cur["relative_humidity_2m"], "wind": cur["wind_speed_10m"], "code": cur["weather_code"],
		},
		"hours": hours,
		"days":  days,
	}, nil
}

func minI(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func buildDaylight(data map[string]any, loc map[string]any, cfg weatherConfig, locale string) (map[string]any, []map[string]any) {
	today := map[string]any{}
	if days, ok := data["days"].([]map[string]any); ok && len(days) > 0 {
		today = days[0]
	}
	tzName := mapStr(data, "timezone")
	lat, _ := toF(loc["lat"])
	lon, _ := toF(loc["lon"])
	dial := daylightSnapshot(lat, lon, tzName, data["utc_offset_seconds"], mapMap(data, "now"), today, time.Now().UTC())
	sun := dial["sun"].(map[string]any)
	sun["phase_text"] = phaseText(mapStr(sun, "phase"), locale)
	moon := dial["moon"].(map[string]any)
	moon["phase_text"] = moonPhaseText(mapStr(moon, "phase_key"), locale)
	walk := dial["walk"].(map[string]any)
	walk["text"] = walkText(mapStr(walk, "reason_key"), locale)

	primaryOffset := 0
	if off, ok := toF(dial["utc_offset_seconds"]); ok {
		primaryOffset = int(off)
	}
	companions := []map[string]any{}
	maxN := minI(len(cfg.Companions), maxCompanions)
	for i := 0; i < maxN; i++ {
		st := companionState(cfg.Companions[i], primaryOffset, time.Now().UTC())
		st["phase_text"] = phaseText(mapStr(st, "phase"), locale)
		companions = append(companions, st)
	}
	return dial, companions
}

func mapMap(m map[string]any, k string) map[string]any {
	v, _ := m[k].(map[string]any)
	return v
}

func shownInt(v any, unit string) any {
	n, ok := tempNumber(v, unit)
	if !ok {
		return nil
	}
	return pyRound(n)
}

func fmtSprintf(format string, a ...any) string { return fmt.Sprintf(format, a...) }
func sscanfInt(s string, dst *int) (int, error) {
	v, err := strconv.Atoi(s)
	if err == nil {
		*dst = v
	}
	return v, err
}
