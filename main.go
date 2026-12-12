// techo5-weather gives a TECHO5 device a weather page: an animated sky across the top (drifting
// clouds, a turning sun, a moon and twinkling stars, rain, snow and lightning), the temperature and
// conditions under it, and a five-day forecast. It reads the weather from Home Assistant, draws the
// banner's frames itself, puts them on the device and plays them by naming one after another while the
// page is in view. Home Assistant opens the page with the add-on's "open" command.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

func main() {
	preview := flag.String("preview", "", "write animated previews of each look, its frames and the icons to this folder, then exit")
	only := flag.String("looks", "", "with -preview: only these looks, by name (clear_day,rain_night)")
	shrink := flag.Bool("shrink", false, "shrink the photos in skies/source to the banner JPEGs in skies/ the add-on builds in, then exit")
	flag.Parse()
	if *shrink {
		exitOn(Shrink(filepath.Join("skies", "source"), "skies"))
		return
	}
	if *preview != "" {
		exitOn(WritePreview(*preview, *only))
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	wait := time.Second
	for ctx.Err() == nil {
		started := time.Now()
		err := serve(ctx)
		if ctx.Err() != nil {
			return
		}
		if time.Since(started) > time.Minute {
			wait = time.Second
		}
		slog.Warn("connection to the device ended; trying again", "err", err, "in", wait)
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = min(wait*2, 30*time.Second)
	}
}

func exitOn(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// PNG encodes an image as the device takes it.
func PNG(img image.Image) ([]byte, error) {
	var b bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&b, img); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// JPEG encodes a banner frame: a photo is far smaller so than as a PNG, and the device counts an image
// by its pixels either way.
func JPEG(img image.Image) ([]byte, error) {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 88}); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// putGap spaces the add-on's image puts: the device takes at most 20 requests a second.
const putGap = 80 * time.Millisecond

// session is one connection's state.
type session struct {
	cl     *addonapi.Client
	values map[string]string

	look    Look // the look whose frames are on the device
	hasLook bool
	step    int    // where in the look's sequence the banner is
	shown   bool   // the page is in view
	view    string // the forecast row's view: ViewDays or ViewHours
}

func serve(ctx context.Context) error {
	dctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	cl, err := addonapi.Dial(dctx, "")
	cancel()
	if err != nil {
		return err
	}
	defer cl.Close()
	slog.Info("connected", "device", cl.Welcome().Device)
	screen := cl.WatchScreen()

	s := &session{cl: cl, values: map[string]string{}}
	for _, ref := range Reads() {
		entity, attr, _ := addonapi.ParseHARead(ref)
		st, err := cl.HAGet(ctx, entity, attr)
		if err != nil {
			return fmt.Errorf("reading %s: %w", ref, err)
		}
		if st.Known {
			s.values[ref] = Clean(st.State)
		}
	}
	if err := s.putIcons(ctx); err != nil {
		return err
	}
	if err := s.refresh(ctx); err != nil {
		return err
	}

	tick := time.NewTicker(time.Second / time.Duration(s.look.FPS))
	defer tick.Stop()
	// Home Assistant's values arrive one at a time; the page is set again once they settle.
	settle := time.NewTimer(time.Hour)
	settle.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-cl.Done():
			return cl.Err()
		case ev, ok := <-cl.Events():
			if !ok {
				return closed(cl)
			}
			if st, ok := addonapi.HAStateOf(ev); ok {
				ref := addonapi.HARef(st.Entity, st.Attribute)
				if st.Known {
					s.values[ref] = Clean(st.State)
				} else {
					delete(s.values, ref)
				}
				settle.Reset(400 * time.Millisecond)
				continue
			}
			switch ev.Event {
			case addonapi.EventCommand:
				s.command(ctx, ev)
			case eventPageShow:
				if err := s.pageShow(ctx, ev); err != nil {
					return err
				}
			case eventPageHide:
				// The device took the page down or put something over it: the sky stops until it is in
				// view again (screen.state says so too).
				s.shown = false
			}
		case sev, ok := <-screen:
			if !ok {
				return closed(cl)
			}
			switch {
			case sev.Event == addonapi.EventScreenState && sev.State.On == addonapi.OnPage:
				s.shown = sev.State.Shown
			case sev.Event == addonapi.EventTouch:
				if err := s.touch(ctx, sev.Touch); err != nil {
					return err
				}
			}
		case <-settle.C:
			fps := s.look.FPS
			if err := s.refresh(ctx); err != nil {
				return err
			}
			if s.look.FPS != fps {
				tick.Reset(time.Second / time.Duration(s.look.FPS))
			}
		case <-tick.C:
			if !s.shown {
				continue
			}
			s.step = (s.step + 1) % len(s.look.Seq)
			if err := cl.PatchScene(ctx, addonapi.OnPage, "sky", SkyBlock(s.look.Seq[s.step])); err != nil {
				return fmt.Errorf("playing the sky: %w", err)
			}
		}
	}
}

// Clean is a value from Home Assistant as the page may show it: without control characters (a line
// break or a tab becomes a space) or anything the device would not draw, so a stray one in a helper
// cannot get the page's scene refused.
func Clean(v string) string {
	v = strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			return ' '
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0):
			return -1
		}
		return r
	}, v)
	return strings.TrimSpace(addonapi.StripHidden(v))
}

func closed(cl *addonapi.Client) error {
	if err := cl.Err(); err != nil {
		return err
	}
	return errors.New("the device closed the connection")
}

// touch is a tap on the page: the Days or Hours tab picks the forecast row's view. Taps come on the
// screen channel (WatchScreen), not Events.
func (s *session) touch(ctx context.Context, t addonapi.TouchEvent) error {
	view := ""
	switch t.ID {
	case TabDays:
		view = ViewDays
	case TabHours:
		view = ViewHours
	}
	if view == "" || view == s.view {
		return nil
	}
	s.view = view
	return s.refresh(ctx)
}

// The device's stand-in page events (TECHO5's standin1, screen.standin): page.show asks for this page
// in place of the device's own forecast page, chosen on the device's Weather page setting; page.hide
// says it came down. Named here rather than taken from addonapi so the add-on builds against a TECHO5
// from before standin1 too.
const (
	eventPageShow = "page.show"
	eventPageHide = "page.hide"
)

// pageShowEvent is what of page.show the add-on reads; other fields (entity, day, place) are ignored.
type pageShowEvent struct {
	Page  string `json:"page"`
	Why   string `json:"why"`
	Radar bool   `json:"radar"`
}

// pageShow answers page.show: the page comes up at once on the days' forecast, as the device's own
// forecast page does. The rain map is the device's: for one the add-on opens nothing, and the device
// shows its own within two seconds.
func (s *session) pageShow(ctx context.Context, ev addonapi.Event) error {
	var p pageShowEvent
	if err := json.Unmarshal(ev.Data, &p); err != nil || p.Page != "weather" || p.Radar {
		return nil
	}
	// Open first, on the scene already set, so the page is up well within the device's two seconds;
	// the Days view follows.
	if err := s.cl.OpenScreen(ctx); err != nil {
		slog.Warn("opening the page for page.show", "err", err)
		return nil
	}
	slog.Info("page up in place of the forecast page", "why", p.Why)
	if s.view == ViewHours {
		s.view = ViewDays
		return s.refresh(ctx)
	}
	return nil
}

// command answers Home Assistant's call of one of the add-on's commands.
func (s *session) command(ctx context.Context, ev addonapi.Event) {
	var c addonapi.CommandEvent
	if err := json.Unmarshal(ev.Data, &c); err != nil {
		return
	}
	ok, text := true, ""
	switch c.Command {
	case "open":
		if err := s.cl.OpenScreen(ctx); err != nil {
			ok, text = false, err.Error()
		}
	default:
		ok, text = false, "no such command"
	}
	if c.Call != 0 {
		if err := s.cl.ReplyCommand(ctx, c.Call, ok, text); err != nil {
			slog.Warn("answering a command", "err", err)
		}
	}
}

// putIcons puts the forecast's icons, once a connection.
func (s *session) putIcons(ctx context.Context) error {
	done := map[string]bool{}
	for _, c := range IconConditions {
		name := IconName(c)
		if done[name] {
			continue
		}
		done[name] = true
		b, err := PNG(Icon(c))
		if err != nil {
			return err
		}
		if _, err := s.cl.PutImage(ctx, name, b); err != nil {
			return fmt.Errorf("icon %s: %w", name, err)
		}
		time.Sleep(putGap)
	}
	return nil
}

// refresh draws and puts the banner's frames when the look has changed, and sets the page.
func (s *session) refresh(ctx context.Context) error {
	w := Weather{v: s.values, View: s.view}
	look := w.Look()
	if !s.hasLook || look.Key != s.look.Key {
		started := time.Now()
		var used int
		for i := range Frames {
			b, err := JPEG(Frame(look, i))
			if err != nil {
				return err
			}
			budget, err := s.cl.PutImage(ctx, SkyName(i), b)
			if err != nil {
				return fmt.Errorf("sky frame %d: %w", i, err)
			}
			used = budget.Used
			time.Sleep(putGap)
		}
		s.look, s.hasLook, s.step = look, true, 0
		slog.Info("sky drawn", "look", look.Key, "frames", Frames, "bytes", used, "took", time.Since(started).Round(time.Millisecond))
	}
	if err := s.cl.SetScene(ctx, addonapi.OnPage, w.Page(s.look.Seq[s.step])); err != nil {
		return fmt.Errorf("the page: %w", err)
	}
	return nil
}
