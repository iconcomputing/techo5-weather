package main

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

var allConditions = []string{"clear-night", "cloudy", "exceptional", "fog", "hail", "lightning", "lightning-rainy",
	"partlycloudy", "pouring", "rainy", "snowy", "snowy-rainy", "sunny", "windy", "windy-variant", "", "unavailable"}

// Every look's frames are images a device takes, and together with the icons fit its 8 MB.
func TestFramesFitTheDevice(t *testing.T) {
	icons := 0
	seen := map[string]bool{}
	for _, c := range IconConditions {
		b, err := PNG(Icon(c))
		if err != nil {
			t.Fatal(err)
		}
		if err := addonapi.ImageBytes(b); err != nil {
			t.Fatalf("icon %s: %v", c, err)
		}
		if n := IconName(c); !seen[n] {
			seen[n] = true
			icons += addonapi.ImageCost(IconSize, IconSize, len(b))
		}
		if !addonapi.ValidName(IconName(c)) {
			t.Fatalf("icon name %q", IconName(c))
		}
	}
	keys := map[string]bool{}
	for _, c := range allConditions {
		for _, night := range []bool{false, true} {
			l := LookFor(c, night)
			if keys[l.Key] {
				continue
			}
			keys[l.Key] = true
			total := icons
			for i := range Frames {
				b, err := JPEG(Frame(l, i))
				if err != nil {
					t.Fatal(err)
				}
				if err := addonapi.ImageBytes(b); err != nil {
					t.Fatalf("%s frame %d: %v", l.Key, i, err)
				}
				total += addonapi.ImageCost(SkyW, SkyH, len(b))
			}
			if total > addonapi.MaxImageBudget {
				t.Fatalf("%s takes %d bytes of %d", l.Key, total, addonapi.MaxImageBudget)
			}
			for _, i := range l.Seq {
				if i < 0 || i >= Frames {
					t.Fatalf("%s plays frame %d", l.Key, i)
				}
			}
			if l.FPS < 1 || l.FPS > addonapi.SceneUpdatesPerSecond {
				t.Fatalf("%s plays at %d a second", l.Key, l.FPS)
			}
		}
	}
	for i := range Frames {
		if !addonapi.ValidName(SkyName(i)) {
			t.Fatalf("frame name %q", SkyName(i))
		}
	}
}

// Every icon a forecast day can name is one the add-on puts.
func TestIconsForEveryCondition(t *testing.T) {
	var put []string
	for _, c := range IconConditions {
		put = append(put, IconName(c))
	}
	for _, c := range allConditions {
		if !slices.Contains(put, IconName(c)) {
			t.Fatalf("%q names %s, which is never put", c, IconName(c))
		}
	}
}

func sample() Weather {
	return Weather{v: map[string]string{
		WeatherEntity:                  "rainy",
		WeatherEntity + ":temperature": "9.8", WeatherEntity + ":humidity": "98",
		WeatherEntity + ":wind_speed": "11.5", WeatherEntity + ":wind_bearing": "140.4",
		WeatherEntity + ":pressure": "1034.3", WeatherEntity + ":uv_index": "0",
		WeatherEntity + ":temperature_unit": "°C", WeatherEntity + ":wind_speed_unit": "km/h",
		WeatherEntity + ":pressure_unit": "hPa",
		SunEntity:                        "above_horizon",
		ForecastEntity:                   "Fri,cloudy,10,9|Sat,rainy,10,8|Sun,snowy,9,7|Mon,sunny,7,6|Tue,lightning-rainy,11,4",
	}}
}

// The page is one the device takes, with Home Assistant's values and without any.
func TestPageIsValid(t *testing.T) {
	for _, w := range []Weather{sample(), {v: map[string]string{}}} {
		for _, l := range []Look{w.Look()} {
			for _, i := range l.Seq {
				if err := addonapi.ValidScene(addonapi.OnPage, w.Page(i), nil); err != nil {
					t.Fatalf("frame %d: %v", i, err)
				}
			}
		}
	}
	w := sample()
	if got := w.Temperature(); got != "10°" {
		t.Errorf("temperature %q", got)
	}
	if got, _ := w.FeelsLike(); got != "8°" {
		t.Errorf("feels like %q", got)
	}
	if got := w.Details(); got != [4]string{"Humidity 98%", "Wind 12 km/h SE", "Pressure 1034 hPa", "UV 0 · Low"} {
		t.Errorf("details %q", got)
	}
	if got := len(w.Forecast()); got != 5 {
		t.Errorf("%d forecast days", got)
	}
}

// A home whose weather entity has another name gives the weather now through the helper.
func TestNowHelper(t *testing.T) {
	w := Weather{v: map[string]string{
		WeatherEntity: "unavailable",
		NowEntity:     "pouring|68|81|9|225|1012|3|°F|mph|inHg",
		SunEntity:     "below_horizon",
	}}
	if got := w.Condition(); got != "pouring" {
		t.Errorf("condition %q", got)
	}
	if got := w.Temperature(); got != "68°" {
		t.Errorf("temperature %q", got)
	}
	if got := w.Details(); got != [4]string{"Humidity 81%", "Wind 9 mph SW", "Pressure 1012 inHg", "UV 3 · Moderate"} {
		t.Errorf("details %q", got)
	}
	if got := w.Look().Key; got != "pouring_night" {
		t.Errorf("look %q", got)
	}
	// weather.forecast_home, when it is there, comes first
	w.v[WeatherEntity] = "sunny"
	w.v[WeatherEntity+":temperature"] = "21"
	if w.Condition() != "sunny" || w.Temperature() != "21°" {
		t.Errorf("direct: %q %q", w.Condition(), w.Temperature())
	}
	if got := (Weather{v: map[string]string{}}).Condition(); got != "" {
		t.Errorf("nothing known: %q", got)
	}
}

// The screen keeps about 12 MB of an add-on's pictures as it draws them. On an Echo Show 8 the banner
// is drawn about 1240 × 345: every frame of a look, and the five forecast icons a page shows, must fit
// at once, or the device makes them again as they play.
func TestLoopFitsWhatTheScreenKeeps(t *testing.T) {
	const keep = 12 << 20
	banner := 1240 * 345 * 4
	icon := 128 * 128 * 4 // a 64-pixel icon, drawn at most twice its size; six on the hourly row
	if got := Frames*banner + 6*icon; got > keep {
		t.Fatalf("%d frames and 6 icons take %d bytes as drawn, more than %d", Frames, got, keep)
	}
}

// A storm flashes at most 3 times a second, the limit for people sensitive to flashing light (and in
// fact far less often).
func TestLightningIsNotTooFast(t *testing.T) {
	for _, c := range []string{"lightning", "lightning-rainy"} {
		for _, night := range []bool{false, true} {
			l := LookFor(c, night)
			n := loopFrames(l)
			flashes := 0
			for k, i := range l.Seq {
				prev := l.Seq[(k+len(l.Seq)-1)%len(l.Seq)]
				if i >= n && prev < n { // a flash begins
					flashes++
				}
			}
			seconds := float64(len(l.Seq)) / float64(l.FPS)
			if rate := float64(flashes) / seconds; rate > 1 {
				t.Errorf("%s flashes %.2f times a second", l.Key, rate)
			}
		}
	}
}

// Text from Home Assistant loses control characters before it is drawn.
func TestCleanText(t *testing.T) {
	w := Weather{v: map[string]string{
		WeatherEntity:  "unavailable",
		NowEntity:      Clean("rainy|12\x07|80|5|90|1000|1|°C|km/h|hPa\n"),
		ForecastEntity: Clean("Fri\x1b,rainy,12,8|Sat,sunny\t,14,9"),
	}}
	if err := addonapi.ValidScene(addonapi.OnPage, w.Page(0), nil); err != nil {
		t.Fatal(err)
	}
	if got := w.Temperature(); got != "12°" {
		t.Errorf("temperature %q", got)
	}
	if got := w.Forecast(); len(got) != 2 || got[0].Name != "Fri" {
		t.Errorf("forecast %+v", got)
	}
}

// The hourly helper gives a Days and Hours pair of tabs, and the Hours view its six hours.
func TestHourly(t *testing.T) {
	w := sample()
	w.v[HourlyEntity] = Clean("06:00,cloudy,8,|08:00,rainy,9,40%|10:00,pouring,9,2.5mm|" +
		"12:00,partlycloudy,10,|18:00,partlycloudy-night,7,|20:00,clear-night,5,|22:00,snowy,1,")
	hours := w.Hours()
	if len(hours) != 6 || hours[1] != (Hour{"08:00", "rainy", "9", "40%"}) || hours[4].Condition != "partlycloudy-night" {
		t.Fatalf("hours %+v", hours)
	}
	if IconName("partlycloudy-night") == IconName("partlycloudy") {
		t.Error("partly cloudy after dark has the daytime icon")
	}
	for _, view := range []string{ViewDays, ViewHours} {
		w.View = view
		page := w.Page(0)
		if err := addonapi.ValidScene(addonapi.OnPage, page, nil); err != nil {
			t.Fatalf("%s: %v", view, err)
		}
		row := find(page, "forecast")
		if row == nil || find(*row, "tabs") == nil {
			t.Fatalf("%s: no tabs on the forecast row", view)
		}
		if got := find(*row, TabHours).Selected; got != (view == ViewHours) {
			t.Errorf("%s: the Hours tab selected is %v", view, got)
		}
		if (find(*row, "hour_0") != nil) != (view == ViewHours) || (find(*row, "day_0") != nil) != (view == ViewDays) {
			t.Errorf("%s: the row shows the other view", view)
		}
	}
	if got := find(w.Page(0), "hour_2"); got == nil || got.Children[2].Text != "9°" || find(*got, "rain_2") == nil || find(*got, "rain_2").Text != "2.5mm" {
		t.Errorf("the 10:00 card: %+v", got)
	}
	// Without the hourly helper the row is the days alone, as before; without the days, the hours.
	delete(w.v, HourlyEntity)
	if find(w.Page(0), "tabs") != nil {
		t.Error("tabs without hours to show")
	}
	w.v = map[string]string{HourlyEntity: "06:00,cloudy,8,"}
	if find(w.Page(0), "hour_0") == nil || find(w.Page(0), "tabs") != nil {
		t.Error("hours alone are not shown on their own")
	}
}

func find(b addonapi.Block, id string) *addonapi.Block {
	if b.ID == id {
		return &b
	}
	for _, c := range b.Children {
		if f := find(c, id); f != nil {
			return f
		}
	}
	return nil
}

// addon.json reads what the add-on reads, and is a manifest the catalog's checks take.
func TestManifest(t *testing.T) {
	b, err := os.ReadFile("addon.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		ID           string             `json:"id"`
		Capabilities []string           `json:"capabilities"`
		Commands     []addonapi.Command `json:"commands"`
		HARead       []string           `json:"ha_read"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.HARead, Reads()) {
		t.Errorf("ha_read is %q, the add-on reads %q", m.HARead, Reads())
	}
	if err := addonapi.ValidHARead(m.HARead); err != nil {
		t.Error(err)
	}
	if err := addonapi.ValidCommands(m.Commands); err != nil {
		t.Error(err)
	}
	for _, c := range []string{addonapi.CapScreen, addonapi.CapHARead, addonapi.CapCommands} {
		if !slices.Contains(m.Capabilities, c) {
			t.Errorf("addon.json does not ask for %s", c)
		}
	}
}
