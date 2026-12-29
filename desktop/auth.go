package main

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/divyam234/aether/gen/oas"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) logout() {
	current, _ := a.credentials()
	a.setSession(nil)
	a.appearanceAccent.Set("")
	if current.RefreshToken == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		// Revoke the session being left, never a later login's credentials.
		a.revoke(ctx, current)
	}()
}

func (a *app) authView() {
	mode := ui.NewSignal("login")
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MinHeight(540), s.Align(s.Center), s.Justify(s.Center), s.Padding(24), s.Gap(16)).Children(func() {
			ui.Text("A E T H E R").Style(s.FontSize(32), s.FontWeight(s.Bold))
			ui.Text("Your media, beautifully organized.").Style(s.TextColor(muted))
			ui.Column().Style(s.Width(416), s.Background(surface), s.Radius(22), s.BorderWidth(1), s.BorderColor(line), s.Padding(24), s.Align(s.Stretch), s.Gap(18)).Children(func() {
				ui.Row().Style(s.Gap(6)).Children(func() {
					for _, tab := range []struct{ key, label string }{{"login", "Sign in"}, {"register", "Register"}, {"device", "Link device"}} {
						ui.Button(tab.label).Style(s.Grow(1), s.Background(func() s.Color {
							if mode.Get() == tab.key {
								return activeSurface
							}
							return surface
						})).OnClick(func() { mode.Set(tab.key) })
					}
				})
				ui.DynamicOn(mode.Get, func(mode string) {
					if mode == "device" {
						a.deviceAuth()
					} else {
						a.passwordAuth(mode == "register")
					}
				})
			})
			ui.Text(a.base.String()).Style(s.TextColor(muted), s.FontSize(12))
		})
	})
}

func (a *app) passwordAuth(register bool) {
	username, email, password := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal("")
	busy, message := ui.NewSignal(false), ui.NewSignal("")
	c := ui.Current()
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	submit := func() {
		if busy.Peek() {
			return
		}
		name, pw := strings.TrimSpace(username.Peek()), password.Peek()
		if name == "" || pw == "" || (register && strings.TrimSpace(email.Peek()) == "") {
			message.Set("Complete all fields.")
			return
		}
		emailAddress := strings.TrimSpace(email.Peek())
		busy.Set(true)
		message.Set("")
		go func() {
			var result *oas.AuthResponse
			var err error
			if register {
				result, err = expect[*oas.AuthResponse](a.client.RegisterUser(ctx, &oas.RegisterRequest{Username: name, Password: pw, Email: emailAddress}))
			} else {
				result, err = expect[*oas.AuthResponse](a.client.LoginUser(ctx, &oas.LoginRequest{Username: name, Password: pw}))
			}
			if err == nil && result.AccessToken == "" {
				err = errors.New("Aether did not return a session")
			}
			c.Post(func() {
				if ctx.Err() != nil {
					return
				}
				busy.Set(false)
				if err != nil {
					message.Set(err.Error())
					return
				}
				password.Set("")
				a.setSession(result)
			})
		}()
	}
	ui.TextInput(username).Placeholder("Username").OnSubmit(submit).Label("Username")
	if register {
		ui.TextInput(email).Placeholder("Email").OnSubmit(submit).Label("Email")
	}
	ui.TextInput(password).Password(true).Placeholder("Password").OnSubmit(submit).Label("Password")
	ui.Show(func() bool { return message.Get() != "" }, func() { ui.Text(message).Style(s.TextColor(s.Palette.Danger)) })
	label := "Sign in"
	if register {
		label = "Create account"
	}
	ui.PrimaryButton(func() string {
		if busy.Get() {
			return "Connecting…"
		}
		return label
	}).Disabled(busy).OnClick(submit)
}

func (a *app) deviceAuth() {
	code, message, busy := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal(false)
	c := ui.Current()
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	ui.Text("Authorize this desktop from an Aether account using a one-time code.").Style(s.TextColor(muted))
	ui.Show(func() bool { return code.Get() != "" }, func() { ui.Text(code).Style(s.FontSize(30), s.FontWeight(s.Bold)) })
	ui.Text(message).Style(s.TextColor(muted))
	ui.PrimaryButton("Generate pairing code").Disabled(busy).OnClick(func() {
		busy.Set(true)
		code.Set("")
		message.Set("")
		go func() {
			device, err := expect[*oas.DeviceCodeStartResponse](a.client.StartDeviceCode(ctx, &oas.DeviceCodeStartRequest{DeviceName: "Aether Desktop"}))
			if err != nil {
				c.Post(func() {
					if ctx.Err() == nil {
						busy.Set(false)
						message.Set(err.Error())
					}
				})
				return
			}
			c.Post(func() {
				if ctx.Err() == nil {
					code.Set(device.UserCode)
					message.Set("Waiting for authorization…")
				}
			})
			poll, cancel := context.WithTimeout(ctx, time.Duration(device.ExpiresIn)*time.Second)
			defer cancel()
			tic := time.NewTicker(3 * time.Second)
			defer tic.Stop()
			status := "Code expired. Generate another to try again."
		wait:
			for {
				select {
				case <-poll.Done():
					break wait
				case <-tic.C:
					result, err := expect[*oas.DeviceCodePollResponse](a.client.PollDeviceCode(poll, &oas.DeviceCodePollRequest{DeviceCode: device.DeviceCode}))
					if err != nil {
						status = err.Error()
						break wait
					}
					if auth, ok := result.Auth.Get(); result.Status == oas.DeviceCodeStatusAuthorized && ok && auth.AccessToken != "" {
						c.Post(func() {
							if ctx.Err() == nil {
								a.setSession(&auth)
							}
						})
						return
					}
					if result.Status == oas.DeviceCodeStatusExpired {
						break wait
					}
				}
			}
			c.Post(func() {
				if ctx.Err() == nil {
					busy.Set(false)
					code.Set("")
					message.Set(status)
				}
			})
		}()
	})
}
