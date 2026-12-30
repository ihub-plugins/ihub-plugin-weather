package main

import (
	"math"
	"time"
)

const (
	degRad = math.Pi / 180.0
	radDeg = 180.0 / math.Pi
)

var (
	synodicDays    = 29.53058867
	newMoonEpochUN = time.Date(2000, 1, 6, 18, 14, 0, 0, time.UTC).Unix()
)

func tzFromMeta(tzName string, utcOffsetSec any, lon float64) *time.Location {
	if tzName != "" {
		if loc, err := time.LoadLocation(tzName); err == nil {
			return loc
		}
	}
	if sec, ok := toF(utcOffsetSec); ok {
		return time.FixedZone("UTC", int(sec))
	}
	h := pyRound(lon / 15.0)
	if h < -12 {
		h = -12
	}
	if h > 14 {
		h = 14
	}
	return time.FixedZone("EST", h*3600)
}

func solarPosition(lat, lon float64, dtUTC time.Time) (float64, float64) {
	dtUTC = dtUTC.UTC()
	jd := float64(dtUTC.Unix())/86400.0 + 2440587.5
	t := (jd - 2451545.0) / 36525.0

	l0 := math.Mod(280.46646+t*(36000.76983+0.0003032*t), 360.0)
	if l0 < 0 {
		l0 += 360.0
	}
	m := 357.52911 + t*(35999.05029-0.0001537*t)
	mRad := m * degRad

	e := 0.016708634 - t*(0.000042037+0.0000001267*t)
	c := (1.914602-t*(0.004817+0.000014*t))*math.Sin(mRad) +
		(0.019993-0.000101*t)*math.Sin(2.0*mRad) +
		0.000289*math.Sin(3.0*mRad)
	trueLong := l0 + c
	omega := 125.04 - 1934.136*t
	appLong := trueLong - 0.00569 - 0.00478*math.Sin(omega*degRad)

	eps0 := 23.0 + (26.0+(21.448-t*(46.815+t*(0.00059-0.001813*t)))/60.0)/60.0
	eps := eps0 + 0.00256*math.Cos(omega*degRad)

	sinDec := math.Sin(eps*degRad) * math.Sin(appLong*degRad)
	dec := math.Asin(math.Max(-1.0, math.Min(1.0, sinDec)))

	y := math.Pow(math.Tan((eps*degRad)/2.0), 2)
	l0Rad := l0 * degRad
	eqTime := 4.0 * radDeg * (y*math.Sin(2.0*l0Rad) -
		2.0*e*math.Sin(mRad) +
		4.0*e*y*math.Sin(mRad)*math.Cos(2.0*l0Rad) -
		0.5*y*y*math.Sin(4.0*l0Rad) -
		1.25*e*e*math.Sin(2.0*mRad))

	utcMinutes := float64(dtUTC.Hour())*60.0 + float64(dtUTC.Minute()) + float64(dtUTC.Second())/60.0
	trueSolarMin := math.Mod(utcMinutes+eqTime+4.0*lon, 1440.0)
	if trueSolarMin < 0 {
		trueSolarMin += 1440.0
	}
	haDeg := trueSolarMin/4.0 - 180.0
	ha := haDeg * degRad
	latR := lat * degRad

	sinAlt := math.Sin(latR)*math.Sin(dec) + math.Cos(latR)*math.Cos(dec)*math.Cos(ha)
	alt := math.Asin(math.Max(-1.0, math.Min(1.0, sinAlt)))

	cosAlt := math.Cos(alt)
	azDeg := 180.0
	if math.Abs(cosAlt) >= 1e-9 {
		cosAz := (math.Sin(dec) - math.Sin(latR)*sinAlt) / (math.Cos(latR) * cosAlt)
		az := math.Acos(math.Max(-1.0, math.Min(1.0, cosAz))) * radDeg
		if haDeg > 0 {
			azDeg = 360.0 - az
		} else {
			azDeg = az
		}
	}
	return roundDigits(alt*radDeg, 2), roundDigits(math.Mod(azDeg, 360.0), 1)
}

func fmtMin(mPtr *float64) any {
	if mPtr == nil {
		return nil
	}
	m := pyRound(*mPtr) % 1440
	if m < 0 {
		m += 1440
	}
	return sprintfHHMM(m / 60, m%60)
}

func sprintfHHMM(h, m int) string {
	return fmtSprintf("%02d:%02d", h, m)
}

func round1Ptr(v *float64) any {
	if v == nil {
		return nil
	}
	return roundDigits(*v, 1)
}

func findCrossings(samples [][2]float64, threshold float64) (*float64, *float64) {
	var up, down *float64
	for i := 0; i < len(samples)-1; i++ {
		m0, a0 := samples[i][0], samples[i][1]
		m1, a1 := samples[i+1][0], samples[i+1][1]
		if a0 < threshold && threshold <= a1 && up == nil {
			frac := 0.0
			if a1 != a0 {
				frac = (threshold - a0) / (a1 - a0)
			}
			v := m0 + frac*(m1-m0)
			up = &v
		}
		if a0 >= threshold && threshold > a1 {
			frac := 0.0
			if a0 != a1 {
				frac = (a0 - threshold) / (a0 - a1)
			}
			v := m0 + frac*(m1-m0)
			down = &v
		}
	}
	return up, down
}

func parseHHMM(s string) *float64 {
	if s == "" || !containsT(s) {
		return nil
	}
	idx := indexByteT(s)
	hhmm := s[idx+1:]
	if len(hhmm) < 5 || hhmm[2] != ':' {
		return nil
	}
	h, m := 0, 0
	if _, err := sscanfInt(hhmm[:2], &h); err != nil {
		return nil
	}
	if _, err := sscanfInt(hhmm[3:5], &m); err != nil {
		return nil
	}
	v := float64(h*60 + m)
	return &v
}

func phaseFor(alt, nowMin, noonMin float64) string {
	isAM := nowMin <= noonMin
	if alt < -12.0 {
		return "night"
	}
	if alt < -6.0 {
		if isAM {
			return "twilight_am"
		}
		return "twilight_pm"
	}
	if alt < -0.833 {
		if isAM {
			return "blue_am"
		}
		return "blue_pm"
	}
	if alt < 6.0 {
		if isAM {
			return "golden_am"
		}
		return "golden_pm"
	}
	return "daylight"
}

func moonPhase(dtUTC time.Time) map[string]any {
	dtUTC = dtUTC.UTC()
	daysSince := float64(dtUTC.Unix()-newMoonEpochUN) / 86400.0
	age := math.Mod(daysSince, synodicDays)
	frac := age / synodicDays
	illum := pyRound((1.0 - math.Cos(2.0*math.Pi*frac)) * 50.0)

	key, icon := "", ""
	switch {
	case frac < 0.03 || frac >= 0.97:
		key, icon = "moon.new", "🌑"
	case frac < 0.22:
		key, icon = "moon.waxing_crescent", "🌒"
	case frac < 0.28:
		key, icon = "moon.first_quarter", "🌓"
	case frac < 0.47:
		key, icon = "moon.waxing_gibbous", "🌔"
	case frac < 0.53:
		key, icon = "moon.full", "🌕"
	case frac < 0.72:
		key, icon = "moon.waning_gibbous", "🌖"
	case frac < 0.78:
		key, icon = "moon.last_quarter", "🌗"
	default:
		key, icon = "moon.waning_crescent", "🌘"
	}
	return map[string]any{
		"age_days": roundDigits(age, 1), "fraction": roundDigits(frac, 4),
		"illumination": illum, "phase_key": key, "icon": icon,
	}
}

func walkAdvice(phase string, remainingMin int, weatherNow map[string]any, todayPop any) map[string]any {
	var code int = -1
	var tempC, wind float64
	var hasTemp, hasWind bool
	var todayPopInt int
	if weatherNow != nil {
		code = codeInt(weatherNow["code"])
		tempC, hasTemp = toF(weatherNow["temp"])
		wind, hasWind = toF(weatherNow["wind"])
	}
	if tp, ok := toF(todayPop); ok {
		todayPopInt = int(tp)
	}
	rainy := code >= 51 && weatherNow != nil && weatherNow["code"] != nil
	storm := code >= 80 && weatherNow != nil && weatherNow["code"] != nil
	heavyWind := hasWind && wind >= 35
	tooHot := hasTemp && tempC >= 35
	tooCold := hasTemp && tempC <= -4

	if storm || (rainy && todayPopInt >= 60) {
		return map[string]any{"level": "indoor", "score": 25, "reason_key": "walk.rain"}
	}
	if heavyWind {
		return map[string]any{"level": "indoor", "score": 35, "reason_key": "walk.wind"}
	}
	if tooHot {
		return map[string]any{"level": "caution", "score": 45, "reason_key": "walk.hot"}
	}
	if tooCold {
		return map[string]any{"level": "caution", "score": 45, "reason_key": "walk.cold"}
	}
	if phase == "golden_am" || phase == "golden_pm" {
		if rainy {
			return map[string]any{"level": "caution", "score": 55, "reason_key": "walk.drizzle"}
		}
		return map[string]any{"level": "golden", "score": 98, "reason_key": "walk.golden"}
	}
	if phase == "daylight" {
		if rainy {
			return map[string]any{"level": "caution", "score": 52, "reason_key": "walk.drizzle"}
		}
		if remainingMin > 0 && remainingMin <= 75 {
			return map[string]any{"level": "hurry", "score": 82, "reason_key": "walk.hurry"}
		}
		return map[string]any{"level": "ideal", "score": 92, "reason_key": "walk.ideal"}
	}
	if phase == "blue_am" || phase == "blue_pm" {
		return map[string]any{"level": "blue", "score": 76, "reason_key": "walk.blue"}
	}
	return map[string]any{"level": "night", "score": 40, "reason_key": "walk.night"}
}

func daylightSnapshot(lat, lon float64, tzName string, utcOffset any, weatherNow map[string]any, today map[string]any, nowUTC time.Time) map[string]any {
	dtUTC := nowUTC.UTC()
	tz := tzFromMeta(tzName, utcOffset, lon)
	localNow := dtUTC.In(tz)
	nowMin := float64(localNow.Hour())*60.0 + float64(localNow.Minute()) + float64(localNow.Second())/60.0
	midnightLocal := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, tz)

	samples := make([][2]float64, 0, 97)
	curve := []map[string]any{}
	peakAlt := -90.0
	noonMin := 720.0
	for m := 0; m <= 1440; m += 15 {
		tLocal := midnightLocal.Add(time.Duration(m) * time.Minute)
		alt, _ := solarPosition(lat, lon, tLocal.UTC())
		samples = append(samples, [2]float64{float64(m), alt})
		if m%30 == 0 {
			curve = append(curve, map[string]any{"m": m, "alt": alt})
		}
		if alt > peakAlt {
			peakAlt = alt
			noonMin = float64(m)
		}
	}

	altNow, azNow := solarPosition(lat, lon, dtUTC)
	astroDawn, astroDusk := findCrossings(samples, -12.0)
	blueAmStart, bluePmEnd := findCrossings(samples, -6.0)
	srCalc, ssCalc := findCrossings(samples, -0.833)
	goldAmEnd, goldPmStart := findCrossings(samples, 6.0)

	srAPI := parseHHMM(mapStr(today, "sunrise"))
	ssAPI := parseHHMM(mapStr(today, "sunset"))
	sunriseMin := srCalc
	if srAPI != nil {
		sunriseMin = srAPI
	}
	sunsetMin := ssCalc
	if ssAPI != nil {
		sunsetMin = ssAPI
	}

	var daylightTotal, remainingMin, elapsedMin, nextEventInMin int
	var progress float64
	var nextEvent string
	if sunriseMin != nil && sunsetMin != nil && *sunsetMin > *sunriseMin {
		daylightTotal = pyRound(*sunsetMin - *sunriseMin)
		switch {
		case nowMin < *sunriseMin:
			remainingMin = daylightTotal
			elapsedMin = 0
			progress = 0.0
			nextEvent = "sunrise"
			nextEventInMin = pyRound(*sunriseMin - nowMin)
		case nowMin <= *sunsetMin:
			remainingMin = maxI(0, pyRound(*sunsetMin-nowMin))
			elapsedMin = maxI(0, pyRound(nowMin-*sunriseMin))
			p := (nowMin - *sunriseMin) / (*sunsetMin - *sunriseMin)
			progress = roundDigits(math.Max(0.0, math.Min(1.0, p)), 4)
			nextEvent = "sunset"
			nextEventInMin = remainingMin
		default:
			remainingMin = 0
			elapsedMin = daylightTotal
			progress = 1.0
			nextEvent = "sunrise"
			nextEventInMin = pyRound((1440.0 - nowMin) + *sunriseMin)
		}
	} else {
		polarDay := peakAlt > -0.833
		if polarDay {
			daylightTotal = 1440
			remainingMin = pyRound(1440.0 - nowMin)
			elapsedMin = pyRound(nowMin)
			progress = roundDigits(nowMin/1440.0, 4)
			nextEvent = "noon"
		} else {
			daylightTotal = 0
			remainingMin = 0
			elapsedMin = 0
			progress = 0.0
			nextEvent = "dawn"
		}
		nextEventInMin = 0
	}

	phase := phaseFor(altNow, nowMin, noonMin)
	moon := moonPhase(dtUTC)
	walk := walkAdvice(phase, remainingMin, weatherNow, mapAnyVal(today, "pop"))
	_, offsetSec := localNow.Zone()

	return map[string]any{
		"local_time":         localNow.Format("15:04"),
		"local_date":         localNow.Format("2006-01-02"),
		"now_min":            roundDigits(nowMin, 1),
		"timezone":           tzName,
		"utc_offset_seconds": offsetSec,
		"sun": map[string]any{
			"altitude": altNow, "azimuth": azNow, "peak_altitude": roundDigits(peakAlt, 1),
			"noon_min": pyRound(noonMin), "noon": fmtMin(&noonMin), "phase": phase,
		},
		"bands": map[string]any{
			"astro_dawn": fmtMin(astroDawn), "astro_dawn_min": round1Ptr(astroDawn),
			"blue_am_start": fmtMin(blueAmStart), "blue_am_start_min": round1Ptr(blueAmStart),
			"sunrise": fmtMin(sunriseMin), "sunrise_min": round1Ptr(sunriseMin),
			"golden_am_end": fmtMin(goldAmEnd), "golden_am_end_min": round1Ptr(goldAmEnd),
			"golden_pm_start": fmtMin(goldPmStart), "golden_pm_start_min": round1Ptr(goldPmStart),
			"sunset": fmtMin(sunsetMin), "sunset_min": round1Ptr(sunsetMin),
			"blue_pm_end": fmtMin(bluePmEnd), "blue_pm_end_min": round1Ptr(bluePmEnd),
			"astro_dusk": fmtMin(astroDusk), "astro_dusk_min": round1Ptr(astroDusk),
		},
		"daylight": map[string]any{
			"total_min": daylightTotal, "elapsed_min": elapsedMin, "remaining_min": remainingMin,
			"progress": progress, "next_event": nextEvent, "next_event_in_min": nextEventInMin,
		},
		"moon":  moon,
		"walk":  walk,
		"curve": curve,
	}
}

func companionState(comp map[string]any, primaryOffsetSec int, nowUTC time.Time) map[string]any {
	dtUTC := nowUTC.UTC()
	tzName, _ := comp["tz"].(string)
	lon, _ := toF(comp["lon"])
	lat, _ := toF(comp["lat"])
	tz := tzFromMeta(tzName, comp["utc_offset"], lon)
	localNow := dtUTC.In(tz)
	nowMin := float64(localNow.Hour())*60.0 + float64(localNow.Minute()) + float64(localNow.Second())/60.0
	alt, az := solarPosition(lat, lon, dtUTC)
	phase := phaseFor(alt, nowMin, 720.0)
	_, offsetSec := localNow.Zone()
	diffHours := roundDigits(float64(offsetSec-primaryOffsetSec)/3600.0, 1)
	awake := nowMin >= 450 && nowMin <= 1380
	label := mapStr(comp, "label")
	if label == "" {
		label = nameOfMap(comp)
	}
	tzOut, _ := comp["tz"].(string)
	return map[string]any{
		"id": comp["id"], "label": label, "name": comp["name"], "lat": comp["lat"], "lon": comp["lon"],
		"tz": tzOut, "local_time": localNow.Format("15:04"), "now_min": roundDigits(nowMin, 1),
		"altitude": alt, "azimuth": az, "phase": phase, "diff_hours": diffHours, "awake": awake,
	}
}

func maxI(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func mapStr(m map[string]any, k string) string {
	if m == nil {
		return ""
	}
	s, _ := m[k].(string)
	return s
}

func mapAnyVal(m map[string]any, k string) any {
	if m == nil {
		return nil
	}
	return m[k]
}

func containsT(s string) bool { return indexByteT(s) >= 0 }
func indexByteT(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] == 'T' {
			return i
		}
	}
	return -1
}
