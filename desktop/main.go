package main

import (
	"errors"
	"flag"
	"log"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/divyam234/aether/gen/oas"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type app struct {
	base                                       *url.URL
	http                                       *http.Client
	client                                     *oas.Client
	api                                        apiState
	router                                     *ui.Router
	user                                       *ui.Signal[session]
	railPinned, spatialFocus                   *ui.Signal[bool]
	appearanceAccent                           *ui.Signal[string]
	subtitleSize, subtitleBackdrop, posterGlow *ui.Signal[float64]
	preferencePath                             string
	sessionExpired                             func(uint64)
}

func parseServer(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.ForceQuery || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, errors.New("server must be an HTTP(S) origin, such as http://127.0.0.1:8096")
	}
	u.Path, u.RawPath = "", ""
	return u, nil
}

func main() {
	origin := os.Getenv("AETHER_DESKTOP_URL")
	if origin == "" {
		origin = "http://127.0.0.1:8096"
	}
	server := flag.String("server", origin, "Aether server origin")
	flag.Parse()
	if flag.NArg() != 0 {
		log.Fatal("unexpected arguments; use -server to select an Aether server")
	}
	base, err := parseServer(*server)
	if err != nil {
		log.Fatal(err)
	}
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 || req.URL.Scheme != base.Scheme || req.URL.Host != base.Host {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	a := newApp(base, client, settingsPath())
	a.client, err = oas.NewClient(base.String()+"/api/v1", a, oas.WithClient(authHTTP{a}))
	if err != nil {
		log.Fatal(err)
	}
	a.router.Transition = ui.PageNone
	mygo.App.SetName("Aether")
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{Title: "Aether", Width: 1440, Height: 900, MinWidth: 780, MinHeight: 540, UseContentSize: true, StateKey: "main", Content: ui.View(a.view)})
	})
	if err = mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func newApp(base *url.URL, client *http.Client, path string) *app {
	p := loadPreferences(path)
	initialRoute := defaultInitialRoute()
	return &app{
		base: base, http: client, router: ui.NewRouter(initialRoute), user: ui.NewSignal(session{}),
		railPinned: ui.NewSignal(p.RailPinned), spatialFocus: ui.NewSignal(p.SpatialFocus),
		appearanceAccent: ui.NewSignal(p.Accent), subtitleSize: ui.NewSignal(p.SubtitleSize),
		subtitleBackdrop: ui.NewSignal(p.SubtitleBackdrop), posterGlow: ui.NewSignal(p.PosterGlow), preferencePath: path,
	}
}

func defaultInitialRoute() string {
	r := strings.TrimSpace(os.Getenv("AETHER_DESKTOP_ROUTE"))
	if r == "" || !strings.HasPrefix(r, "/") {
		return "/"
	}
	return r
}

func (a *app) view() {
	c := ui.Current()
	a.sessionExpired = func(generation uint64) {
		c.Post(func() {
			_, current := a.credentials()
			if generation == current {
				a.setSession(nil)
			}
		})
	}
	ui.Effect(func() { c.SetSpatialFocus(a.spatialFocus.Get()) })
	a.bindPreferences()
	restoring := a.restoreSession()
	ui.Themed(a.theme).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Show(restoring.Get, func() {
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Text("Connecting to Aether…") })
		}, func() {
			ui.Show(func() bool { return a.user.Get().AccessToken != "" }, a.shell, a.authView)
		})
	})
}

func (a *app) shell() {
	mods := ui.Ctrl
	if runtime.GOOS == "darwin" {
		mods = ui.Cmd
	}
	openPalette := a.commandPalette()
	ui.Shortcut(mods, ui.KeyK, openPalette)
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(canvas), s.Overflow(s.Clip)).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0),
			s.PaddingLeft(func() float32 {
				if a.railPinned.Get() {
					return 246
				}
				return 82
			}),
			ui.Animate(&ui.Transition{Width: true, Animation: ui.Animation{Duration: 280 * time.Millisecond, Ease: easeSilky}}),
		).Children(func() {
			a.router.View(func(r *ui.Route) {
				r.Page().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Align(s.Stretch), s.Background(canvas))
				if a.playerRoute(r) || a.catalogRoute(r) || a.managementRoute(r) {
					return
				}
				page("Page not found", "", func() {
					aetherButton(btnAccent, "Go to Home", iconCompass, func() { a.router.Push("/") })
				})
			})
		})
		a.rail(openPalette)
	})
}
