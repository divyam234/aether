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
		return "Play again"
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

func (a *app) catalogWatchingRail(title, link string, entries []catalogWatching, resume bool, changed func()) {
	if len(entries) == 0 {
		return
	}
	a.catalogRail(title, "", link, func() {
		for _, entry := range entries {
			m := catalogFromMedia(entry.Media)
			episodeID, art := entry.Progress.EpisodeId, firstCatalogText(m.BackdropURL, m.PosterURL)
			label := m.meta()
			if e, ok := entry.Episode.Get(); ok {
				episodeID = oas.NewOptUUID(e.ID)
				label = catalogEpisodeLabel(e)
				art = firstCatalogText(e.StillUrl.Value, art)
			}
			ui.Column().Style(style.Width(260), style.NoShrink(true), style.Background(surface), style.Radius(12), style.Padding(10), style.Gap(8)).Children(func() {
				a.catalogArt(art, m.Title, 240, 135)
				ui.Button(m.Title).OnClick(func() { a.router.Push(m.detailPath()) }).Style(style.MaxWidth(style.Fill))
				ui.Text(label).Style(style.TextColor(muted), style.MaxLines(1), style.Ellipsis("…"))
				if p := entry.Progress; resume && p.DurationSeconds > 0 {
					ui.ProgressBar(float32(min(1, max(0, p.PositionSeconds/p.DurationSeconds)))).Label("Playback progress").Style(style.Width(style.Fill))
					catalogMessage(fmt.Sprintf("%d min left", max(0, int((p.DurationSeconds-p.PositionSeconds+59)/60))))
				}
				busy, notice, run := catalogAction()
				catalogRow(func() {
					if episodeID.Set || m.Kind != "series" {
						play := "Play"
						if resume {
							play = "Resume"
						}
						ui.PrimaryButton(play).OnClick(func() { a.openPlayer(m.mediaID(), catalogUUID(episodeID), m.Title) })
					}
					if resume && changed != nil {
						ui.Button("Mark watched").Disabled(busy).OnClick(func() {
							run(func(ctx context.Context) error { return a.catalogMark(ctx, m.mediaID(), episodeID, true) }, changed)
						})
					}
				})
				catalogNotice(notice)
			})
		}
	})
}

func (a *app) catalogDetail(id string) {
	page("", "", func() {
		ui.Button("‹ Back").OnClick(func() {
			if a.router.CanGoBack() {
				a.router.Back()
			} else {
				a.router.Replace("/")
			}
		}).Style(style.AlignSelf(style.Start))
		revision, seasonNum := ui.NewSignal(0), ui.NewSignal("")
		changed := func() { revision.Set(revision.Get() + 1) }
		ui.DynamicOn(revision.Get, func(int) {
			catalogViewQuery(a, "media-detail", func() oas.GetMediaDetailParams { return oas.GetMediaDetailParams{MediaId: id} }, catalogCall[*oas.MediaDetail](a.client.GetMediaDetail), func(detail *oas.MediaDetail) {
				m := catalogFromMedia(detail.Item)
				if m.Kind == "series" {
					a.catalogSeriesHero(id, m, detail.Seasons)
				} else {
					a.catalogHero(m, "Movie", true, func() {
						ui.PrimaryButton(catalogPlayLabel(detail.Progress.Value, "Play")).OnClick(func() { a.openPlayer(id, "", m.Title) })
						a.catalogWatchedButton(id, oas.OptUUID{}, detail.Progress.Value.Completed, changed)
					})
				}
				catalogRow(func() {
					a.catalogMembership(id, m)
					if a.isAdmin() && !strings.HasPrefix(id, "tmdb:") {
						a.catalogRefreshMetadata(id)
						a.catalogIdentify(id, m)
						a.catalogDeleteMedia(id, m)
					}
				})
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
		catalogViewQuery(a, "similar", func() oas.GetSimilarMediaParams {
			return oas.GetSimilarMediaParams{MediaId: id, Limit: oas.NewOptInt32(12)}
		}, catalogCall[*oas.MediaListResponse](a.client.GetSimilarMedia), func(data *oas.MediaListResponse) {
			a.catalogPosterRail("More Like This", "", "", catalogMap(data.Items, catalogFromMedia))
		})
	})
}

func (a *app) catalogQuickPlay(m catalogMedia) {
	id := m.mediaID()
	if m.Kind != "series" {
		ui.Button("Play").Label("Play " + m.Title).OnClick(func() { a.openPlayer(id, "", m.Title) })
		return
	}
	busy, notice, run := catalogAction()
	ui.Button(func() string {
		if busy.Get() {
			return "Finding episode…"
		}
		return "Play"
	}).Label("Play " + m.Title).Disabled(busy).OnClick(func() {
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
	label := "Mark watched"
	if watched {
		label = "Mark unwatched"
	}
	ui.Button(label).Disabled(busy).OnClick(func() {
		run(func(ctx context.Context) error { return a.catalogMark(ctx, id, episode, !watched) }, changed)
	})
	catalogNotice(notice)
}

func (a *app) catalogRefreshMetadata(id string) {
	busy, notice, run := catalogAction()
	ui.Button("Refresh metadata").Disabled(busy).OnClick(func() {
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
	ui.Button("Identify").OnClick(func() { open.Set(true) })
	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(style.Width(440), style.MaxWidth(style.Fill), style.Padding(20), style.Gap(12)).Children(func() {
			input, method := ui.NewSignal(""), ui.NewSignal("query")
			busy, notice, run := catalogAction()
			ui.Text("Identify "+m.Title).Style(style.FontSize(20), style.FontWeight(style.Bold))
			catalogSelect(method, "Identify using", []catalogOption{{"query", "Title"}, {"tmdb", "TMDB ID"}, {"imdb", "IMDb ID"}, {"tvdb", "TVDB ID"}, {"anilist", "AniList ID"}})
			ui.TextInput(input).Placeholder("Enter a title or ID").Label("Title or external ID")
			catalogNotice(notice)
			catalogRow(func() {
				ui.Button("Close").OnClick(func() { open.Set(false) })
				ui.PrimaryButton("Identify").Disabled(func() bool { return busy.Get() || strings.TrimSpace(input.Get()) == "" }).OnClick(func() {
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
	ui.Button("Delete title").OnClick(func() { open.Set(true) })
	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(style.Width(440), style.MaxWidth(style.Fill), style.Padding(20), style.Gap(12)).Children(func() {
			busy, notice, run := catalogAction()
			ui.Text("Delete "+m.Title+"?").Style(style.FontWeight(style.Bold), style.FontSize(20))
			catalogMessage("This removes the title from the library. Your media files are not deleted.")
			catalogNotice(notice)
			catalogRow(func() {
				ui.Button("Cancel").OnClick(func() { open.Set(false) })
				ui.Button("Delete title").Disabled(busy).OnClick(func() {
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
	section("About", func() {
		if m.Tagline != "" {
			ui.Text(m.Tagline).Style(style.FontWeight(style.Semibold))
		}
		if m.Overview != "" {
			ui.Text(m.Overview).Style(style.MaxWidth(780))
		}
		var parts []string
		if m.OriginalTitle != "" && !strings.EqualFold(m.Title, m.OriginalTitle) {
			parts = append(parts, m.OriginalTitle)
		}
		if m.RuntimeSeconds > 0 {
			parts = append(parts, fmt.Sprintf("%d min", m.RuntimeSeconds/60))
		}
		if detail.Status.Set {
			parts = append(parts, detail.Status.Value)
		}
		if detail.OriginalLanguage.Set {
			parts = append(parts, strings.ToUpper(detail.OriginalLanguage.Value))
		}
		if len(parts) != 0 {
			catalogMessage(strings.Join(parts, " · "))
		}
		if len(m.Genres) > 0 {
			catalogMessage(strings.Join(m.Genres, " · "))
		}
		if len(detail.Creators) > 0 {
			catalogMessage("Created by " + strings.Join(detail.Creators, ", "))
		}
		studios := detail.Networks
		if len(studios) == 0 {
			studios = m.Studios
		}
		if len(studios) > 0 {
			catalogMessage(strings.Join(studios, " · "))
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

func (a *app) catalogSeriesHero(id string, m catalogMedia, seasons []oas.Season) {
	label := fmt.Sprintf("Series · %d seasons", len(seasons))
	if len(seasons) == 1 {
		label = "Series · 1 season"
	}
	a.catalogHero(m, label, true, func() {
		if ep, ok := catalogHeroEpisode(seasons); ok {
			label := fmt.Sprintf("%s S%02d E%02d", catalogPlayLabel(ep.Progress.Value, "Play"), ep.SeasonNumber, ep.EpisodeNumber)
			ui.PrimaryButton(label).OnClick(func() { a.openPlayer(id, uuid.UUID(ep.ID).String(), m.Title) })
		}
	})
}

func (a *app) catalogSeasons(id string, media catalogMedia, seasons []oas.Season, selected *ui.Signal[string], changed func()) {
	section("Episodes", func() {
		if len(seasons) == 0 {
			catalogMessage("No episodes are available for this series.")
			return
		}
		options := make([]catalogOption, 0, len(seasons))
		for i, s := range seasons {
			key := ""
			if i != 0 {
				key = strconv.Itoa(int(s.SeasonNumber))
			}
			options = append(options, catalogOption{key, firstCatalogText(s.Title, fmt.Sprintf("Season %d", s.SeasonNumber))})
		}
		if len(seasons) > 1 {
			catalogSelect(selected, "Select season", options)
		}
		ui.DynamicOn(selected.Get, func(key string) {
			s := seasons[0]
			for _, season := range seasons {
				if strconv.Itoa(int(season.SeasonNumber)) == key {
					s = season
					break
				}
			}
			if s.Overview.Set {
				catalogMessage(s.Overview.Value)
			}
			if len(s.Episodes) == 0 {
				catalogMessage("No episodes are available in this season.")
				return
			}
			ui.Column().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
				for _, e := range s.Episodes {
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
					catalogRow(func() {
						a.catalogArt(art, e.Title, 150, 84)
						ui.Column().Style(style.Grow(1), style.MinWidth(150), style.Gap(5)).Children(func() {
							ui.Text(catalogEpisodeLabel(e)).Style(style.FontWeight(style.Semibold))
							if len(metadata) > 0 {
								ui.Text(strings.Join(metadata, " · ")).Style(style.TextColor(muted), style.FontSize(12))
							}
							if e.Overview.Set {
								ui.Text(e.Overview.Value).Style(style.TextColor(muted), style.MaxLines(2), style.Ellipsis("…"))
							}
							if p := e.Progress.Value; !p.Completed && p.PositionSeconds > 0 && p.DurationSeconds > 0 {
								ui.ProgressBar(float32(min(1, p.PositionSeconds/p.DurationSeconds))).Label("Episode progress").Style(style.Width(110))
							}
						})
						ui.PrimaryButton(catalogPlayLabel(e.Progress.Value, "Play")).OnClick(func() { a.openPlayer(id, uuid.UUID(e.ID).String(), media.Title) })
						a.catalogWatchedButton(id, oas.NewOptUUID(e.ID), e.Progress.Value.Completed, changed)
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
			p := credit.Person
			ui.Column().Style(style.Width(112), style.NoShrink(true), style.Gap(5)).Children(func() {
				a.catalogArt(p.ProfileUrl.Value, p.Name, 112, 142)
				if uuid.UUID(p.ID) != uuid.NewSHA1(uuid.NameSpaceURL, []byte("person:"+p.Name)) {
					a.catalogPerson(p)
				} else {
					ui.Text(p.Name).Style(style.FontWeight(style.Semibold), style.MaxLines(2), style.Ellipsis("…"))
				}
				ui.Text(firstCatalogText(credit.CharacterName.Value, credit.Role)).Style(style.TextColor(muted), style.MaxLines(2), style.Ellipsis("…"))
			})
		}
	})
}

func (a *app) catalogPerson(p oas.Person) {
	open := ui.NewSignal(false)
	ui.Button(p.Name).OnClick(func() { open.Set(true) }).Style(style.MaxWidth(style.Fill))
	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(style.Width(690), style.Height(580), style.MaxWidth(style.Fill), style.MaxHeight(style.Fill), style.Padding(16), style.Gap(10)).Children(func() {
			catalogRow(func() {
				ui.Text(p.Name).Style(style.FontSize(23), style.FontWeight(style.Bold), style.Grow(1))
				ui.Button("Close").OnClick(func() { open.Set(false) })
			})
			ui.ScrollView().Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(16)).Children(func() {
					catalogViewQuery(a, "person", func() oas.GetPersonDetailParams { return oas.GetPersonDetailParams{PersonId: p.ID} }, catalogCall[*oas.PersonDetailResponse](a.client.GetPersonDetail), func(data *oas.PersonDetailResponse) {
						catalogRow(func() {
							a.catalogArt(data.Person.ProfileUrl.Value, p.Name, 112, 142)
							ui.Text(data.Person.Bio.Or("No biography available.")).Style(style.Grow(1), style.MinWidth(150))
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
		catalogRow(func() {
			for _, video := range links {
				ui.Link(firstCatalogText(video.Name, video.Type, "Watch video"), catalogURL("https://www.youtube.com/watch", "v", video.Key))
			}
		})
	})
}
