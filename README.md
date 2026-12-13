# Live Weather (techo5-weather)

**Live Weather** is an animated weather page for [TECHO5](https://github.com/HuskerMinion/techo5). Across the top, a sky
that moves with the weather: clouds drifting, the sun's rays turning, the moon with twinkling stars at
night, and rain, snow, fog, wind and lightning. Under it, the temperature (big), the conditions, what
it feels like, humidity, wind, pressure and UV, and a five-day forecast with an icon for each day. Tap **Hours** above the forecast for the next
ten hours, two hours to a card.

| Sunny | Clear night | Rain |
| --- | --- | --- |
| ![Sunny](docs/clear_day.gif) | ![Clear night](docs/clear_night.gif) | ![Rain](docs/rain_day.gif) |
| **Snow** | **Thunderstorm** | **Windy** |
| ![Snow](docs/snow_day.gif) | ![Thunderstorm](docs/storm_day_lightning-rainy.gif) | ![Windy](docs/windy_day.gif) |

Each sky is a photo of the English countryside for that weather, by day and by night, made with
[Higgsfield](https://higgsfield.ai) (Nano Banana 2.1) and built into the add-on. The add-on lays the
motion over it as it plays: the light shifting as clouds move, rain falling in three depths, snow,
drifting mist, the sun's glare, the stars twinkling, and lightning flashing the whole sky. The words
and the forecast cards are drawn by the device itself, in your screen's own theme and font.

## Setting it up

### 1. Your weather entity

The add-on reads `weather.forecast_home`, the entity Home Assistant's default **Met.no** integration
makes for your home, directly. If yours has another name (OpenWeatherMap, Pirate Weather, a second
Met.no home…), the helpers below carry the weather for it instead: you name your entity once, in the
automation, and nothing needs renaming. (TECHO5 lets an add-on read only the entities fixed in its
`addon.json`, so this cannot be a setting on the device.)

### 2. The helpers

Home Assistant gives the forecast only in answer to an action, which an add-on cannot read, so a
small automation keeps the next five days, the next ten hours and the weather now in three text
helpers:

1. **Settings → Devices & services → Helpers → Create helper → Text**, three times, each with maximum
   length 255:
   - `TECHO5 weather forecast` (its entity: `input_text.techo5_weather_forecast`)
   - `TECHO5 weather now` (its entity: `input_text.techo5_weather_now`)
   - `TECHO5 weather hourly` (its entity: `input_text.techo5_weather_hourly`)
2. **Settings → Automations → Create automation → Edit in YAML**, and paste this. If your weather
   entity is not `weather.forecast_home`, change it in the two places marked.

```yaml
alias: TECHO5 weather
description: Keeps the techo5-weather add-on's three helpers filled.
mode: single
variables:
  weather: weather.forecast_home # ← your weather entity
triggers:
  - trigger: homeassistant
    event: start
  - trigger: time_pattern
    minutes: /30
  - trigger: state
    entity_id: weather.forecast_home # ← your weather entity
actions:
  - action: weather.get_forecasts
    target:
      entity_id: "{{ weather }}"
    data:
      type: daily
    response_variable: r
  - action: input_text.set_value
    target:
      entity_id: input_text.techo5_weather_forecast
    data:
      value: >-
        {% set ns = namespace(out=[]) %}{% for d in r[weather].forecast[:5] %}{% set ns.out = ns.out + [ (as_datetime(d.datetime) | as_local).strftime('%a') ~ ',' ~ d.condition ~ ',' ~ (d.temperature | round(0) | int) ~ ',' ~ ((d.templow if d.templow is defined else d.temperature) | round(0) | int) ] %}{% endfor %}{{ ns.out | join('|') }}
  - action: weather.get_forecasts
    target:
      entity_id: "{{ weather }}"
    data:
      type: hourly
    response_variable: h
  - action: input_text.set_value
    target:
      entity_id: input_text.techo5_weather_hourly
    data:
      value: >-
        {% set rise = as_datetime(state_attr('sun.sun', 'next_rising')) %}{% set sets = as_datetime(state_attr('sun.sun', 'next_setting')) %}{% set ns = namespace(out=[]) %}{% for d in h[weather].forecast[1:11:2] %}{% set t = as_datetime(d.datetime) %}{% set night = (t >= sets and t < rise) if sets < rise else (t < rise or t >= sets) %}{% set c = d.condition ~ ('-night' if night and d.condition == 'partlycloudy' else '') %}{% set p = (d.precipitation_probability | round(0) | int ~ '%') if d.precipitation_probability is defined and d.precipitation_probability is not none else ((d.precipitation | round(1) ~ 'mm') if (d.precipitation | default(0) | float(0)) > 0 else '') %}{% set ns.out = ns.out + [ (t | as_local).strftime('%H:%M') ~ ',' ~ c ~ ',' ~ (d.temperature | round(0) | int) ~ ',' ~ p ] %}{% endfor %}{{ ns.out | join('|') }}
  - action: input_text.set_value
    target:
      entity_id: input_text.techo5_weather_now
    data:
      value: >-
        {{ states(weather) }}{% for a in ['temperature','humidity','wind_speed','wind_bearing','pressure','uv_index','temperature_unit','wind_speed_unit','pressure_unit'] %}|{{ state_attr(weather, a) if state_attr(weather, a) is not none else '' }}{% endfor %}
```

Run it once (⋮ → Run). The helpers then read like `Fri,cloudy,10,9|Sat,rainy,10,8|…`,
`06:00,cloudy,8,|08:00,rainy,9,40%|…` (every other hour for ten hours, with the chance of rain, or
the rain in mm, where your weather gives one) and `cloudy|9.8|98|11.5|140.4|1034.3|0|°C|km/h|hPa`.
With `weather.forecast_home` the add-on doesn't need the "now" helper. Without the hourly helper there
are no tabs, just the five days; without the forecast helper the page still works, just without that row.

If your weather integration gives no hourly forecast, leave the two hourly actions out.

**Updating from 0.1.x:** add the hourly helper and the two hourly actions, and reinstall from the setup
page when it asks, since 0.2.0 reads the one more entity.

### 3. Install it

Install **Live Weather** from the **Add-ons** card on your device's setup page (**System** tab). When
it asks, allow it to read the entities above. Open the page from the device's Add-ons tab.

### 4. Open it from a dashboard (optional)

The add-on has one command, `open`. From a TECHO5 dashboard tile, have the tap perform:

```yaml
tap_action:
  action: perform-action
  perform_action: esphome.<device>_addon_command
  data:
    addon: techo5-weather
    command: open
    args: ""
```

The device lets an add-on bring its page up only just after someone asks for it, as this tap does.

### 5. Use it as the device's weather page (optional, TECHO5 with stand-in pages)

On a TECHO5 that has stand-in pages, Live Weather can replace the device's own forecast page. On the
setup page's **Screen** tab (or in Home Assistant, `select.<device>_weather_page`), set **Weather page**
to **Live Weather (Add-on)**. Then a weather question, and a tap on the weather on the clock, bring
this page up. A question's page goes after 30 seconds untouched, as the forecast page does. Asked for
the rain map, the add-on stays out of the way and the device shows its own radar. If the add-on is
not running, the device's forecast page comes up instead.

## What it does on the device

It uses four capabilities of TECHO5's [add-on API](https://github.com/HuskerMinion/techo5/blob/main/docs/addon-api.md):
`screen` (its page), `screen.standin` (its page in place of the device's forecast page, only if you
choose it), `ha.read` (the entities listed in `addon.json`, as they change) and `commands`
(`open`). The Days and Hours tabs are chips on the page; a tap on one just redraws the row.

- **Reads only the weather.** `weather.forecast_home` (its state and nine attributes), `sun.sun` (day or
  night) and the three helpers. It cannot see any other entity, and it never asks Home Assistant to do anything.
- **No network.** It opens no ports and connects to nothing but the device's own add-on socket.
- **Writes nothing.** No files, no state folder use; it logs a line now and then to stderr.
- **Downloads nothing.** The 20 sky photos are inside the program (about 45 KB each). The add-on makes
  six frames of 640 × 160 for the weather now and puts them again only when the weather changes: about
  2.6 MB (with the icons) of the 8 MB the device allows an add-on's images (counted by their pixels), and, drawn at the size of
  an Echo Show 8's banner, within the 12 MB of pictures the screen keeps. While the page is in view it names
  the next frame 3 or 6 times a second (a storm flashes about once every 3 seconds); when it is not, it
  sends nothing.

## Building

Needs Go 1.27 or later.

```sh
go test ./...       # every frame and icon is an image the device takes, and they fit its budget
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -ldflags "-s -w" -o techo5-weather-arm .
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o techo5-weather-arm64 .
go run . -preview preview   # animated GIFs of each look, and the icons, in preview/
```

On Windows, `build.ps1` does all of it.

On Linux, `scripts/fake-device-check.sh` runs the add-on against TECHO5's own fake device, built from
the TECHO5 commit `go.mod` pins, types in Home Assistant's side, and draws the page as a Show 5 does
for each kind of weather into `fake-device/`. CI runs it on every push and keeps the pictures.

`skies/` holds the photos as the add-on builds them in, at twice the banner's size. To change one, put
the full-size picture in `skies/source/` under the look's name (`rain_night.png`) and run
`go run . -shrink`. `photo.go` lays the motion over them; `sky.go` draws a look that has no photo, and
the forecast icons, with [golang.org/x/image/vector](https://pkg.go.dev/golang.org/x/image/vector).
Every motion is a whole number of repeats over its loop (rain falls whole heights, snow a whole
pattern, the rays turn one ray's width), so the loops have no jump. A storm plays its rain twice
through, then a flash.

## Releases

Pushing a tag `vX.Y.Z` that matches `addon.json`'s version runs the release workflow: the tests, the
fake device check, and the static `linux/arm` and `linux/arm64` builds. It publishes
`techo5-weather-arm`, `techo5-weather-arm64`, `addon.json` and `SHA256SUMS` with a build provenance attestation.

## Licence

MIT, for the code and for the 20 sky photos in `skies/` alike. The photos are my own images, generated
with Higgsfield for this add-on, and I share them under the same MIT licence. Higgsfield's
[Terms of Use](https://higgsfield.ai/terms) (section 4.4, as of 23 October 2026) claim no ownership of
what a user generates, put no limit on its commercial use, and let a user sublicense it to others. They
are AI-generated pictures, not photographs of a real place.

Uses TECHO5's add-on client (`echod/pkg/addonapi`, MIT) and `golang.org/x/image` (BSD).
