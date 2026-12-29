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
	page("Profiles", "Switch household profiles or link another device.", func() {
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
				for _, profile := range items {
					current := hasActive && active.ID == profile.ID
					managementCard("", func() {
						accent, err := style.ParseHex(managementNativeAccent(profile.AccentColor))
						if err != nil {
							accent = ink
						}
						ui.Text(profile.Name).Style(style.FontSize(18), style.FontWeight(style.Bold), style.TextColor(accent))
						kind := "Standard profile"
						if profile.IsKids {
							kind = "Kids profile"
						}
						if profile.HasPin {
							kind += " · PIN protected"
						}
						managementMuted(kind + " · " + managementAccentName(profile.AccentColor))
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
								managementMuted("Current profile")
							} else if profile.HasPin {
								a.managementForm("Switch Profile", "Unlock "+profile.Name, func(form *managementAction, close func()) {
									pin := managementInput("Profile PIN", "", true)
									managementSubmit(form, close, "Switch Profile", func() bool { return managementPIN(pin.Get()) }, func() { selectProfile(form, pin.Get()) })
								})
							} else {
								ui.PrimaryButton("Switch Profile").Disabled(m.busy).OnClick(func() { selectProfile(m, "") })
							}
							if !current && len(items) > 1 {
								managementConfirm("Delete Profile", "Delete "+profile.Name+"?", "This permanently removes the profile.", m.busy, func() {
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
		section("Authorize TV / Living Room Client", func() {
			managementMuted("Enter the pairing code displayed on the other device. It will sign in under your current profile.")
			pair := a.newManagementAction()
			code := managementInput("Device code", "", false)
			ui.PrimaryButton("Authorize Device").Disabled(func() bool { return pair.busy.Get() || managementTrim(code) == "" }).OnClick(func() {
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
	title, subtitle := "Settings", "Appearance, playback preferences, and account security."
	if server {
		title, subtitle = "Server Dashboard", "Server resources, active playback sessions, and background jobs."
	}
	page(title, subtitle, func() {
		managementRow(func() {
			if server {
				ui.Button("Preferences").OnClick(func() { a.router.Push("/settings") })
			} else {
				ui.Button("Server Status").OnClick(func() { a.router.Push("/server") })
			}
		})
		if server {
			a.managementDashboard()
			return
		}
		section("Appearance & Navigation", func() {
			ui.Checkbox(a.railPinned, "Keep the navigation rail expanded")
			ui.Checkbox(a.spatialFocus, "TV focus mode for keyboard and remote navigation")
			ui.Text(func() string { return fmt.Sprintf("Poster underglow · %.0f%%", a.posterGlow.Get()) })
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
		section("Subtitle Appearance", func() {
			ui.Text(func() string { return fmt.Sprintf("Font size · %.0f pt", a.subtitleSize.Get()) })
			ui.StepSlider(a.subtitleSize, 12, 32, 1).Label("Subtitle font size")
			ui.Text(func() string { return fmt.Sprintf("Backdrop opacity · %.0f%%", a.subtitleBackdrop.Get()) })
			ui.StepSlider(a.subtitleBackdrop, 0, 100, 1).Label("Subtitle backdrop opacity")
			ui.Text("Subtitle preview").Style(style.Padding(8), style.Dynamic(func() style.Attr {
				return style.Of(style.FontSize(float32(a.subtitleSize.Get())), style.Background(style.RGBA(0, 0, 0, float32(a.subtitleBackdrop.Get()/100))))
			}))
		})
		section("Account Security", func() {
			ui.Text(func() string {
				u := a.user.Get().User
				return u.Username + " · " + u.Email + " · " + string(u.Role)
			}).Style(style.TextColor(muted))
			m := a.newManagementAction()
			current := managementInput("Current password", "", true)
			next := managementInput("New password (at least 8 characters)", "", true)
			managementRow(func() {
				ui.PrimaryButton("Update Password").Disabled(func() bool { return m.busy.Get() || current.Get() == "" || utf8.RuneCountInString(next.Get()) < 8 }).OnClick(func() {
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
	section("Profile Appearance & Playback", func() {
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
		ui.PrimaryButton("Save Preferences").Disabled(m.busy).OnClick(func() {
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
	section("Server Users", func() {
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
				for _, user := range items {
					ui.Text(user.Username + " · " + user.Email + " · " + string(user.Role))
					if user.ID == a.user.Get().User.ID {
						continue
					}
					managementRow(func() {
						role, label := "admin", "Make Admin"
						if user.Role == "admin" {
							role, label = "member", "Make Member"
						}
						refresh := func() { ui.Refresh(users) }
						ui.Button(label).Disabled(m.busy).OnClick(func() {
							managementMutation(m, func(ctx context.Context) (*oas.User, error) {
								return expect[*oas.User](a.client.UpdateUserRole(ctx, &oas.UpdateUserRoleRequest{Role: oas.UserRole(role)}, oas.UpdateUserRoleParams{UserId: user.ID}))
							}, "User role updated", refresh)
						})
						managementConfirm("Remove User", "Remove "+user.Username+"?", "The user will lose access to the server.", m.busy, func() {
							managementMutation(m, func(ctx context.Context) (*oas.DeleteUserNoContent, error) {
								return expect[*oas.DeleteUserNoContent](a.client.DeleteUser(ctx, oas.DeleteUserParams{UserId: user.ID}))
							}, "User removed", refresh)
						})
					})
				}
			})
		})
	})
}
