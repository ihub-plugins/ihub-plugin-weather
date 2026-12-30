package main

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	kit "ihub-plugin-weather/kit"
)

const maxCompanions = 2

type weatherConfig struct {
	Unit       string           `json:"unit"`
	Locations  []map[string]any `json:"locations"`
	Companions []map[string]any `json:"companions"`
}

func configPath() string {
	return pluginDataPath("weather.json")
}

func pyRound(v float64) int { return int(math.RoundToEven(v)) }

func roundDigits(v float64, n int) float64 {
	p := math.Pow10(n)
	return math.RoundToEven(v*p) / p
}

func toF(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	default:
		return 0, false
	}
}

var slugRe = regexp.MustCompile(`[^a-z0-9-]+`)

func slugWeather(text, fallback string) string {
	raw := strings.TrimSpace(text)
	if fallback == "" {
		fallback = "x"
	}
	ascii := strings.Trim(slugRe.ReplaceAllString(strings.ToLower(raw), "-"), "-")
	if ascii != "" {
		return ascii
	}
	sum := sha1.Sum([]byte(raw))
	return fallback + "-" + hex.EncodeToString(sum[:])[:6]
}

func makeLocation(name string, lat, lon float64, locID, tz string) (map[string]any, error) {
	if lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return nil, errors.New("coordinates out of range")
	}
	clean := strings.TrimSpace(name)
	if clean == "" {
		clean = fmt.Sprintf("%.2f,%.2f", lat, lon)
	}
	id := locID
	if id == "" {
		id = clean
	}
	if r := []rune(clean); len(r) > 40 {
		clean = string(r[:40])
	}
	slugID := slugWeather(id, "x")
	if len(slugID) > 32 {
		slugID = slugID[:32]
	}
	out := map[string]any{
		"id": slugID, "name": clean, "lat": roundDigits(lat, 4), "lon": roundDigits(lon, 4),
	}
	if ctz := strings.TrimSpace(tz); ctz != "" {
		r := []rune(ctz)
		if len(r) > 64 {
			ctz = string(r[:64])
		}
		out["tz"] = ctz
	}
	return out, nil
}

func clipRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

func makeCompanion(name string, lat, lon float64, label, tz, compID string) (map[string]any, error) {
	base, err := makeLocation(name, lat, lon, compID, tz)
	if err != nil {
		return nil, err
	}
	baseName := nameOfMap(base)
	cleanLabel := clipRunes(strings.TrimSpace(label), 24)
	if cleanLabel == "" {
		cleanLabel = clipRunes(baseName, 24)
	}
	cid := compID
	if cid == "" {
		cid = cleanLabel + "-" + baseName
	}
	sid := clipRunes(slugWeather(cid, "x"), 32)
	tzStr, _ := base["tz"].(string)
	return map[string]any{
		"id": sid, "label": cleanLabel, "name": baseName, "lat": base["lat"], "lon": base["lon"], "tz": tzStr,
	}, nil
}

func nameOfMap(m map[string]any) string {
	s, _ := m["name"].(string)
	return s
}

func defaultWeatherConfig() weatherConfig {
	return weatherConfig{Unit: "c", Locations: []map[string]any{}, Companions: []map[string]any{}}
}

func loadWeatherConfig() weatherConfig {
	cfg := defaultWeatherConfig()
	raw, err := os.ReadFile(configPath())
	if err != nil {
		return cfg
	}
	var doc struct {
		Unit       string           `json:"unit"`
		Locations  []map[string]any `json:"locations"`
		Companions []map[string]any `json:"companions"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return cfg
	}
	if doc.Unit == "c" || doc.Unit == "f" {
		cfg.Unit = doc.Unit
	}
	for _, item := range doc.Locations {
		if item == nil {
			continue
		}
		lat, ok1 := toF(item["lat"])
		lon, ok2 := toF(item["lon"])
		if !ok1 || !ok2 {
			continue
		}
		tz, _ := item["tz"].(string)
		locID, _ := item["id"].(string)
		loc, err := makeLocation(nameOfMap(item), lat, lon, locID, tz)
		if err == nil {
			cfg.Locations = append(cfg.Locations, loc)
		}
	}
	for i, item := range doc.Companions {
		if i >= maxCompanions || item == nil {
			continue
		}
		lat, ok1 := toF(item["lat"])
		lon, ok2 := toF(item["lon"])
		if !ok1 || !ok2 {
			continue
		}
		tz, _ := item["tz"].(string)
		label, _ := item["label"].(string)
		cid, _ := item["id"].(string)
		comp, err := makeCompanion(nameOfMap(item), lat, lon, label, tz, cid)
		if err == nil {
			cfg.Companions = append(cfg.Companions, comp)
		}
	}
	return cfg
}

func saveWeatherConfig(cfg weatherConfig) error {
	if cfg.Locations == nil {
		cfg.Locations = []map[string]any{}
	}
	if cfg.Companions == nil {
		cfg.Companions = []map[string]any{}
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return kit.WriteFileAtomic(configPath(), append(raw, '\n'), 0o644)
}

func unitLabel(unit string) string {
	if unit == "f" {
		return "°F"
	}
	return "°C"
}

func tempNumber(v any, unit string) (float64, bool) {
	f, ok := toF(v)
	if !ok {
		return 0, false
	}
	if unit == "f" {
		return f*9/5 + 32, true
	}
	return f, true
}

func tempStr(v any, unit string) string {
	n, ok := tempNumber(v, unit)
	if !ok {
		return "—"
	}
	return strconvItoa(pyRound(n)) + unitLabel(unit)
}

func strconvItoa(i int) string {
	return strconv.Itoa(i)
}

func pluginDataPath(fileName string) string {
	dir := strings.TrimSpace(os.Getenv("IHUB_DATA_DIR"))
	if dir == "" {
		dir = filepath.Join(kit.ConfigRoot(), "data", "weather")
	}
	target := filepath.Join(dir, fileName)
	if _, err := os.Stat(target); os.IsNotExist(err) {
		legacy := filepath.Join(kit.ConfigRoot(), fileName)
		if fi, lerr := os.Stat(legacy); lerr == nil && !fi.IsDir() {
			if os.MkdirAll(filepath.Dir(target), 0o755) == nil {
				_ = os.Rename(legacy, target)
			}
		}
	}
	return target
}
