package main

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/divyam234/aether/gen/oas"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) managementProfileList() *ui.Async[*oas.ProfileListResponse] {
	return managementCached(a, "/profiles", func(ctx context.Context) (*oas.ProfileListResponse, error) {
		return expect[*oas.ProfileListResponse](a.client.ListProfiles(ctx))
	})
}

var managementAccentNames = []string{"Pure White", "Ice Cyan", "Amber Gold", "Emerald", "Crimson"}
var managementAccentValues = []string{"oklch(1 0 0)", "oklch(0.7535 0.139 232.66)", "oklch(0.7686 0.1647 70.08)", "oklch(0.6959 0.1491 162.48)", "oklch(0.645 0.2154 16.44)"}
var managementAccentHex = []string{"#ffffff", "#22bce3", "#dfa028", "#18b27b", "#f24659"}

func managementNativeAccent(value string) string {
	for i, accent := range managementAccentValues {
		if value == accent {
			return managementAccentHex[i]
		}
	}
	return value
}

func managementAccentName(value string) string {
	for i, accent := range managementAccentValues {
		if value == accent || strings.EqualFold(value, managementAccentHex[i]) {
			return managementAccentNames[i]
		}
	}
	if value != "" {
		return value
	}
	return managementAccentNames[0]
}

func managementAccentValue(name string) string {
	for i, label := range managementAccentNames {
		if name == label {
			return managementAccentValues[i]
		}
	}
	return name
}

func managementPIN(pin string) bool {
	if len(pin) != 4 {
		return false
	}
	for _, digit := range pin {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

func (a *app) managementProfiles() {
	page("Profiles", "Switch household profiles or authorize a living-room device", func() {
		profiles := a.managementProfileList()
		m := a.newManagementAction()
		refresh := func() { ui.Refresh(profiles) }
		a.managementForm("New Profile", "Create a Profile", func(form *managementAction, close func()) {
			name := managementInput("Name", "", false)
			accent := managementChoice("Accent color", managementAccentNames[0], managementAccentNames)
			pin := managementInput("Optional 4-digit PIN", "", true)
			kids := ui.NewSignal(false)
			ui.Checkbox(kids, "Kids profile")
			managementSubmit(form, close, "Create Profile", func() bool {
				return managementTrim(name) != "" && (pin.Get() == "" || managementPIN(pin.Get()))
			}, func() {
				req := &oas.CreateProfileRequest{Name: managementTrim(name), AccentColor: oas.NewOptString(managementAccentValue(accent.Get())), IsKids: oas.NewOptBool(kids.Get())}
				if pin.Get() != "" {
					req.Pin = oas.NewOptString(pin.Get())
				}
				managementMutation(form, func(ctx context.Context) (*oas.Profile, error) {
					return expect[*oas.Profile](a.client.CreateProfile(ctx, req))
				}, "Profile created", func() { close(); refresh() })
			})
		})
		m.status()
		queryPanel(func() {
			ui.Dynamic(func() {
				items := profiles.Get().Items
				active, hasActive := a.user.Get().ActiveProfile.Get()
				if len(items) == 0 {
					managementMuted("No profiles yet.")
				}
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(16)).Children(func() {
					for _, prof := range items {
						profile := prof
						current := hasActive && active.ID == profile.ID
						ui.Column().Style(
							style.Width(280), style.Padding(20), style.Gap(12),
							style.Radius(20), style.Background(surface),
							style.BorderWidth(1), style.BorderColor(func() style.Color {
								if current {
									return style.Palette.Accent
								}
								return line
							}),
						).Children(func() {
							ui.Row().Style(style.Align(style.Center), style.Gap(12)).Children(func() {
								aetherProfileAvatar(profileInitials(profile.Name), profile.AccentColor, 44)
								ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
									ui.Text(profile.Name).Style(style.FontSize(16), style.FontWeight(style.Bold), style.TextColor(ink), style.SingleLine(true), style.Ellipsis("…"))
									kind := "Standard"
									if profile.IsKids {
										kind = "Kids"
									}
									if profile.HasPin {
										kind += " · PIN"
									}
									managementMuted(kind + " · " + managementAccentName(profile.AccentColor))
								})
							})
							managementRow(func() {
								selectProfile := func(action *managementAction, pin string) {
									req := &oas.SelectProfileRequest{}
									if pin != "" {
										req.Pin = oas.NewOptString(pin)
									}
									managementRun(action, func(ctx context.Context) (*oas.AuthResponse, error) {
										return expect[*oas.AuthResponse](a.client.SelectProfile(ctx, req, oas.SelectProfileParams{ProfileId: profile.ID}))
									}, func(selected *oas.AuthResponse) {
										action.view.Toast("Switched to " + profile.Name)
										a.setSession(selected)
									})
								}
								if current {
									aetherBadge("Active", badgeSuccess)
								} else if profile.HasPin {
									a.managementForm("Unlock", "Unlock "+profile.Name, func(form *managementAction, close func()) {
										pin := managementInput("Profile PIN", "", true)
										managementSubmit(form, close, "Switch Profile", func() bool { return managementPIN(pin.Get()) }, func() { selectProfile(form, pin.Get()) })
									})
								} else {
									aetherButton(btnAccent, "Switch", nil, func() {
										if !m.busy.Get() {
											selectProfile(m, "")
										}
									})
								}
								if !current && len(items) > 1 {
									managementConfirm("Delete", "Delete "+profile.Name+"?", "This permanently removes the profile.", m.busy, func() {
										managementMutation(m, func(ctx context.Context) (*oas.DeleteProfileNoContent, error) {
											return expect[*oas.DeleteProfileNoContent](a.client.DeleteProfile(ctx, oas.DeleteProfileParams{ProfileId: profile.ID}))
										}, "Profile deleted", refresh)
									})
								}
							})
						})
					}
				})
			})
		})
		managementCard("Authorize TV / Living Room Client", func() {
			managementMuted("Enter the pairing code displayed on the other device. It will sign in under your current profile.")
			pair := a.newManagementAction()
			code := managementInput("Device code", "", false)
			aetherButton(btnAccent, "Authorize Device", iconDisplay, func() {
				if pair.busy.Get() || managementTrim(code) == "" {
					return
				}
				req := &oas.DeviceCodeAuthorizeRequest{UserCode: strings.ToUpper(managementTrim(code))}
				if active, ok := a.user.Get().ActiveProfile.Get(); ok {
					req.ProfileId = oas.NewOptUUID(active.ID)
				}
				managementMutation(pair, func(ctx context.Context) (*oas.AuthorizeDeviceCodeNoContent, error) {
					return expect[*oas.AuthorizeDeviceCodeNoContent](a.client.AuthorizeDeviceCode(ctx, req))
				}, "Device authorized", func() { code.Set("") })
			})
			pair.status()
		})
	})
}

func (a *app) managementSettings(server bool) {
	title, subtitle := "Settings", "Appearance, playback preferences, and account security"
	if server {
		title, subtitle = "Server Dashboard", "Server resources, active playback sessions, and background jobs"
	}
	page("", "", func() {
		aetherPageHeader(title, subtitle, func() {
			tab := ui.NewSignal("settings")
			if server {
				tab.Set("server")
			}
			ui.Row().Style(style.Gap(8)).Children(func() {
				aetherFilterPill("Preferences", func() bool { return !server }, func() {
					if server {
						a.router.Push("/settings")
					}
				})
				aetherFilterPill("Server Status", func() bool { return server }, func() {
					if !server {
						a.router.Push("/server")
					}
				})
			})
		})

		if server {
			a.managementDashboard()
			return
		}
		managementCard("Appearance & Navigation", func() {
			ui.Checkbox(a.railPinned, "Keep the navigation rail expanded")
			ui.Checkbox(a.spatialFocus, "TV focus mode for keyboard and remote navigation")
			ui.Text(func() string { return fmt.Sprintf("Poster underglow · %.0f%%", a.posterGlow.Get()) }).Style(style.FontSize(12), style.TextColor(muted))
			ui.StepSlider(a.posterGlow, 0, 100, 1).Label("Poster underglow intensity")
		})
		ui.DynamicOn(func() oas.UUID { return a.user.Get().ActiveProfile.Value.ID }, func(id oas.UUID) {
			if id == (oas.UUID{}) {
				managementMuted("Select a profile to customize its appearance and playback.")
				return
			}
			queryPanel(func() {
				profiles := a.managementProfileList()
				ui.Dynamic(func() {
					for _, profile := range profiles.Get().Items {
						if profile.ID == id {
							a.managementProfilePreferences(profile)
							return
						}
					}
					managementMuted("The active profile could not be found. Select another profile to continue.")
				})
			})
		})
		managementCard("Subtitle Appearance", func() {
			ui.Text(func() string { return fmt.Sprintf("Font size · %.0f pt", a.subtitleSize.Get()) }).Style(style.FontSize(12), style.TextColor(muted))
			ui.StepSlider(a.subtitleSize, 12, 32, 1).Label("Subtitle font size")
			ui.Text(func() string { return fmt.Sprintf("Backdrop opacity · %.0f%%", a.subtitleBackdrop.Get()) }).Style(style.FontSize(12), style.TextColor(muted))
			ui.StepSlider(a.subtitleBackdrop, 0, 100, 1).Label("Subtitle backdrop opacity")
			ui.Text("Subtitle preview").Style(style.Padding(8, 12), style.Radius(10), style.Dynamic(func() style.Attr {
				return style.Of(style.FontSize(float32(a.subtitleSize.Get())), style.Background(style.RGBA(0, 0, 0, float32(a.subtitleBackdrop.Get()/100))))
			}))
		})
		managementCard("Account Security", func() {
			ui.Text(func() string {
				u := a.user.Get().User
				return u.Username + " · " + u.Email + " · " + string(u.Role)
			}).Style(style.FontSize(12), style.TextColor(muted))
			m := a.newManagementAction()
			current := managementInput("Current password", "", true)
			next := managementInput("New password (at least 8 characters)", "", true)
			managementRow(func() {
				aetherButton(btnAccent, "Update Password", iconLock, func() {
					if m.busy.Get() || current.Get() == "" || utf8.RuneCountInString(next.Get()) < 8 {
						return
					}
					req := &oas.ChangePasswordRequest{CurrentPassword: current.Get(), NewPassword: next.Get()}
					managementMutation(m, func(ctx context.Context) (*oas.ChangePasswordNoContent, error) {
						return expect[*oas.ChangePasswordNoContent](a.client.ChangePassword(ctx, req))
					}, "Password updated", func() { current.Set(""); next.Set("") })
				})
				managementConfirm("Sign Out", "Sign out of Aether?", "You can sign in again on this device.", m.busy, a.logout)
			})
			m.status()
		})
		ui.Show(a.isAdmin, a.managementUsers)
	})
}

func (a *app) managementProfilePreferences(profile oas.Profile) {
	managementCard("Profile Appearance & Playback", func() {
		m := a.newManagementAction()
		prefs := profile.Preferences.Or(oas.ProfilePreferences{AutoSkipIntro: true, AutoPlayNext: true})
		color := managementAccentName(profile.AccentColor)
		options := managementAccentNames
		if managementAccentValue(color) == color {
			options = append([]string{color}, options...)
		}
		accent := managementChoice("Accent color", color, options)
		intro := ui.NewSignal(prefs.AutoSkipIntro)
		credits := ui.NewSignal(prefs.AutoSkipCredits)
		next := ui.NewSignal(prefs.AutoPlayNext)
		direct := ui.NewSignal(prefs.DirectPlayOnly)
		ui.Checkbox(intro, "Auto-skip opening segments")
		ui.Checkbox(credits, "Auto-skip end credits")
		ui.Checkbox(next, "Auto-play the next episode")
		ui.Checkbox(direct, "Prefer direct play")
		aetherButton(btnAccent, "Save Preferences", iconCheck, func() {
			if m.busy.Get() {
				return
			}
			updated := prefs
			updated.AutoSkipIntro, updated.AutoSkipCredits = intro.Get(), credits.Get()
			updated.AutoPlayNext, updated.DirectPlayOnly = next.Get(), direct.Get()
			req := &oas.UpdateProfileRequest{AccentColor: oas.NewOptString(managementAccentValue(accent.Get())), Preferences: oas.NewOptProfilePreferences(updated)}
			managementRun(m, func(ctx context.Context) (*oas.Profile, error) {
				return expect[*oas.Profile](a.client.UpdateProfile(ctx, req, oas.UpdateProfileParams{ProfileId: profile.ID}))
			}, func(result *oas.Profile) {
				current := a.user.Get()
				if active, ok := current.ActiveProfile.Get(); ok && active.ID == profile.ID {
					current.ActiveProfile = oas.NewOptProfile(*result)
					a.user.Set(current)
					a.appearanceAccent.Set(result.AccentColor)
				}
				m.view.Toast("Preferences saved")
			})
		})
		m.status()
	})
}

func (a *app) managementUsers() {
	managementCard("Server Users", func() {
		users := managementCached(a, "/users", func(ctx context.Context) (*oas.UserListResponse, error) {
			return expect[*oas.UserListResponse](a.client.ListUsers(ctx))
		})
		m := a.newManagementAction()
		m.status()
		queryPanel(func() {
			ui.Dynamic(func() {
				items := users.Get().Items
				if len(items) == 0 {
					managementMuted("No server users found.")
				}
				for _, usr := range items {
					user := usr
					ui.Row().Style(
						style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Wrap(true), style.Gap(10),
						style.Padding(10, 14), style.Radius(12), style.Background(canvas), style.BorderWidth(1), style.BorderColor(lineSubtle),
					).Children(func() {
						ui.Text(user.Username + " · " + user.Email + " · " + string(user.Role)).Style(style.FontSize(13), style.TextColor(ink))
						if user.ID != a.user.Get().User.ID {
							managementRow(func() {
								role, label := "admin", "Make Admin"
								if user.Role == "admin" {
									role, label = "member", "Make Member"
								}
								refresh := func() { ui.Refresh(users) }
								aetherButton(btnSurface, label, nil, func() {
									if m.busy.Get() {
										return
									}
									managementMutation(m, func(ctx context.Context) (*oas.User, error) {
										return expect[*oas.User](a.client.UpdateUserRole(ctx, &oas.UpdateUserRoleRequest{Role: oas.UserRole(role)}, oas.UpdateUserRoleParams{UserId: user.ID}))
									}, "User role updated", refresh)
								})
								managementConfirm("Remove", "Remove "+user.Username+"?", "The user will lose access to the server.", m.busy, func() {
									managementMutation(m, func(ctx context.Context) (*oas.DeleteUserNoContent, error) {
										return expect[*oas.DeleteUserNoContent](a.client.DeleteUser(ctx, oas.DeleteUserParams{UserId: user.ID}))
									}, "User removed", refresh)
								})
							})
						}
					})
				}
			})
		})
	})
}
