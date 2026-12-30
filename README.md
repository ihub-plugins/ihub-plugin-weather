# Weather plugin for ihub (Go)

Standalone pure-Go external plugin for ihub: live weather, hourly & 7-day forecast, daylight and
golden-hour dial, moon phase, walk advice and cross-timezone companion pins (Open-Meteo, no API key).

独立的纯 Go 外部插件（标准库零第三方依赖），通过标准插件协议与 ihub 宿主通信，不内嵌进宿主二进制。

## Build, test, install

```bash
make test       # offline astronomy parity tests + local httptest Open-Meteo mock
make build      # bundle in dist/weather/ (binary + manifest.json + panel/)
make install    # installs to ~/.ihub/plugins/weather via ihub plugin install
```

## Endpoints

- `GET /api/weather?location=` — current weather, 24h hourly, 7-day forecast and daylight/moon dial
- `GET /api/weather/config` / `POST /api/weather/config` — unit (`c`/`f`), locations
- `GET /api/weather/search?q=` — place search (Open-Meteo geocoding with secondary language fallback)
- `POST /api/weather/locations` / `DELETE /api/weather/locations?location=`
- `POST /api/weather/companions` / `DELETE /api/weather/companions?companion=` — max 2 companion pins

Wall tiles: one `weather.<location-id>` card per configured location with a live HTML embed card.
Config file: `~/.ihub/weather.json` (unchanged from the legacy plugin).

## License

MIT.
