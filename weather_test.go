package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDaylightMatchesPythonReference(t *testing.T) {
	// Reference computed by legacy weather_astro.py at 2026-12-30T04:00:00Z (12:00 Asia/Shanghai).
	dt := time.Date(2026, 12, 30, 4, 0, 0, 0, time.UTC)
	dial := daylightSnapshot(23.1167, 113.25, "Asia/Shanghai", 28800,
		map[string]any{"code": 2.0, "temp": 18.2, "wind": 3.1},
		map[string]any{"sunrise": "2026-12-30T07:07", "sunset": "2026-12-30T17:51", "pop": 2}, dt)

	sun := dial["sun"].(map[string]any)
	if sun["altitude"] != 43.17 || sun["azimuth"] != 170.7 || sun["phase"] != "daylight" || sun["noon"] != "12:30" || sun["peak_altitude"] != 43.7 {
		t.Fatalf("sun mismatch vs Python: %+v", sun)
	}
	bands := dial["bands"].(map[string]any)
	expectBands := map[string]string{
		"astro_dawn": "06:15", "blue_am_start": "06:43", "sunrise": "07:07", "golden_am_end": "07:41",
		"golden_pm_start": "17:18", "sunset": "17:51", "blue_pm_end": "18:16", "astro_dusk": "18:44",
	}
	for k, want := range expectBands {
		if bands[k] != want {
			t.Fatalf("band %s: got %v want %s", k, bands[k], want)
		}
	}
	dl := dial["daylight"].(map[string]any)
	if dl["total_min"] != 644 || dl["elapsed_min"] != 293 || dl["remaining_min"] != 351 || dl["next_event"] != "sunset" {
		t.Fatalf("daylight totals mismatch: %+v", dl)
	}
	moon := dial["moon"].(map[string]any)
	if moon["phase_key"] != "moon.waning_gibbous" || moon["illumination"] != 65 {
		t.Fatalf("moon mismatch: %+v", moon)
	}
	curve := dial["curve"].([]map[string]any)
	if len(curve) != 49 || curve[0]["alt"] != -83.31 {
		t.Fatalf("curve mismatch: len=%d first=%+v", len(curve), curve[0])
	}
}

func TestWeatherAPIAndTilesOffline(t *testing.T) {
	t.Setenv("IHUB_CONFIG_DIR", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/geo" {
			fmt.Fprint(w, `{"results":[{"name":"广州","admin1":"广东","country":"中国","latitude":23.1167,"longitude":113.25,"timezone":"Asia/Shanghai"}]}`)
			return
		}
		fmt.Fprint(w, `{
		  "timezone":"Asia/Shanghai","utc_offset_seconds":28800,
		  "current":{"time":"2026-12-30T12:00","temperature_2m":18.4,"apparent_temperature":19.2,"relative_humidity_2m":78,"weather_code":2,"wind_speed_10m":3.1},
		  "hourly":{"time":["2026-12-30T11:00","2026-12-30T12:00","2026-12-30T13:00"],"temperature_2m":[17,18,19],"precipitation_probability":[0,0,5],"weather_code":[1,2,2]},
		  "daily":{"time":["2026-12-30","2026-12-31","2027-01-01","2027-01-02"],"weather_code":[51,3,3,3],"temperature_2m_max":[20.2,23,16,17],"temperature_2m_min":[13.4,16,13,11],"precipitation_probability_max":[2,64,0,4],"sunrise":["2026-12-30T07:07"],"sunset":["2026-12-30T17:51"]}
		}`)
	}))
	defer srv.Close()
	origAPI, origGEO := weatherAPI, geoAPI
	weatherAPI, geoAPI = srv.URL+"/forecast", srv.URL+"/geo"
	defer func() { weatherAPI, geoAPI = origAPI, origGEO }()

	loc, err := makeLocation("广州", 23.1167, 113.25, "", "Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	_ = saveWeatherConfig(weatherConfig{Unit: "c", Locations: []map[string]any{loc}, Companions: []map[string]any{}})

	mux := NewHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/weather?locale=zh-CN", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("weather endpoint failed: %d %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["ok"] != true || resp["unit"] != "°C" {
		t.Fatalf("unexpected forecast top: %+v", resp)
	}

	rec2 := httptest.NewRecorder()
	r2 := httptest.NewRequest(http.MethodGet, "/tile/cells", nil)
	r2.Header.Set("X-IHub-Locale", "zh-CN")
	mux.ServeHTTP(rec2, r2)
	var tiles struct {
		Cells []map[string]any `json:"cells"`
	}
	_ = json.Unmarshal(rec2.Body.Bytes(), &tiles)
	if len(tiles.Cells) != 1 {
		t.Fatalf("expected 1 tile, got %d: %s", len(tiles.Cells), rec2.Body.String())
	}
	c := tiles.Cells[0]
	if c["id"] == "" || c["embed"] == nil || c["status"] != "ok" {
		t.Fatalf("unexpected tile shape: %+v", c)
	}
}
