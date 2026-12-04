# Live Weather (techo5-weather)

**Live Weather** is an animated weather page for [TECHO5](https://github.com/HuskerMinion/techo5). Across the top, a sky
that moves with the weather: clouds drifting, the sun's rays turning, the moon with twinkling stars at
night, and rain, snow, fog, wind and lightning. Under it, the temperature (big), the conditions, what
it feels like, humidity, wind, pressure and UV, and a five-day forecast with an icon for each day.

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

### 1. The weather entity

It reads `weather.forecast_home`, the entity Home Assistant's default **Met.no** integration makes for
your home. If yours has another name, rename it to `weather.forecast_home` (Settings → Entities), or
the page shows "Waiting for Home Assistant".

### 2. The forecast helper

Home Assistant gives the forecast only in answer to an action, which an add-on cannot read, so a
small helper keeps the next five days where the add-on can:

1. **Settings → Devices & services → Helpers → Create helper → Text.** Name it
   `TECHO5 weather forecast` (so its entity is `input_text.techo5_weather_forecast`), maximum length 255.
2. **Settings → Automations → Create automation → Edit in YAML**, and paste:

```yaml
alias: TECHO5 weather forecast
description: Keeps input_text.techo5_weather_forecast filled for the techo5-weather add-on.
mode: single
triggers:
  - trigger: homeassistant
    event: start
  - trigger: time_pattern
    minutes: /30
  - trigger: state
    entity_id: weather.forecast_home
actions:
  - action: weather.get_forecasts
    target:
      entity_id: weather.forecast_home
    data:
      type: daily
    response_variable: r
  - action: input_text.set_value
    target:
      entity_id: input_text.techo5_weather_forecast
    data:
      value: >-
        {% set ns = namespace(out=[]) %}{% for d in r['weather.forecast_home'].forecast[:5] %}{% set ns.out = ns.out + [ (as_datetime(d.datetime) | as_local).strftime('%a') ~ ',' ~ d.condition ~ ',' ~ (d.temperature | round(0) | int) ~ ',' ~ ((d.templow if d.templow is defined else d.temperature) | round(0) | int) ] %}{% endfor %}{{ ns.out | join('|') }}
```

Run it once (⋮ → Run). The helper then reads like `Fri,cloudy,10,9|Sat,rainy,10,8|…`. Without it the
page still works, just without the forecast row.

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
```

The device lets an add-on bring its page up only just after someone asks for it, as this tap does.

## What it does on the device

It uses three capabilities of TECHO5's [add-on API](https://github.com/HuskerMinion/techo5/blob/main/docs/addon-api.md):
`screen` (its page), `ha.read` (the entities listed in `addon.json`, as they change) and `commands`
(`open`).

- **Reads only the weather.** `weather.forecast_home` (its state and nine attributes), `sun.sun` (day or
  night) and the forecast helper. It cannot see any other entity, and it never asks Home Assistant to do anything.
- **No network.** It opens no ports and connects to nothing but the device's own add-on socket.
- **Writes nothing.** No files, no state folder use; it logs a line now and then to stderr.
- **Downloads nothing.** The 20 sky photos are inside the program (about 45 KB each). The add-on makes
  16 frames of 640 × 160 for the weather now, 6.6 MB of the 8 MB the device allows an add-on's images
  (counted by their pixels), and puts them again only when the weather changes. While the page is in view it names the next frame 4 or 8 times a second; when it is not, it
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

MIT. Uses TECHO5's add-on client (`echod/pkg/addonapi`, MIT) and `golang.org/x/image` (BSD).
