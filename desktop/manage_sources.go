package main

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/divyam234/aether/gen/oas"
	"github.com/egoist/mygo/ui"
)

func (a *app) managementSources(local bool) {
	title, desc := "Add-ons & Sources", "Manage add-ons, streaming accounts, discovery providers, and semantic search."
	if local {
		title, desc = "Library Management", "Manage local folders and scan media into your library."
	}
	page(title, desc, func() {
		managementRow(func() {
			if local {
				ui.Button("Add-ons & Sources").OnClick(func() { a.router.Push("/sources") })
			} else {
				ui.Button("Local Libraries").OnClick(func() { a.router.Push("/library-mgmt") })
			}
		})
		if local {
			a.managementLibraries()
			return
		}
		a.managementAddons()
		a.managementDebrid()
		a.managementDiscovery()
		a.managementCatalogSync()
		a.managementEmbeddings()
	})
}

func managementPriority(input *ui.Signal[string]) (int32, bool) {
	n, err := strconv.ParseInt(managementTrim(input), 10, 32)
	return int32(n), err == nil
}

func managementWebURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != ""
}

func (a *app) managementAddons() {
	section("Installed Add-ons", func() {
		addons := managementCached(a, "/addons", func(ctx context.Context) (*oas.AddonListResponse, error) {
			return expect[*oas.AddonListResponse](a.client.ListAddons(ctx))
		})
		refresh := func() { ui.Refresh(addons) }
		m := a.newManagementAction()
		view := ui.Current()
		ui.Show(a.isAdmin, func() { a.managementAddonForm(oas.Addon{Priority: 10, Enabled: true}, refresh) })
		m.status()
		queryPanel(func() {
			ui.Dynamic(func() {
				items := addons.Get().Items
				if len(items) == 0 {
					managementMuted("No add-ons installed.")
				}
				for _, addon := range items {
					managementCard(addon.Name, func() {
						managementMuted(fmt.Sprintf("%s · %s · v%s · Priority %d", managementState(addon.Enabled), addon.AddonId, addon.Version, addon.Priority))
						if desc, ok := addon.Description.Get(); ok {
							ui.Text(desc)
						}
						if len(addon.Resources) != 0 {
							managementMuted("Resources: " + strings.Join(addon.Resources, ", "))
						}
						if len(addon.Types) != 0 {
							managementMuted("Media: " + strings.Join(addon.Types, ", "))
						}
						for _, catalog := range addon.Catalogs {
							managementMuted(fmt.Sprintf("Catalog: %s (%s)", catalog.Name.Or(catalog.ID), catalog.Type))
						}
						ui.Show(a.isAdmin, func() {
							managementRow(func() {
								ui.Button(managementToggleLabel(addon.Enabled)).Disabled(m.busy).OnClick(func() {
									req := &oas.UpdateAddonRequest{Enabled: oas.NewOptBool(!addon.Enabled)}
									managementMutation(m, func(ctx context.Context) (*oas.Addon, error) {
										return expect[*oas.Addon](a.client.UpdateAddon(ctx, req, oas.UpdateAddonParams{AddonId: addon.ID}))
									}, "Add-on updated", refresh)
								})
								a.managementAddonForm(addon, refresh)
								if link, ok := addon.ConfigureUrl.Get(); addon.Configurable && ok && managementWebURL(link) {
									ui.Button("Configure in Browser").OnClick(func() {
										view.OpenURLThen(link, func(err error) {
											if err != nil {
												view.Toast("Could not open add-on configuration")
											}
										})
									})
								}
								managementConfirm("Remove Add-on", "Remove "+addon.Name+"?", "Its catalogs and streams will no longer be available.", m.busy, func() {
									managementMutation(m, func(ctx context.Context) (*oas.DeleteAddonNoContent, error) {
										return expect[*oas.DeleteAddonNoContent](a.client.DeleteAddon(ctx, oas.DeleteAddonParams{AddonId: addon.ID}))
									}, "Add-on removed", refresh)
								})
							})
						})
					})
				}
			})
		})
	})
}

func (a *app) managementAddonForm(addon oas.Addon, refresh func()) {
	creating := addon.ID == (oas.UUID{})
	label := "Edit Add-on"
	if creating {
		label = "Install Add-on"
	}
	a.managementForm(label, label, func(m *managementAction, close func()) {
		var manifest *ui.Signal[string]
		if creating {
			manifest = managementInput("Manifest URL (https://… or stremio://…)", "", false)
		}
		name := managementInput("Display name", addon.Name, false)
		priority := managementInput("Priority", fmt.Sprint(addon.Priority), false)
		managementSubmit(m, close, label, func() bool {
			_, ok := managementPriority(priority)
			return ok && (!creating || managementTrim(manifest) != "")
		}, func() {
			n, _ := managementPriority(priority)
			after := func() { close(); refresh() }
			if creating {
				req := &oas.CreateAddonRequest{ManifestUrl: managementTrim(manifest), Priority: oas.NewOptInt32(n), Enabled: oas.NewOptBool(true)}
				if value := managementTrim(name); value != "" {
					req.Name = oas.NewOptString(value)
				}
				managementMutation(m, func(ctx context.Context) (*oas.Addon, error) {
					return expect[*oas.Addon](a.client.CreateAddon(ctx, req))
				}, "Add-on installed", after)
			} else {
				req := &oas.UpdateAddonRequest{Name: oas.NewOptString(managementTrim(name)), Priority: oas.NewOptInt32(n)}
				managementMutation(m, func(ctx context.Context) (*oas.Addon, error) {
					return expect[*oas.Addon](a.client.UpdateAddon(ctx, req, oas.UpdateAddonParams{AddonId: addon.ID}))
				}, "Add-on saved", after)
			}
		})
	})
}

var managementDebridProviders = []string{"realdebrid", "torbox", "alldebrid", "premiumize", "debridlink", "offcloud", "easydebrid"}

func (a *app) managementDebrid() {
	section("Debrid Accounts", func() {
		accounts := managementCached(a, "/debrid", func(ctx context.Context) (*oas.DebridAccountListResponse, error) {
			return expect[*oas.DebridAccountListResponse](a.client.ListDebridAccounts(ctx))
		})
		m := a.newManagementAction()
		refresh := func() { ui.Refresh(accounts) }
		ui.Show(a.isAdmin, func() { a.managementDebridForm(oas.DebridAccount{Provider: "realdebrid", Priority: 10}, refresh) })
		m.status()
		queryPanel(func() {
			ui.Dynamic(func() {
				items := accounts.Get().Items
				if len(items) == 0 {
					managementMuted("No debrid accounts configured.")
				}
				for _, account := range items {
					managementCard(account.Label, func() {
						managementMuted(fmt.Sprintf("%s · %s · Priority %d · %s", account.Provider, managementState(account.Enabled), account.Priority, account.AccountStatus.Or("Not tested")))
						managementMuted("Key: " + account.KeyPreview + " · Proxy: " + account.ProxyPreview.Or("None"))
						if name, ok := account.AccountUsername.Get(); ok {
							managementMuted("Account: " + name)
						}
						if expiry, ok := account.ExpiresAt.Get(); ok {
							managementMuted("Expires: " + managementDate(expiry))
						}
						ui.Show(a.isAdmin, func() {
							managementRow(func() {
								ui.Button(managementToggleLabel(account.Enabled)).Disabled(m.busy).OnClick(func() {
									req := &oas.UpdateDebridAccountRequest{Enabled: oas.NewOptBool(!account.Enabled)}
									managementMutation(m, func(ctx context.Context) (*oas.DebridAccount, error) {
										return expect[*oas.DebridAccount](a.client.UpdateDebridAccount(ctx, req, oas.UpdateDebridAccountParams{AccountId: account.ID}))
									}, "Debrid account updated", refresh)
								})
								a.managementDebridForm(account, refresh)
								ui.Button("Test Account").Disabled(m.busy).OnClick(func() {
									managementRun(m, func(ctx context.Context) (*oas.DebridTestResponse, error) {
										return expect[*oas.DebridTestResponse](a.client.TestDebridAccount(ctx, oas.TestDebridAccountParams{AccountId: account.ID}))
									}, func(result *oas.DebridTestResponse) {
										managementTestResult(m, result.Ok, result.Status, result.Message)
										refresh()
									})
								})
								managementConfirm("Remove Account", "Remove "+account.Label+"?", "This server will no longer use the account for playback.", m.busy, func() {
									managementMutation(m, func(ctx context.Context) (*oas.DeleteDebridAccountNoContent, error) {
										return expect[*oas.DeleteDebridAccountNoContent](a.client.DeleteDebridAccount(ctx, oas.DeleteDebridAccountParams{AccountId: account.ID}))
									}, "Debrid account removed", refresh)
								})
							})
						})
					})
				}
			})
		})
	})
}

func (a *app) managementDebridForm(account oas.DebridAccount, refresh func()) {
	creating := account.ID == (oas.UUID{})
	label := "Edit Account"
	if creating {
		label = "Add Debrid Account"
	}
	a.managementForm(label, label, func(m *managementAction, close func()) {
		var provider *ui.Signal[string]
		keyLabel, proxyLabel := "API key", "Proxy URL (optional)"
		if creating {
			provider = managementChoice("Provider", string(account.Provider), managementDebridProviders)
		} else {
			managementMuted("Provider: " + string(account.Provider))
			keyLabel, proxyLabel = "New API key (leave blank to keep current)", "New proxy URL (leave blank to keep current)"
		}
		name := managementInput("Account label", account.Label, false)
		key := managementInput(keyLabel, "", true)
		proxy := managementInput(proxyLabel, "", true)
		priority := managementInput("Priority", fmt.Sprint(account.Priority), false)
		clearProxy := ui.NewSignal(false)
		if !creating && account.ProxyPreview.IsSet() {
			ui.Checkbox(clearProxy, "Remove existing proxy")
		}
		managementSubmit(m, close, "Save Account", func() bool {
			_, ok := managementPriority(priority)
			return ok && (!creating || managementTrim(key) != "") && !(clearProxy.Get() && managementTrim(proxy) != "")
		}, func() {
			n, _ := managementPriority(priority)
			priorityValue := oas.NewOptInt32(n)
			after := func() { close(); refresh() }
			if creating {
				req := &oas.CreateDebridAccountRequest{Provider: oas.DebridProvider(provider.Get()), ApiKey: managementTrim(key), Priority: priorityValue, Enabled: oas.NewOptBool(true), Label: managementOptionalText(name), ProxyUrl: managementOptionalText(proxy)}
				managementMutation(m, func(ctx context.Context) (*oas.DebridAccount, error) {
					return expect[*oas.DebridAccount](a.client.CreateDebridAccount(ctx, req))
				}, "Debrid account added", after)
			} else {
				req := &oas.UpdateDebridAccountRequest{Label: oas.NewOptString(managementTrim(name)), ApiKey: managementOptionalText(key), ProxyUrl: managementOptionalText(proxy), Priority: priorityValue}
				if clearProxy.Get() {
					req.ProxyUrl = oas.NewOptString("")
				}
				managementMutation(m, func(ctx context.Context) (*oas.DebridAccount, error) {
					return expect[*oas.DebridAccount](a.client.UpdateDebridAccount(ctx, req, oas.UpdateDebridAccountParams{AccountId: account.ID}))
				}, "Debrid account saved", after)
			}
		})
	})
}

func managementOptionalText(value *ui.Signal[string]) oas.OptString {
	if text := managementTrim(value); text != "" {
		return oas.NewOptString(text)
	}
	return oas.OptString{}
}

func managementTestResult(m *managementAction, ok bool, status string, message oas.OptString) {
	if ok {
		m.view.Toast(message.Or("Connection verified: " + status))
	} else {
		m.err.Set(message.Or("Connection test failed: " + status))
	}
}

func (a *app) managementDiscovery() {
	section("Discovery Providers", func() {
		providers := managementCached(a, "/discovery/providers", func(ctx context.Context) (*oas.DiscoveryProviderListResponse, error) {
			return expect[*oas.DiscoveryProviderListResponse](a.client.ListDiscoveryProviders(ctx))
		})
		m := a.newManagementAction()
		refresh := func() { ui.Refresh(providers) }
		m.status()
		queryPanel(func() {
			ui.Dynamic(func() {
				items := providers.Get().Items
				if len(items) == 0 {
					managementMuted("No discovery providers available.")
				}
				for _, provider := range items {
					label := string(provider.Provider)
					if label == "anilist" {
						label = "AniList"
					}
					managementCard(label, func() {
						status := managementState(provider.Enabled)
						if provider.RequiresKey {
							status += " · Key: " + provider.KeyPreview.Or("Not configured")
						} else {
							status += " · Public GraphQL"
						}
						if provider.FromEnv {
							status += " · From server environment"
						}
						managementMuted(status)
						ui.Show(a.isAdmin, func() {
							managementRow(func() {
								params := oas.UpsertDiscoveryProviderParams{Provider: provider.Provider}
								ui.Button(managementToggleLabel(provider.Enabled)).Disabled(m.busy).OnClick(func() {
									req := &oas.UpsertDiscoveryProviderRequest{Enabled: oas.NewOptBool(!provider.Enabled)}
									managementMutation(m, func(ctx context.Context) (*oas.DiscoveryProviderConfig, error) {
										return expect[*oas.DiscoveryProviderConfig](a.client.UpsertDiscoveryProvider(ctx, req, params))
									}, "Discovery provider updated", refresh)
								})
								ui.Button("Test Provider").Disabled(m.busy).OnClick(func() {
									managementRun(m, func(ctx context.Context) (*oas.DiscoveryProviderTestResponse, error) {
										return expect[*oas.DiscoveryProviderTestResponse](a.client.TestDiscoveryProvider(ctx, oas.TestDiscoveryProviderParams{Provider: provider.Provider}))
									}, func(result *oas.DiscoveryProviderTestResponse) {
										managementTestResult(m, result.Ok, result.Status, result.Message)
									})
								})
								if provider.RequiresKey {
									a.managementForm("Configure Provider", "Configure "+label, func(form *managementAction, close func()) {
										key := managementInput("API key", "", true)
										managementSubmit(form, close, "Save Key", func() bool { return managementTrim(key) != "" }, func() {
											req := &oas.UpsertDiscoveryProviderRequest{ApiKey: managementOptionalText(key)}
											managementMutation(form, func(ctx context.Context) (*oas.DiscoveryProviderConfig, error) {
												return expect[*oas.DiscoveryProviderConfig](a.client.UpsertDiscoveryProvider(ctx, req, params))
											}, "Discovery key saved", func() { close(); refresh() })
										})
									})
								}
							})
						})
					})
				}
			})
		})
	})
}

func (a *app) managementCatalogSync() {
	section("Local Discovery Catalog", func() {
		queryPanel(func() {
			status := managementLive(5*time.Second, func(ctx context.Context) (*oas.CatalogSyncStatus, error) {
				return expect[*oas.CatalogSyncStatus](a.client.GetCatalogSyncStatus(ctx))
			})
			m := a.newManagementAction()
			m.status()
			ui.Text(func() string {
				s := status.Get()
				state := "Idle"
				if s.Syncing {
					state = "Syncing"
				}
				return fmt.Sprintf("%s · %d titles · %d shelves · %d calendar entries · Last sync: %s", state, s.ItemCount, s.ShelfCount, s.CalendarCount, managementDate(s.LastSyncedAt.Value))
			})
			ui.Text(func() string {
				s := status.Get()
				return fmt.Sprintf("Epoch %s · Model %s · %d records applied · %s fetched", s.Epoch, s.Model, s.LastRecordsApplied, managementBytes(s.LastBytesFetched))
			})
			ui.Show(a.isAdmin, func() {
				ui.Button("Sync Catalog").Disabled(func() bool { s := status.Get(); return m.busy.Get() || s.Syncing }).OnClick(func() {
					managementEnqueue(m, func(ctx context.Context) (*oas.ScanTriggerResponse, error) {
						return expect[*oas.ScanTriggerResponse](a.client.TriggerCatalogSync(ctx))
					}, "Catalog sync", func() { ui.Refresh(status) })
				})
			})
		})
	})
}

const managementCustomEmbeddingModel = "Custom model ID"

var managementEmbeddingModels = []string{
	"embeddinggemma-300m",
	"qwen3-embedding-0.6b",
	"qwen3-embedding-4b",
	"nomic-embed-text",
	managementCustomEmbeddingModel,
}

func (a *app) managementEmbeddings() {
	section("Semantic Search Embeddings", func() {
		queryPanel(func() {
			status := managementLive(5*time.Second, func(ctx context.Context) (*oas.EmbeddingStatus, error) {
				return expect[*oas.EmbeddingStatus](a.client.GetEmbeddingStatus(ctx))
			})
			m := a.newManagementAction()
			refresh := func() { ui.Refresh(status) }
			m.status()
			ui.Text(func() string {
				s := status.Get()
				state := managementState(s.Enabled)
				if !s.Configured {
					state += " · Not configured"
				}
				if s.Indexing {
					state += " · Indexing"
				}
				if s.FromEnv {
					state += " · From server environment"
				}
				return fmt.Sprintf("%s · %d / %d titles indexed · Last run: %s", state, s.IndexedCount, s.TotalMediaCount, managementDate(s.LastRunAt.Value))
			})
			ui.Text(func() string {
				s := status.Get()
				return fmt.Sprintf("Model: %s · %d dimensions · API key: %s", s.Model, s.Dimensions, s.KeyPreview.Or("None"))
			})
			ui.Text(func() string { return status.Get().LastError.Or("") })
			ui.Show(a.isAdmin, func() {
				managementRow(func() {
					ui.Button(func() string { return managementToggleLabel(status.Get().Enabled) }).Disabled(m.busy).OnClick(func() {
						req := &oas.UpdateEmbeddingConfigRequest{Enabled: oas.NewOptBool(!status.Peek().Enabled)}
						managementMutation(m, func(ctx context.Context) (*oas.EmbeddingStatus, error) {
							return expect[*oas.EmbeddingStatus](a.client.UpdateEmbeddingConfig(ctx, req))
						}, "Embedding provider updated", refresh)
					})
					a.managementForm("Configure Embeddings", "Configure Embedding Provider", func(form *managementAction, close func()) {
						s := status.Peek()
						managementMuted("Use an OpenAI-compatible embedding endpoint. For example, Ollama or OpenAI.")
						endpoint := managementInput("Endpoint URL", s.EndpointUrl, false)
						initialModel := s.Model
						if !slices.Contains(managementEmbeddingModels, initialModel) {
							initialModel = managementCustomEmbeddingModel
						}
						preset := managementChoice("Embedding model", initialModel, managementEmbeddingModels)
						custom := ui.NewSignal(s.Model)
						ui.Show(func() bool { return preset.Get() == managementCustomEmbeddingModel }, func() {
							ui.Field("Custom model ID", func() { ui.TextInput(custom) })
						})
						selectedModel := func() string {
							if preset.Get() != managementCustomEmbeddingModel {
								return preset.Get()
							}
							return managementTrim(custom)
						}
						key := managementInput("New API key (leave blank to keep current)", "", true)
						managementSubmit(form, close, "Save Embedding Provider", func() bool {
							return managementWebURL(managementTrim(endpoint)) && selectedModel() != ""
						}, func() {
							req := &oas.UpdateEmbeddingConfigRequest{EndpointUrl: oas.NewOptString(managementTrim(endpoint)), Model: oas.NewOptString(selectedModel()), ApiKey: managementOptionalText(key), Enabled: oas.NewOptBool(true)}
							managementMutation(form, func(ctx context.Context) (*oas.EmbeddingStatus, error) {
								return expect[*oas.EmbeddingStatus](a.client.UpdateEmbeddingConfig(ctx, req))
							}, "Embedding provider saved", func() { close(); refresh() })
						})
					})
					ui.Button("Test Connection").Disabled(func() bool { return !status.Get().Configured || m.busy.Get() }).OnClick(func() {
						managementRun(m, func(ctx context.Context) (*oas.EmbeddingTestResponse, error) {
							return expect[*oas.EmbeddingTestResponse](a.client.TestEmbeddingProvider(ctx))
						}, func(result *oas.EmbeddingTestResponse) {
							managementTestResult(m, result.Ok, result.Status, result.Message)
							refresh()
						})
					})
					ui.Button("Rebuild Semantic Index").Disabled(func() bool {
						s := status.Get()
						return !s.Enabled || !s.Configured || s.Indexing || m.busy.Get()
					}).OnClick(func() {
						managementMutation(m, func(ctx context.Context) (*oas.EmbeddingStatus, error) {
							return expect[*oas.EmbeddingStatus](a.client.ReindexEmbeddings(ctx))
						}, "Semantic reindex started", refresh)
					})
				})
			})
		})
	})
}
