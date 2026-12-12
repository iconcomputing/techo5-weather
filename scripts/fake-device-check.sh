#!/usr/bin/env bash
# Runs techo5-weather against TECHO5's own fake device (echod/cmd/techo5-addon-fake), built from the same
# TECHO5 commit go.mod pins, so the add-on talks to the device's real server code. Home Assistant's side
# is typed into the fake: the weather, the sun, and the forecast and hourly helpers. The page is opened as a tap on
# its tile does, and drawn as a Show 5 draws it for each kind of weather, then with the Hours tab tapped,
# into fake-device/.
set -euo pipefail
cd "$(dirname "$0")/.."

ver="$(go list -m -f '{{.Version}}' github.com/HuskerMinion/techo5/echod)"
commit="${TECHO5_REF:-${ver##*-}}"
repo="${TECHO5_REPO:-https://github.com/HuskerMinion/techo5}"
echo "TECHO5 fake device from $repo at $commit"

work="$(mktemp -d)"
git clone --quiet --filter=blob:none "$repo" "$work/techo5"
git -C "$work/techo5" checkout --quiet "$commit"
(cd "$work/techo5/echod" && go build -o "$work/fake" ./cmd/techo5-addon-fake)
# A TECHO5 from before stand-in pages (standin1) does not read addon.json's stands_in: nothing to run
# against there until go.mod moves to one that does.
if grep -q '"stands_in"' addon.json && ! grep -rq 'json:"stands_in' "$work/techo5/echod/internal/feature/addons/catalog/"; then
  echo "SKIP: this TECHO5 has no stand-in pages (standin1); addon.json needs one that does"
  exit 0
fi

go build -o "$work/techo5-weather" .
rm -rf fake-device && mkdir fake-device

W=weather.forecast_home
keys() {
  sleep 2
  echo "ha $W:temperature 9.8"; echo "ha $W:humidity 98"; echo "ha $W:wind_speed 11.5"
  echo "ha $W:wind_bearing 140.4"; echo "ha $W:pressure 1034.3"; echo "ha $W:uv_index 0"
  echo "ha $W:temperature_unit °C"; echo "ha $W:wind_speed_unit km/h"; echo "ha $W:pressure_unit hPa"
  echo "ha input_text.techo5_weather_forecast Fri,cloudy,10,9|Sat,rainy,10,8|Sun,snowy,9,7|Mon,sunny,7,6|Tue,lightning-rainy,11,4"
  echo "ha sun.sun above_horizon"
  echo "ha $W cloudy"
  sleep 6
  echo "tile"
  sleep 2
  for c in sunny:above_horizon clear-night:below_horizon partlycloudy:above_horizon partlycloudy:below_horizon \
           cloudy:above_horizon fog:above_horizon rainy:above_horizon pouring:below_horizon \
           snowy:above_horizon snowy-rainy:above_horizon lightning-rainy:above_horizon windy:above_horizon; do
    echo "ha sun.sun ${c#*:}"
    echo "ha $W ${c%%:*}"
    sleep 7
    cp fake-device/page.png "fake-device/weather-${c%%:*}-${c#*:}.png"
  done
  # a home whose weather entity has another name: the weather now comes through the helper
  echo "ha input_text.techo5_weather_now pouring|68|81|9|225|1012|3|°F|mph|inHg"
  echo "ha $W unavailable"
  sleep 7
  cp fake-device/page.png fake-device/weather-from-helper.png
  # the hourly helper: Days and Hours tabs on the forecast row, and a tap on Hours
  echo "ha $W cloudy"
  echo "ha input_text.techo5_weather_hourly 06:00,cloudy,8,|08:00,rainy,9,40%|10:00,pouring,9,2.5mm|12:00,partlycloudy,10,|18:00,partlycloudy-night,7,|20:00,clear-night,5,"
  sleep 7
  cp fake-device/page.png fake-device/weather-tabs-days.png
  echo "touch tab_hours"
  sleep 4
  cp fake-device/page.png fake-device/weather-tabs-hours.png
  echo "scene page"
  sleep 1
  echo "command open"
  sleep 2
  echo "scene page"
  sleep 1
  # standin1: in place of the device's forecast page. Closed first, a question's page.show opens it on
  # the days; for the rain map the add-on opens nothing and the device shows its own.
  echo "close"
  sleep 2
  echo "standin question"
  sleep 4
  cp fake-device/page.png fake-device/weather-standin.png
  echo "standin hide"
  echo "close"
  sleep 2
  echo "standin question radar"
  sleep 4
  echo quit
}
keys | "$work/fake" -manifest addon.json -png fake-device/page.png -size show5 -- "$work/techo5-weather" \
  | tee fake-device/fake.log

if grep -Eiq "refused|bad_request|too_large|could not be drawn|does not decode" fake-device/fake.log; then
  echo "FAIL: the fake device refused part of what the add-on sent"; exit 1
fi
n="$(ls fake-device/weather-*.png | wc -l)"
[ "$n" -ge 15 ] || { echo "FAIL: $n pages drawn, 15 or more wanted"; exit 1; }
grep -q '"hour_0"' fake-device/fake.log || { echo "FAIL: the Hours tab did not show the hours"; exit 1; }
if grep -q "standin takes\|no such command \"standin\"" fake-device/fake.log; then
  echo "SKIP: this TECHO5 has no stand-in pages (standin1)"
else
  grep -q "opened its page for page.show" fake-device/fake.log || { echo "FAIL: page.show did not bring the page up"; exit 1; }
  grep -q "did not open its page within" fake-device/fake.log || { echo "FAIL: the rain map's page.show was answered"; exit 1; }
fi
echo "OK: the add-on ran on the fake device, and each kind of weather is drawn in fake-device/"
