package main

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/divyam234/aether/gen/oas"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/google/uuid"
)

func catalogFromContinue(item oas.ContinueWatchingItem) catalogWatching {
	return catalogWatching{Media: item.Media, Episode: item.Episode, Progress: item.Progress}
}

func catalogFromNext(item oas.NextUpItem) catalogWatching {
	return catalogWatching{Media: item.Media, Episode: oas.NewOptEpisode(item.Episode)}
}

func catalogEpisodeLabel(e oas.Episode) string {
	return fmt.Sprintf("S%02d E%02d · %s", e.SeasonNumber, e.EpisodeNumber, e.Title)
}

func catalogPlayLabel(p oas.PlaybackProgress, otherwise string) string {
	if p.Completed {
		return "Play Again"
	}
	if p.PositionSeconds > 0 {
		return "Resume"
	}
	return otherwise
}

func (a *app) catalogMark(ctx context.Context, mediaID string, episode oas.OptUUID, played bool) error {
	_, err := expect[*oas.MarkPlayedNoContent](a.client.MarkPlayed(ctx, &oas.MarkPlayedRequest{MediaItemId: mediaID, EpisodeId: episode, Played: played}))
	if err == nil {
		a.invalidate()
	}
	return err
}

func (a *app) catalogContinue() {
	page("Continue Watching", "Resume in-progress movies and episodes synced across devices", func() {
		revision := ui.NewSignal(0)
		changed := func() { revision.Set(revision.Get() + 1) }
		ui.DynamicOn(revision.Get, func(int) {
			catalogViewQuery(a, "continue", func() oas.GetContinueWatchingParams { return oas.GetContinueWatchingParams{} }, catalogCall[*oas.ContinueWatchingResponse](a.client.GetContinueWatching), func(data *oas.ContinueWatchingResponse) {
				if len(data.Items) == 0 {
					section("In Progress", func() { catalogMessage("Nothing currently in progress. Start playing a title to resume it here.") })
					return
				}
				a.catalogWatchingRail("In Progress", "", catalogMap(data.Items, catalogFromContinue), true, changed)
			})
			catalogViewQuery(a, "next-up", func() oas.GetNextUpParams { return oas.GetNextUpParams{} }, catalogCall[*oas.NextUpResponse](a.client.GetNextUp), func(data *oas.NextUpResponse) {
				if len(data.Items) == 0 {
					section("Next Up", func() { catalogMessage("No episodes queued up yet.") })
					return
				}
				a.catalogWatchingRail("Next Up", "", catalogMap(data.Items, catalogFromNext), false, changed)
			})
		})
	})
}

// catalogWatchingRail matches HomePage.tsx Continue Watching (16:9 overlay card
// with bottom gradient + title/meta + accent progress bar) and Next Up (16:9
// still with top-left S01E01 tag + title/episode below).
func (a *app) catalogWatchingRail(title, link string, entries []catalogWatching, resume bool, changed func()) {
	if len(entries) == 0 {
		return
	}
	a.catalogRail(title, "", link, func() {
		for _, entry := range entries {
			item := entry
			m := catalogFromMedia(item.Media)
			episodeID, art := item.Progress.EpisodeId, firstCatalogText(m.BackdropURL, m.PosterURL)
			label := m.subtitleLine()
			epTag := ""
			if e, ok := item.Episode.Get(); ok {
				episodeID = oas.NewOptUUID(e.ID)
				epTag = fmt.Sprintf("S%02dE%02d", e.SeasonNumber, e.EpisodeNumber)
				label = fmt.Sprintf("%s · %s", epTag, e.Title)
				art = firstCatalogText(e.StillUrl.Value, art)
			}
			canPlay := episodeID.Set || m.Kind != "series"
			onOpen := func() {
				if canPlay {
					a.openPlayer(m.mediaID(), catalogUUID(episodeID), m.Title)
				} else {
					a.router.Push(m.detailPath())
				}
			}

			var pct float32
			minsLeft := ""
			if p := item.Progress; resume && p.DurationSeconds > 0 {
				pct = float32(min(1, max(0, p.PositionSeconds/p.DurationSeconds)))
				minsLeft = fmt.Sprintf("%dm left", max(0, int((p.DurationSeconds-p.PositionSeconds+59)/60)))
			}

			ui.Column().Style(style.Width(276), style.NoShrink(true), style.Gap(6)).Children(func() {
				if resume {
					// Continue Watching: 16:9 overlay card
					ui.ButtonBase().Label(m.Title).Style(
						style.Width(276), style.Height(156), style.NoShrink(true),
						style.Radius(16), style.Overflow(style.Clip),
						style.Background(surface), style.BorderWidth(1), style.BorderColor(line),
						style.Padding(0), style.Cursor(style.CursorPointer),
						style.Hover(style.BorderColor(lineHover), style.Scale(1.02)),
						style.Pressed(style.Scale(0.98)),
					).OnClick(onOpen).Children(func() {
						ui.Box().Style(style.Width(276), style.Height(156)).Children(func() {
							a.catalogArtRounded(art, m.Title, 276, 156, 16)
							ui.Box().Style(
								style.Position(style.Absolute), style.Insets(0), style.Width(style.Fill), style.Height(style.Fill),
								ui.GradientFill(ui.LinearGradient{Angle: 180, From: canvas.Alpha(0.05), To: canvas.Alpha(0.92)}),
							)
							if minsLeft != "" {
								ui.Row().Style(
									style.Position(style.Absolute), style.Top(10), style.Right(10),
									style.Padding(3, 8), style.Radius(999),
									style.Background(canvas.Alpha(0.75)), style.BorderWidth(1), style.BorderColor(line),
								).Children(func() {
									ui.Text(minsLeft).Style(style.FontSize(10), style.FontWeight(style.Semibold), style.TextColor(ink))
								})
							}
							ui.Column().Style(
								style.Position(style.Absolute), style.Left(12), style.Right(12), style.Bottom(12), style.Gap(3),
							).Children(func() {
								ui.Text(m.Title).Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(ink), style.SingleLine(true), style.Ellipsis("…"))
								if label != "" {
									ui.Text(label).Style(style.FontSize(11), style.TextColor(inkSecondary), style.SingleLine(true), style.Ellipsis("…"))
								}
								if pct > 0 {
									ui.Box().Style(
										style.Width(style.Fill), style.Height(3), style.Radius(999),
										style.Background(ink.Alpha(0.22)), style.Overflow(style.Clip), style.Margin(4, 0, 0, 0),
									).Children(func() {
										ui.Box().Style(style.Width(pct*252), style.Height(3), style.Radius(999), style.Background(style.Palette.Accent))
									})
								}
							})
						})
					})
				} else {
					// Next Up: 16:9 still with top-left S01E01 tag + caption underneath
					ui.ButtonBase().Label(m.Title).Style(
						style.Width(276), style.NoShrink(true),
						style.Direction(style.Vertical), style.Align(style.Start),
						style.Background(style.Transparent), style.Padding(0), style.Gap(7),
						style.Cursor(style.CursorPointer),
						style.Hover(style.Scale(1.02)), style.Pressed(style.Scale(0.98)),
					).OnClick(onOpen).Children(func() {
						ui.Box().Style(
							style.Width(276), style.Height(156), style.Radius(16), style.Overflow(style.Clip),
							style.Background(surface), style.BorderWidth(1), style.BorderColor(line),
						).Children(func() {
							a.catalogArtRounded(art, m.Title, 276, 156, 16)
							if epTag != "" {
								ui.Row().Style(
									style.Position(style.Absolute), style.Top(10), style.Left(10),
									style.Padding(3, 8), style.Radius(999),
									style.Background(canvas.Alpha(0.78)), style.BorderWidth(1), style.BorderColor(line),
								).Children(func() {
									ui.Text(epTag).Style(style.FontSize(10), style.FontWeight(style.Bold), style.TextColor(ink))
								})
							}
						})
						ui.Column().Style(style.Width(style.Fill), style.Padding(0, 2), style.Gap(2)).Children(func() {
							ui.Text(m.Title).Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(ink), style.SingleLine(true), style.Ellipsis("…"))
							if label != "" {
								ui.Text(label).Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true), style.Ellipsis("…"))
							}
						})
					})
				}

				// On /continue page (changed != nil), show subtle Details / Mark watched pills
				if changed != nil {
					busy, notice, run := catalogAction()
					ui.Row().Style(style.Align(style.Center), style.Gap(6)).Children(func() {
						ui.ButtonBase().Label("Details").Style(
							style.Padding(4, 10), style.Radius(999), style.Background(surfaceSubtle),
							style.BorderWidth(1), style.BorderColor(line), style.Cursor(style.CursorPointer),
							style.Hover(style.BorderColor(lineStrong)),
						).OnClick(func() { a.router.Push(m.detailPath()) }).Children(func() {
							ui.Text("Details").Style(style.FontSize(11), style.FontWeight(style.Medium), style.TextColor(inkSecondary))
						})
						if resume {
							ui.ButtonBase().Label("Mark watched").Disabled(busy).Style(
								style.Padding(4, 10), style.Radius(999), style.Background(surfaceSubtle),
								style.BorderWidth(1), style.BorderColor(line), style.Cursor(style.CursorPointer),
								style.Hover(style.BorderColor(lineStrong)),
							).OnClick(func() {
								run(func(ctx context.Context) error { return a.catalogMark(ctx, m.mediaID(), episodeID, true) }, changed)
							}).Children(func() {
								ui.Text("Mark watched").Style(style.FontSize(11), style.FontWeight(style.Medium), style.TextColor(muted))
							})
						}
					})
					catalogNotice(notice)
				}
			})
		}
	})
}

func (a *app) catalogDetail(id string) {
	pageFullBleed(func() {
		revision, seasonNum := ui.NewSignal(0), ui.NewSignal("")
		changed := func() { revision.Set(revision.Get() + 1) }
		backBtn := func() {
			aetherButton(btnGlass, "Back", iconArrowLeft, func() {
				if a.router.CanGoBack() {
					a.router.Back()
				} else {
					a.router.Replace("/")
				}
			})
		}

		ui.DynamicOn(revision.Get, func(int) {
			catalogViewQuery(a, "media-detail", func() oas.GetMediaDetailParams { return oas.GetMediaDetailParams{MediaId: id} }, catalogCall[*oas.MediaDetail](a.client.GetMediaDetail), func(detail *oas.MediaDetail) {
				m := catalogFromMedia(detail.Item)
				kicker := "Movie"
				if m.Kind == "series" {
					kicker = fmt.Sprintf("Series · %d Seasons", len(detail.Seasons))
					if len(detail.Seasons) == 1 {
						kicker = "Series · 1 Season"
					}
				}

				a.catalogFullBleedHero(m, kicker, 480, true, backBtn, func() {
					if m.Kind == "series" {
						if ep, ok := catalogHeroEpisode(detail.Seasons); ok {
							playLabel := fmt.Sprintf("%s S%02dE%02d", catalogPlayLabel(ep.Progress.Value, "Play"), ep.SeasonNumber, ep.EpisodeNumber)
							aetherButton(btnAccent, playLabel, iconPlay, func() { a.openPlayer(id, uuid.UUID(ep.ID).String(), m.Title) })
						}
					} else {
						aetherButton(btnAccent, catalogPlayLabel(detail.Progress.Value, "Play Now"), iconPlay, func() { a.openPlayer(id, "", m.Title) })
						a.catalogWatchedButton(id, oas.OptUUID{}, detail.Progress.Value.Completed, changed)
					}
					a.catalogMembership(id, m)
					if a.isAdmin() && !strings.HasPrefix(id, "tmdb:") {
						a.catalogRefreshMetadata(id)
						a.catalogIdentify(id, m)
						a.catalogDeleteMedia(id, m)
					}
				}, nil)

				ui.Column().Style(style.Width(style.Fill), style.Padding(28, 40, 56, 40), style.Gap(32)).Children(func() {
					a.catalogMetadata(m, detail)
					if m.Kind == "series" {
						a.catalogSeasons(id, m, detail.Seasons, seasonNum, changed)
					}
					a.catalogCast(detail.Credits)
					if len(detail.Videos) > 0 {
						a.catalogVideos(detail.Videos)
					}
				})
			})
		})

		ui.Column().Style(style.Width(style.Fill), style.Padding(0, 40, 56, 40)).Children(func() {
			catalogViewQuery(a, "similar", func() oas.GetSimilarMediaParams {
				return oas.GetSimilarMediaParams{MediaId: id, Limit: oas.NewOptInt32(12)}
			}, catalogCall[*oas.MediaListResponse](a.client.GetSimilarMedia), func(data *oas.MediaListResponse) {
				a.catalogPosterRail("More Like This", "", "", catalogMap(data.Items, catalogFromMedia))
			})
		})
	})
}

func (a *app) catalogHeroPlayButton(m catalogMedia) {
	id := m.mediaID()
	if m.Kind != "series" {
		aetherButton(btnAccent, "Play Now", iconPlay, func() { a.openPlayer(id, "", m.Title) })
		return
	}
	busy, notice, run := catalogAction()
	aetherButton(btnAccent, "Play Now", iconPlay, func() {
		if busy.Get() {
			return
		}
		from := a.router.Location()
		var episode oas.Episode
		run(func(ctx context.Context) error {
			detail, err := expect[*oas.MediaDetail](a.client.GetMediaDetail(ctx, oas.GetMediaDetailParams{MediaId: id}))
			if err != nil {
				return err
			}
			ep, ok := catalogHeroEpisode(detail.Seasons)
			if !ok {
				return fmt.Errorf("No episodes available")
			}
			episode = ep
			return nil
		}, func() {
			if a.router.Location() == from {
				a.openPlayer(id, uuid.UUID(episode.ID).String(), m.Title)
			}
		})
	})
	catalogNotice(notice)
}

func (a *app) catalogQuickPlay(m catalogMedia) {
	id := m.mediaID()
	if m.Kind != "series" {
		aetherButton(btnAccent, "Play", iconPlay, func() { a.openPlayer(id, "", m.Title) })
		return
	}
	busy, notice, run := catalogAction()
	aetherButton(btnAccent, "Play", iconPlay, func() {
		if busy.Get() {
			return
		}
		from := a.router.Location()
		var episode oas.Episode
		run(func(ctx context.Context) error {
			detail, err := expect[*oas.MediaDetail](a.client.GetMediaDetail(ctx, oas.GetMediaDetailParams{MediaId: id}))
			if err != nil {
				return err
			}
			ep, ok := catalogHeroEpisode(detail.Seasons)
			if !ok {
				return fmt.Errorf("No episodes available")
			}
			episode = ep
			return nil
		}, func() {
			if a.router.Location() == from {
				a.openPlayer(id, uuid.UUID(episode.ID).String(), m.Title)
			}
		})
	})
	catalogNotice(notice)
}

func (a *app) catalogWatchedButton(id string, episode oas.OptUUID, watched bool, changed func()) {
	busy, notice, run := catalogAction()
	label := "Mark Watched"
	if watched {
		label = "Watched"
	}
	aetherButton(btnGlass, label, iconCheck, func() {
		if busy.Get() {
			return
		}
		run(func(ctx context.Context) error { return a.catalogMark(ctx, id, episode, !watched) }, changed)
	})
	catalogNotice(notice)
}

func (a *app) catalogRefreshMetadata(id string) {
	busy, notice, run := catalogAction()
	aetherButton(btnGlass, "Refresh", iconRefresh, func() {
		if busy.Get() {
			return
		}
		run(func(ctx context.Context) error {
			_, err := expect[*oas.ScanTriggerResponse](a.client.RefreshMedia(ctx, oas.RefreshMediaParams{MediaId: id}))
			if err == nil {
				a.invalidate()
			}
			return err
		}, func() { notice.Set("Metadata refresh queued.") })
	})
	catalogNotice(notice)
}

func (a *app) catalogIdentify(id string, m catalogMedia) {
	open := ui.NewSignal(false)
	aetherButton(btnGlass, "Identify", iconSearch, func() { open.Set(true) })
	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(
			style.Width(440), style.MaxWidth(style.Fill), style.Padding(24), style.Gap(12),
			style.Radius(20), style.Background(surface), style.BorderWidth(1), style.BorderColor(lineStrong),
		).Children(func() {
			input, method := ui.NewSignal(""), ui.NewSignal("query")
			busy, notice, run := catalogAction()
			ui.Text("Identify "+m.Title).Style(style.FontSize(18), style.FontWeight(style.Bold), style.TextColor(ink))
			catalogSelect(method, "Identify using", []catalogOption{{"query", "Title"}, {"tmdb", "TMDB ID"}, {"imdb", "IMDb ID"}, {"tvdb", "TVDB ID"}, {"anilist", "AniList ID"}})
			ui.TextInput(input).Placeholder("Enter a title or ID").Label("Title or external ID").Style(style.Background(canvas), style.Radius(12), style.BorderWidth(1), style.BorderColor(line))
			catalogNotice(notice)
			catalogRow(func() {
				aetherButton(btnGhost, "Close", nil, func() { open.Set(false) })
				aetherButton(btnAccent, "Identify", nil, func() {
					if busy.Get() || strings.TrimSpace(input.Get()) == "" {
						return
					}
					value := catalogString(strings.TrimSpace(input.Get()))
					var request oas.IdentifyMediaRequest
					switch method.Get() {
					case "tmdb":
						request.TmdbId = value
					case "imdb":
						request.ImdbId = value
					case "tvdb":
						request.TvdbId = value
					case "anilist":
						request.AnilistId = value
					default:
						request.Query = value
					}
					run(func(ctx context.Context) error {
						_, err := expect[*oas.ScanTriggerResponse](a.client.IdentifyMedia(ctx, &request, oas.IdentifyMediaParams{MediaId: id}))
						if err == nil {
							a.invalidate()
						}
						return err
					}, func() { notice.Set("Metadata identification queued.") })
				})
			})
		})
	})
}

func (a *app) catalogDeleteMedia(id string, m catalogMedia) {
	open := ui.NewSignal(false)
	aetherButton(btnDanger, "Delete", iconTrash, func() { open.Set(true) })
	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(
			style.Width(440), style.MaxWidth(style.Fill), style.Padding(24), style.Gap(12),
			style.Radius(20), style.Background(surface), style.BorderWidth(1), style.BorderColor(lineStrong),
		).Children(func() {
			busy, notice, run := catalogAction()
			ui.Text("Delete "+m.Title+"?").Style(style.FontWeight(style.Bold), style.FontSize(18), style.TextColor(ink))
			catalogMessage("This removes the title from the library. Your media files are not deleted.")
			catalogNotice(notice)
			catalogRow(func() {
				aetherButton(btnGhost, "Cancel", nil, func() { open.Set(false) })
				aetherButton(btnDanger, "Delete Title", iconTrash, func() {
					if busy.Get() {
						return
					}
					run(func(ctx context.Context) error {
						_, err := expect[*oas.DeleteMediaItemNoContent](a.client.DeleteMediaItem(ctx, oas.DeleteMediaItemParams{MediaId: id}))
						if err == nil {
							a.invalidate()
						}
						return err
					}, func() {
						open.Set(false)
						a.router.Replace("/library")
					})
				})
			})
		})
	})
}

func (a *app) catalogMetadata(m catalogMedia, detail *oas.MediaDetail) {
	var facts []string
	if m.OriginalTitle != "" && !strings.EqualFold(m.Title, m.OriginalTitle) {
		facts = append(facts, "Original: "+m.OriginalTitle)
	}
	if detail.Status.Set && detail.Status.Value != "" {
		facts = append(facts, detail.Status.Value)
	}
	if detail.OriginalLanguage.Set && detail.OriginalLanguage.Value != "" {
		facts = append(facts, strings.ToUpper(detail.OriginalLanguage.Value))
	}
	if len(detail.Creators) > 0 {
		facts = append(facts, "Created by "+strings.Join(detail.Creators, ", "))
	}
	studios := detail.Networks
	if len(studios) == 0 {
		studios = m.Studios
	}
	if len(studios) > 0 {
		facts = append(facts, strings.Join(studios[:min(3, len(studios))], " · "))
	}
	if len(facts) == 0 {
		return
	}
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(8)).Children(func() {
		for _, f := range facts {
			aetherBadge(f, badgeNeutral)
		}
	})
}

func catalogHeroEpisode(seasons []oas.Season) (oas.Episode, bool) {
	var first, next, inProgress oas.Episode
	var haveFirst, haveNext, haveProgress bool
	for _, s := range seasons {
		for _, e := range s.Episodes {
			if !haveFirst {
				first, haveFirst = e, true
			}
			p := e.Progress.Value
			if p.Completed {
				haveNext = false
				continue
			}
			if !haveNext {
				next, haveNext = e, true
			}
			if p.PositionSeconds > 10 && (!haveProgress || p.UpdatedAt.After(inProgress.Progress.Value.UpdatedAt)) {
				inProgress, haveProgress = e, true
			}
		}
	}
	if haveProgress {
		return inProgress, true
	}
	if haveNext {
		return next, true
	}
	return first, haveFirst
}

func (a *app) catalogSeasons(id string, media catalogMedia, seasons []oas.Season, selected *ui.Signal[string], changed func()) {
	section("Episodes", func() {
		if len(seasons) == 0 {
			catalogMessage("No episodes are available for this series.")
			return
		}
		if len(seasons) > 1 {
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(8)).Children(func() {
				for i, s := range seasons {
					key := ""
					if i != 0 {
						key = strconv.Itoa(int(s.SeasonNumber))
					}
					k := key
					label := firstCatalogText(s.Title, fmt.Sprintf("Season %d", s.SeasonNumber))
					aetherFilterPill(label, func() bool { return selected.Get() == k }, func() { selected.Set(k) })
				}
			})
		}
		ui.DynamicOn(selected.Get, func(key string) {
			s := seasons[0]
			for _, season := range seasons {
				if strconv.Itoa(int(season.SeasonNumber)) == key {
					s = season
					break
				}
			}
			if s.Overview.Set && s.Overview.Value != "" {
				catalogMessage(s.Overview.Value)
			}
			if len(s.Episodes) == 0 {
				catalogMessage("No episodes are available in this season.")
				return
			}
			ui.Column().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
				for _, ep := range s.Episodes {
					e := ep
					art := firstCatalogText(e.StillUrl.Value, media.BackdropURL)
					var metadata []string
					if e.RuntimeSeconds.Value > 0 {
						metadata = append(metadata, fmt.Sprintf("%d min", e.RuntimeSeconds.Value/60))
					}
					if e.AirDate.Set {
						metadata = append(metadata, e.AirDate.Value)
					}
					if len(e.Files) > 0 {
						f := e.Files[0]
						art = firstCatalogText(e.StillUrl.Value, f.ThumbnailUrl.Value, media.BackdropURL)
						if f.Resolution.Set {
							metadata = append(metadata, f.Resolution.Value)
						}
						if f.HdrFormat.Set {
							metadata = append(metadata, f.HdrFormat.Value)
						}
					}
					ui.Row().Style(
						style.Width(style.Fill), style.Align(style.Center), style.Wrap(true), style.Gap(16),
						style.Padding(12), style.Radius(16),
						style.Background(surface), style.BorderWidth(1), style.BorderColor(line),
						style.Hover(style.BorderColor(lineStrong)),
					).Children(func() {
						ui.Box().Style(style.Width(196), style.Height(110), style.NoShrink(true), style.Radius(12), style.Overflow(style.Clip)).Children(func() {
							a.catalogArtRounded(art, e.Title, 196, 110, 12)
							if p := e.Progress.Value; !p.Completed && p.PositionSeconds > 0 && p.DurationSeconds > 0 {
								pct := float32(min(1, max(0, p.PositionSeconds/p.DurationSeconds)))
								ui.Box().Style(
									style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Height(3),
									style.Background(canvas.Alpha(0.7)),
								).Children(func() {
									ui.Box().Style(style.Width(pct*196), style.Height(3), style.Background(style.Palette.Accent))
								})
							}
						})
						ui.Column().Style(style.Grow(1), style.MinWidth(200), style.Gap(4)).Children(func() {
							ui.Text(catalogEpisodeLabel(e)).Style(style.FontSize(14), style.FontWeight(style.Bold), style.TextColor(ink))
							if len(metadata) > 0 {
								ui.Text(strings.Join(metadata, " · ")).Style(style.TextColor(inkSubtle), style.FontSize(11))
							}
							if e.Overview.Set {
								ui.Text(e.Overview.Value).Style(style.FontSize(12), style.TextColor(muted), style.MaxLines(2), style.Ellipsis("…"))
							}
						})
						ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
							aetherButton(btnAccent, catalogPlayLabel(e.Progress.Value, "Play"), iconPlay, func() { a.openPlayer(id, uuid.UUID(e.ID).String(), media.Title) })
							a.catalogWatchedButton(id, oas.NewOptUUID(e.ID), e.Progress.Value.Completed, changed)
						})
					})
				}
			})
		})
	})
}

func (a *app) catalogCast(credits []oas.MediaCredit) {
	if len(credits) == 0 {
		return
	}
	ordered := slices.Clone(credits)
	slices.SortStableFunc(ordered, func(a, b oas.MediaCredit) int { return int(a.Order - b.Order) })
	a.catalogRail("Cast & Crew", "", "", func() {
		for _, credit := range ordered {
			c := credit
			p := c.Person
			hasProfile := uuid.UUID(p.ID) != uuid.NewSHA1(uuid.NameSpaceURL, []byte("person:"+p.Name))
			if hasProfile {
				a.catalogPersonCard(p, firstCatalogText(c.CharacterName.Value, c.Role))
			} else {
				ui.Column().Style(style.Width(124), style.NoShrink(true), style.Gap(6)).Children(func() {
					ui.Box().Style(style.Width(124), style.Height(160), style.Radius(14), style.Overflow(style.Clip), style.BorderWidth(1), style.BorderColor(line)).Children(func() {
						a.catalogArtRounded(p.ProfileUrl.Value, p.Name, 124, 160, 14)
					})
					ui.Text(p.Name).Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(ink), style.SingleLine(true), style.Ellipsis("…"))
					ui.Text(firstCatalogText(c.CharacterName.Value, c.Role)).Style(style.FontSize(10), style.TextColor(muted), style.SingleLine(true), style.Ellipsis("…"))
				})
			}
		}
	})
}

func (a *app) catalogPersonCard(p oas.Person, role string) {
	open := ui.NewSignal(false)
	ui.ButtonBase().Label(p.Name).Style(
		style.Width(124), style.NoShrink(true), style.Direction(style.Vertical), style.Align(style.Start),
		style.Background(style.Transparent), style.Padding(0), style.Gap(6),
		style.Cursor(style.CursorPointer), style.Hover(style.Scale(1.02)), style.Pressed(style.Scale(0.98)),
	).OnClick(func() { open.Set(true) }).Children(func() {
		ui.Box().Style(style.Width(124), style.Height(160), style.Radius(14), style.Overflow(style.Clip), style.BorderWidth(1), style.BorderColor(line)).Children(func() {
			a.catalogArtRounded(p.ProfileUrl.Value, p.Name, 124, 160, 14)
		})
		ui.Text(p.Name).Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(ink), style.SingleLine(true), style.Ellipsis("…"))
		ui.Text(role).Style(style.FontSize(10), style.TextColor(muted), style.SingleLine(true), style.Ellipsis("…"))
	})

	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(
			style.Width(690), style.Height(580), style.MaxWidth(style.Fill), style.MaxHeight(style.Fill),
			style.Padding(24), style.Gap(14), style.Radius(20),
			style.Background(surface), style.BorderWidth(1), style.BorderColor(lineStrong),
		).Children(func() {
			catalogRow(func() {
				ui.Text(p.Name).Style(style.FontSize(22), style.FontWeight(style.Bold), style.TextColor(ink), style.Grow(1))
				aetherButton(btnGhost, "Close", nil, func() { open.Set(false) })
			})
			ui.ScrollView().ScrollbarAxes(false, true).Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(16)).Children(func() {
					catalogViewQuery(a, "person", func() oas.GetPersonDetailParams { return oas.GetPersonDetailParams{PersonId: p.ID} }, catalogCall[*oas.PersonDetailResponse](a.client.GetPersonDetail), func(data *oas.PersonDetailResponse) {
						catalogRow(func() {
							a.catalogArtRounded(data.Person.ProfileUrl.Value, p.Name, 112, 142, 14)
							ui.Text(data.Person.Bio.Or("No biography available.")).Style(style.Grow(1), style.MinWidth(150), style.FontSize(13), style.TextColor(inkSecondary))
						})
						section("Filmography", func() {
							a.catalogGrid(catalogMap(data.Credits, catalogFromMedia), "No credits in your library.")
						})
					})
				})
			})
		})
	})
}

func (a *app) catalogVideos(videos []oas.MediaVideo) {
	links := make([]oas.MediaVideo, 0, len(videos))
	for _, video := range videos {
		if strings.EqualFold(video.Site, "YouTube") && video.Key != "" {
			links = append(links, video)
		}
	}
	if len(links) == 0 {
		return
	}
	section("Trailers & Extras", func() {
		view := ui.Current()
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(8)).Children(func() {
			for _, video := range links {
				v := video
				target := catalogURL("https://www.youtube.com/watch", "v", v.Key)
				aetherButton(btnSurface, firstCatalogText(v.Name, v.Type, "Watch Trailer"), iconPlay, func() {
					view.OpenURLThen(target, func(error) {})
				})
			}
		})
	})
}
