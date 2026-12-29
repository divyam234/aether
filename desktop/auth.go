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
	authTabs := []segTab{
		{key: "login", label: "Sign In"},
		{key: "register", label: "Register"},
		{key: "device", label: "TV Code"},
	}

	ui.ScrollView().ScrollbarAxes(false, true).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(canvas)).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.MinHeight(640), s.Align(s.Center), s.Justify(s.Center),
			s.Padding(48, 24), s.Gap(24),
		).Children(func() {
			// Brand Header matching web/src/pages/AuthPage.tsx
			ui.Column().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Column().Style(
					s.Width(48), s.Height(48), s.Radius(16),
					s.Background(s.Palette.Accent), s.Shadow(shadowAccentGlow),
					s.Align(s.Center), s.Justify(s.Center),
				).Children(func() {
					ui.Text("A").Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(onAccent))
				})
				ui.Column().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
					ui.Text("AETHER").Style(s.FontSize(24), s.FontWeight(s.Bold), s.LetterSpacing(5), s.TextColor(ink))
					ui.Text("Self-hosted media server & streaming platform").Style(s.FontSize(12), s.TextColor(inkSubtle))
				})
			})

			// Auth Surface Card (rounded-3xl, shadow-modal)
			ui.Column().Style(
				s.Width(440), s.Background(surface), s.Radius(24),
				s.BorderWidth(1), s.BorderColor(line), s.Shadow(shadowModal),
				s.Padding(24), s.Align(s.Stretch), s.Gap(20),
			).Children(func() {
				aetherSegmentedTabs(authTabs, mode, true, canvas)
				ui.DynamicOn(mode.Get, func(m string) {
					if m == "device" {
						a.deviceAuth()
					} else {
						a.passwordAuth(m == "register")
					}
				})
			})

			ui.Text(a.base.String()).Style(s.TextColor(inkFaint), s.FontSize(11))
		})
	})
}

func authField(label string, input func()) {
	ui.Column().Style(s.Width(s.Fill), s.Align(s.Stretch), s.Gap(6)).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(muted))
		input()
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

	inputStyle := s.Of(s.Width(s.Fill), s.Height(40), s.Radius(12), s.Background(canvas), s.BorderWidth(1), s.BorderColor(lineStrong), s.Padding(0, 12))
	ui.Column().Style(s.Width(s.Fill), s.Align(s.Stretch), s.Gap(14)).Children(func() {
		authField("Username", func() {
			ui.TextInput(username).Placeholder("admin").OnSubmit(submit).Label("Username").Style(inputStyle)
		})
		if register {
			authField("Email", func() {
				ui.TextInput(email).Placeholder("you@example.com").OnSubmit(submit).Label("Email").Style(inputStyle)
			})
		}
		authField("Password", func() {
			ui.TextInput(password).Password(true).Placeholder("••••••••").OnSubmit(submit).Label("Password").Style(inputStyle)
		})
		ui.Show(func() bool { return message.Get() != "" }, func() {
			ui.Column().Style(s.Padding(10, 12), s.Radius(12), s.Background(colDangerSoft), s.BorderWidth(1), s.BorderColor(colDangerBorder)).Children(func() {
				ui.Text(message).Style(s.FontSize(12), s.TextColor(colDanger))
			})
		})

		label := "Sign In"
		ic := iconLock
		if register {
			label = "Create Account"
			ic = iconSparkles
		}
		ui.ButtonBase().Label(label).Disabled(busy).Style(
			s.Width(s.Fill), s.Height(42), s.Radius(999), s.Gap(8),
			s.Background(s.Palette.Accent), s.TextColor(onAccent),
			s.Shadow(shadowAccentGlow), s.Cursor(s.CursorPointer),
			s.Hover(s.Opacity(0.92)), s.Pressed(s.Scale(0.98)),
			s.When(busy, s.Opacity(0.5)),
		).OnClick(submit).Children(func() {
			ui.Icon(ic).Style(s.Width(14), s.Height(14), s.TextColor(onAccent))
			ui.Text(func() string {
				if busy.Get() {
					return "Connecting…"
				}
				return label
			}).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(onAccent))
		})
	})
}

func (a *app) deviceAuth() {
	code, message, busy := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal(false)
	c := ui.Current()
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	ui.Column().Style(s.Width(s.Fill), s.Align(s.Stretch), s.Gap(14)).Children(func() {
		ui.Text("Authorize this desktop from an AETHER account using a one-time pairing code.").Style(s.FontSize(12), s.TextColor(muted))

		ui.Show(func() bool { return code.Get() != "" }, func() {
			ui.Column().Style(
				s.Width(s.Fill), s.Padding(18), s.Radius(16), s.Background(canvas),
				s.BorderWidth(1), s.BorderColor(lineStrong), s.Align(s.Center), s.Gap(10),
			).Children(func() {
				ui.Text(code).Style(s.FontSize(30), s.FontWeight(s.Bold), s.LetterSpacing(6), s.TextColor(ink))
				aetherButton(btnSurface, "Copy code", iconCopy, func() {
					c.Clipboard().SetText(code.Peek())
					c.Toast("TV code copied")
				})
			})
		})

		ui.Show(func() bool { return message.Get() != "" }, func() {
			ui.Text(message).Style(s.FontSize(12), s.TextColor(muted))
		})

		ui.ButtonBase().Label("Generate Pairing Code").Disabled(busy).Style(
			s.Width(s.Fill), s.Height(42), s.Radius(999), s.Gap(8),
			s.Background(s.Palette.Accent), s.TextColor(onAccent),
			s.Shadow(shadowAccentGlow), s.Cursor(s.CursorPointer),
			s.Hover(s.Opacity(0.92)), s.Pressed(s.Scale(0.98)),
		).OnClick(func() {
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
		}).Children(func() {
			ui.Icon(iconDisplay).Style(s.Width(14), s.Height(14), s.TextColor(onAccent))
			ui.Text("Generate Pairing Code").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(onAccent))
		})
	})
}
