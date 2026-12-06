package main

// The page: what Home Assistant says of the weather, laid out in the device's own blocks under the
// sky banner. The device draws the words in its theme; nothing here names a color or a position.

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

// The entities the add-on reads (addon.json's ha_read lists the same).
const (
	WeatherEntity  = "weather.forecast_home"
	SunEntity      = "sun.sun"
	ForecastEntity = "input_text.techo5_weather_forecast"
	// NowEntity is the helper that carries the weather now from any weather entity, for a home whose
	// entity is not weather.forecast_home: "cloudy|9.8|98|11.5|140.4|1034.3|0|°C|km/h|hPa", the
	// condition and then nowFields in order.
	NowEntity = "input_text.techo5_weather_now"
	// HourlyEntity is the helper with the next hours, every two: "06:00,cloudy,8,|08:00,rainy,9,40%|…",
	// each the time as the automation writes it, the condition ("partlycloudy-night" for partly cloudy
	// after dark), the temperature, and the rain (a chance, "40%", or an amount, "0.4mm"; empty for none).
	HourlyEntity = "input_text.techo5_weather_hourly"
)

// The forecast row's two views, and the tabs that pick them.
const (
	ViewDays  = "days"
	ViewHours = "hours"
	TabDays   = "tab_days"
	TabHours  = "tab_hours"
)

// nowFields are the values of NowEntity after the condition, in its order.
var nowFields = []string{"temperature", "humidity", "wind_speed", "wind_bearing", "pressure", "uv_index",
	"temperature_unit", "wind_speed_unit", "pressure_unit"}

// Attributes of WeatherEntity it reads.
var weatherAttrs = []string{"temperature", "humidity", "wind_speed", "wind_bearing", "pressure", "uv_index",
	"temperature_unit", "wind_speed_unit", "pressure_unit"}

// Reads is every ha_read entry, as entity or entity:attribute.
func Reads() []string {
	r := []string{WeatherEntity}
	for _, a := range weatherAttrs {
		r = append(r, addonapi.HARef(WeatherEntity, a))
	}
	return append(r, SunEntity, ForecastEntity, NowEntity, HourlyEntity)
}

// Day is one day of the forecast helper's.
type Day struct {
	Name, Condition string
	High, Low       string
}

// Hour is one of the hourly helper's.
type Hour struct {
	Time, Condition, Temp, Rain string
}

// Weather is what the page shows, from Home Assistant's values by ha_read entry, and which of the
// forecast row's views is picked (ViewDays unless it is ViewHours).
type Weather struct {
	v    map[string]string
	View string
}

// direct is whether weather.forecast_home itself is there to read; otherwise the values come from the
// NowEntity helper.
func (w Weather) direct() bool {
	c, ok := w.v[WeatherEntity]
	return ok && c != "" && c != "unknown" && c != "unavailable"
}

// now is the NowEntity helper's fields: the condition, then nowFields.
func (w Weather) now() []string {
	f := strings.Split(w.v[NowEntity], "|")
	for i := range f {
		f[i] = strings.TrimSpace(f[i])
	}
	return f
}

func (w Weather) attr(a string) string {
	if w.direct() {
		return w.v[addonapi.HARef(WeatherEntity, a)]
	}
	f := w.now()
	for i, name := range nowFields {
		if name == a && i+1 < len(f) {
			return f[i+1]
		}
	}
	return ""
}

func (w Weather) num(a string) (float64, bool) {
	f, err := strconv.ParseFloat(strings.TrimSpace(w.attr(a)), 64)
	return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
}

// Condition is Home Assistant's condition ("cloudy"), or "" while it is not known.
func (w Weather) Condition() string {
	c := w.v[WeatherEntity]
	if !w.direct() {
		c = w.now()[0]
	}
	if c == "unknown" || c == "unavailable" {
		return ""
	}
	return c
}

// Night is whether the sun is down.
func (w Weather) Night() bool {
	return w.v[SunEntity] == "below_horizon" || w.Condition() == "clear-night"
}

// Look is the banner's look for the weather now.
func (w Weather) Look() Look { return LookFor(w.Condition(), w.Night()) }

// Forecast is the helper's days: "Fri,cloudy,10,9|Sat,rainy,11,8|…", at most five.
func (w Weather) Forecast() []Day {
	var out []Day
	for _, part := range strings.Split(w.v[ForecastEntity], "|") {
		f := strings.Split(strings.TrimSpace(part), ",")
		if len(f) != 4 || f[0] == "" {
			continue
		}
		out = append(out, Day{Name: f[0], Condition: f[1], High: f[2], Low: f[3]})
		if len(out) == 5 {
			break
		}
	}
	return out
}

// Hours is the hourly helper's hours, at most six.
func (w Weather) Hours() []Hour {
	var out []Hour
	for _, part := range strings.Split(w.v[HourlyEntity], "|") {
		f := strings.Split(strings.TrimSpace(part), ",")
		if len(f) != 4 || f[0] == "" {
			continue
		}
		for i := range f {
			f[i] = strings.TrimSpace(f[i])
		}
		out = append(out, Hour{Time: f[0], Condition: f[1], Temp: f[2], Rain: f[3]})
		if len(out) == 6 {
			break
		}
	}
	return out
}

var conditionWords = map[string]string{
	"clear-night": "Clear", "cloudy": "Cloudy", "exceptional": "Unusual weather", "fog": "Fog", "hail": "Hail",
	"lightning": "Thunderstorms", "lightning-rainy": "Thunder and rain", "partlycloudy": "Partly cloudy", "partlycloudy-night": "Partly cloudy",
	"pouring": "Heavy rain", "rainy": "Rain", "snowy": "Snow", "snowy-rainy": "Sleet", "sunny": "Sunny",
	"windy": "Windy", "windy-variant": "Windy and cloudy",
}

// Words is the condition in words.
func Words(condition string) string {
	if w, ok := conditionWords[condition]; ok {
		return w
	}
	if condition == "" {
		return "Waiting for Home Assistant"
	}
	return strings.ToUpper(condition[:1]) + strings.ReplaceAll(condition[1:], "-", " ")
}

func (w Weather) tempUnit() string {
	if u := w.attr("temperature_unit"); u != "" {
		return u
	}
	return "°C"
}

func degrees(f float64) string { return fmt.Sprintf("%.0f°", f) }

// Temperature is the temperature now, as the page shows it big.
func (w Weather) Temperature() string {
	if t, ok := w.num("temperature"); ok {
		return degrees(t)
	}
	return "–°"
}

// FeelsLike is the wind chill below 10 °C in a wind, the heat index above 27 °C in humid air, and
// otherwise the temperature, in the weather's own unit.
func (w Weather) FeelsLike() (string, bool) {
	t, ok := w.num("temperature")
	if !ok {
		return "", false
	}
	f := strings.Contains(w.tempUnit(), "F")
	c := t
	if f {
		c = (t - 32) * 5 / 9
	}
	feel := c
	if v, ok := w.windKmh(); ok && c <= 10 && v > 4.8 {
		p := math.Pow(v, 0.16)
		feel = 13.12 + 0.6215*c - 11.37*p + 0.3965*c*p
	} else if h, ok := w.num("humidity"); ok && c >= 27 && h >= 40 {
		tf := c*9/5 + 32
		hi := -42.379 + 2.04901523*tf + 10.14333127*h - 0.22475541*tf*h - 6.83783e-3*tf*tf -
			5.481717e-2*h*h + 1.22874e-3*tf*tf*h + 8.5282e-4*tf*h*h - 1.99e-6*tf*tf*h*h
		feel = (hi - 32) * 5 / 9
	}
	if f {
		feel = feel*9/5 + 32
	}
	return degrees(feel), true
}

func (w Weather) windKmh() (float64, bool) {
	v, ok := w.num("wind_speed")
	if !ok {
		return 0, false
	}
	switch strings.ToLower(w.attr("wind_speed_unit")) {
	case "m/s":
		v *= 3.6
	case "mph":
		v *= 1.609344
	case "kn":
		v *= 1.852
	case "ft/s":
		v *= 1.09728
	}
	return v, true
}

// Compass is a bearing in degrees as one of eight points.
func Compass(deg float64) string {
	points := []string{"N", "NE", "E", "SE", "S", "SW", "W", "NW"}
	i := int(math.Round(math.Mod(math.Mod(deg, 360)+360, 360)/45)) % 8
	return points[i]
}

// UVWords is the UV index's band.
func UVWords(uv float64) string {
	switch {
	case uv < 3:
		return "Low"
	case uv < 6:
		return "Moderate"
	case uv < 8:
		return "High"
	case uv < 11:
		return "Very high"
	}
	return "Extreme"
}

// Details are the smaller lines: humidity, wind, pressure, UV.
func (w Weather) Details() [4]string {
	d := [4]string{"Humidity –", "Wind –", "Pressure –", "UV –"}
	if h, ok := w.num("humidity"); ok {
		d[0] = fmt.Sprintf("Humidity %.0f%%", h)
	}
	if v, ok := w.num("wind_speed"); ok {
		d[1] = fmt.Sprintf("Wind %.0f %s", v, w.attr("wind_speed_unit"))
		if b, ok := w.num("wind_bearing"); ok {
			d[1] += " " + Compass(b)
		}
	}
	if p, ok := w.num("pressure"); ok {
		d[2] = fmt.Sprintf("Pressure %.0f %s", p, w.attr("pressure_unit"))
	}
	if uv, ok := w.num("uv_index"); ok {
		d[3] = fmt.Sprintf("UV %.0f · %s", uv, UVWords(uv))
	}
	for i := range d {
		d[i] = strings.TrimSpace(d[i])
	}
	return d
}

// SkyName is the image name of banner frame i.
func SkyName(i int) string { return fmt.Sprintf("sky_%d", i) }

// SkyBlock is the banner showing frame i.
func SkyBlock(i int) addonapi.Block {
	b := addonapi.ImageNamed(SkyName(i))
	b.ID, b.Fit, b.Weight = "sky", "cover", 1
	return b
}

func small(s string) addonapi.Block {
	b := addonapi.Text(s)
	b.Size, b.MaxLines = addonapi.SizeSmall, 1
	return b
}

// Page is the whole page, the banner at frame i.
func (w Weather) Page(frame int) addonapi.Block {
	temp := addonapi.Text(w.Temperature())
	temp.ID, temp.Size, temp.Bold = "temp", addonapi.SizeHuge, true

	cond := addonapi.Title(Words(w.Condition()))
	cond.ID, cond.Bold, cond.MaxLines = "cond", true, 1
	feels := small("")
	if f, ok := w.FeelsLike(); ok {
		feels = small("Feels like " + f)
	}
	feels.ID = "feels"
	now := addonapi.Column(cond, feels)
	now.Spacing, now.Weight = "none", 4

	d := w.Details()
	left := addonapi.Column(small(d[0]), small(d[1]))
	left.Spacing, left.Weight = "small", 4
	right := addonapi.Column(small(d[2]), small(d[3]))
	right.Spacing, right.Weight = "small", 3

	head := addonapi.Row(temp, now, left, right)
	head.ID, head.Spacing = "now", "large"

	page := addonapi.Column(SkyBlock(frame), head)
	page.Spacing = "small"

	if row, ok := w.forecastRow(); ok {
		page.Children = append(page.Children, row)
	}
	return page
}

// forecastRow is the row under the weather now: the next days, or with the hourly helper filled, tabs
// for Days and Hours beside whichever is picked. Nothing while neither helper has anything.
func (w Weather) forecastRow() (addonapi.Block, bool) {
	days, hours := w.Forecast(), w.Hours()
	showHours := len(hours) > 0 && (w.View == ViewHours || len(days) == 0)
	var cards []addonapi.Block
	if showHours {
		for i, h := range hours {
			name := small(h.Time)
			name.Align, name.Bold = "center", true
			// The chance of rain (or the mm) sits beside the icon, so the card is no taller than a day's
			// and the temperature line keeps its room.
			icon := addonapi.ImageNamed(IconName(h.Condition))
			if h.Rain != "" {
				rain := small(h.Rain)
				rain.ID = fmt.Sprintf("rain_%d", i)
				icon = addonapi.Row(icon, rain)
				icon.Spacing = "none"
			}
			temp := small(h.Temp + "°")
			temp.Align = "center"
			c := addonapi.Card("dim", name, icon, temp)
			c.ID, c.Spacing, c.Weight = fmt.Sprintf("hour_%d", i), "none", 1
			cards = append(cards, c)
		}
	} else {
		for i, day := range days {
			name := small(day.Name)
			name.Align, name.Bold = "center", true
			icon := addonapi.ImageNamed(IconName(day.Condition))
			temps := small(day.High + "° / " + day.Low + "°")
			temps.Align = "center"
			c := addonapi.Card("dim", name, icon, temps)
			c.ID, c.Spacing, c.Weight = fmt.Sprintf("day_%d", i), "none", 1
			cards = append(cards, c)
		}
	}
	if len(cards) == 0 {
		return addonapi.Block{}, false
	}
	if len(hours) > 0 && len(days) > 0 {
		d := addonapi.Chip(TabDays, "Days", "mdi:calendar-week")
		d.Selected = !showHours
		h := addonapi.Chip(TabHours, "Hours", "mdi:clock-outline")
		h.Selected = showHours
		tabs := addonapi.Column(d, h)
		tabs.ID, tabs.Spacing = "tabs", "small"
		cards = append([]addonapi.Block{tabs}, cards...)
	}
	row := addonapi.Row(cards...)
	row.ID, row.Spacing = "forecast", "small"
	return row, true
}
