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
