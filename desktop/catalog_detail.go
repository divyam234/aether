package main

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/divyam234/aether/gen/oas"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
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
	if p.PositionSeconds > 10 {
		return "Resume"
	}
	return otherwise
}

func formatVoteCount(count int32) string {
	if count <= 0 {
		return ""
	}
	if count >= 1000 {
		s := fmt.Sprintf("%.1f", float64(count)/1000.0)
		return strings.TrimSuffix(s, ".0") + "k"
	}
	return strconv.Itoa(int(count))
}

func formatRuntime(sec int32) string {
	if sec <= 0 {
		return ""
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	if h > 0 {
		return fmt.Sprintf("%dh %dm", h, m)
	}
	return fmt.Sprintf("%dm", m)
}

var languageNames = map[string]string{
	"en": "English", "ja": "Japanese", "ko": "Korean", "fr": "French",
	"es": "Spanish", "de": "German", "it": "Italian", "hi": "Hindi",
	"zh": "Chinese", "pt": "Portuguese", "ru": "Russian", "ar": "Arabic",
	"sv": "Swedish", "da": "Danish", "no": "Norwegian", "nl": "Dutch",
	"pl": "Polish", "tr": "Turkish", "th": "Thai", "cn": "Chinese",
}

func formatLanguageName(code string) string {
	clean := strings.ToLower(strings.TrimSpace(code))
	if clean == "" || clean == "und" {
		return ""
	}
	if name, ok := languageNames[clean]; ok {
		return name
	}
	return strings.ToUpper(clean)
}

func formatAirDate(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if t, err := time.Parse("2006-01-02", raw); err == nil {
		return t.Format("Jan 2, 2006")
	}
	return raw
}

func personInitials(name string) string {
	parts := strings.Fields(strings.TrimSpace(name))
	if len(parts) == 0 {
		return "?"
	}
	if len(parts) == 1 {
		r := []rune(parts[0])
		if len(r) >= 2 {
			return strings.ToUpper(string(r[:2]))
		}
		return strings.ToUpper(string(r))
	}
	first := []rune(parts[0])
	last := []rune(parts[len(parts)-1])
	return strings.ToUpper(string([]rune{first[0], last[0]}))
}

func statusBadgeTone(status string) badgeTone {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "returning series", "in production":
		return badgeInfo
	case "planned", "post production":
		return badgeWarning
	case "canceled", "cancelled":
		return badgeDanger
	default:
		return badgeNeutral
	}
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
				a.catalogNextUpGrid(data.Items)
			})
		})
	})
}

// catalogWatchingRail matches web/src/pages/HomePage.tsx Continue Watching:
// 270x152 (16:9) rounded-2xl card with hover play badge, bottom-left title +
// episode/remaining subtitle, bottom-right percentage, and flush bottom progress bar.
func (a *app) catalogWatchingRail(title, link string, entries []catalogWatching, resume bool, changed func()) {
	if len(entries) == 0 {
		return
	}
	a.catalogRail(title, "", link, func() {
		for _, entry := range entries {
			item := entry
			m := catalogFromMedia(item.Media)
			episodeID, art := item.Progress.EpisodeId, firstCatalogText(m.BackdropURL, m.PosterURL)
			var subtitle string
			var epTag string
			if e, ok := item.Episode.Get(); ok {
				episodeID = oas.NewOptUUID(e.ID)
				epTag = fmt.Sprintf("S%02dE%02d", e.SeasonNumber, e.EpisodeNumber)
				subtitle = fmt.Sprintf("%s · %s", epTag, e.Title)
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
			pctInt := 0
			if p := item.Progress; p.DurationSeconds > 0 {
				pct = float32(min(1, max(0, p.PositionSeconds/p.DurationSeconds)))
				pctInt = int(math.Round(float64(pct * 100)))
				if subtitle == "" {
					rem := max(0, int(math.Round((p.DurationSeconds-p.PositionSeconds)/60.0)))
					subtitle = fmt.Sprintf("%dm left", rem)
				}
			}

			const cardW float32 = 270
			const imgH float32 = 152

			ui.Column().Style(style.Width(cardW), style.NoShrink(true), style.Gap(6)).Children(func() {
				hovered := ui.NewSignal(false)
				ui.ButtonBase().Label(m.Title).Style(
					style.Width(cardW), style.NoShrink(true),
					style.Direction(style.Vertical), style.Align(style.Stretch),
					style.Radius(16), style.Overflow(style.Clip),
					style.Background(surface), style.BorderWidth(1), style.BorderColor(line),
					style.Padding(0), style.Cursor(style.CursorPointer),
					style.Hover(style.BorderColor(lineHover)),
					style.Pressed(style.Scale(0.985)), animUI,
				).OnHover(hovered.Set).OnClick(onOpen).Children(func() {
					ui.Box().Style(style.Width(cardW), style.Height(imgH), style.Overflow(style.Clip)).Children(func() {
						a.catalogArtRounded(art, m.Title, cardW, imgH, 0)
						ui.Box().Style(
							style.Position(style.Absolute), style.Insets(0), style.Width(style.Fill), style.Height(style.Fill),
							ui.GradientFill(ui.LinearGradient{Angle: 180, From: canvas.Alpha(0), To: canvas.Alpha(0.82)}),
						)
						// Centered hover play badge
						ui.Box().Style(
							style.Position(style.Absolute), style.Insets(0),
							style.Align(style.Center), style.Justify(style.Center),
							style.Opacity(func() float32 {
								if hovered.Get() {
									return 1
								}
								return 0
							}),
							animUI,
						).Children(func() {
							ui.Box().Style(
								style.Width(44), style.Height(44), style.Radius(999),
								style.Background(surfaceElevated.Alpha(0.85)),
								style.BorderWidth(1), style.BorderColor(lineHover),
								style.Shadow(shadowElevated),
								style.Align(style.Center), style.Justify(style.Center),
							).Children(func() {
								ui.Icon(iconPlay).Style(style.Width(16), style.Height(16), style.TextColor(ink))
							})
						})
						// Bottom overlay: left title + subtitle, right pct%
						ui.Row().Style(
							style.Position(style.Absolute), style.Left(12), style.Right(12), style.Bottom(10),
							style.Align(style.End), style.Justify(style.SpaceBetween), style.Gap(8),
						).Children(func() {
							ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
								ui.Text(m.Title).Style(style.FontSize(12), style.FontWeight(style.Semibold), style.TextColor(ink), style.SingleLine(true), style.Ellipsis("…"))
								if subtitle != "" {
									ui.Text(subtitle).Style(style.FontSize(10), style.TextColor(muted), style.SingleLine(true), style.Ellipsis("…"))
								}
							})
							ui.Text(fmt.Sprintf("%d%%", pctInt)).Style(style.FontSize(10), style.TextColor(inkSecondary), style.NoShrink(true), style.SingleLine(true))
						})
					})
					// Flush bottom progress bar
					ui.Box().Style(style.Width(cardW), style.Height(3), style.Background(lineSubtle)).Children(func() {
						if pct > 0 {
							ui.Box().Style(style.Width(pct*cardW), style.Height(3), style.Background(style.Palette.Accent))
						}
					})
				})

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

// catalogNextUpGrid matches web/src/pages/HomePage.tsx Next Up:
// 14px semibold header + 4-column grid (up to 8 items) of bordered surface cards
// with 16:9 still, top-left S01E01 tag, and padded card footer.
func (a *app) catalogNextUpGrid(items []oas.NextUpItem) {
	if len(items) == 0 {
		return
	}
	visible := items
	if len(visible) > 8 {
		visible = visible[:8]
	}
	ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(16)).Children(func() {
		ui.Text("Next Up").Style(style.FontSize(14), style.FontWeight(style.Semibold), style.TextColor(ink), style.LetterSpacing(-0.2))
		for start := 0; start < len(visible); start += 4 {
			end := min(start+4, len(visible))
			row := visible[start:end]
			ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(16)).Children(func() {
				for _, entry := range row {
					nu := entry
					m := catalogFromMedia(nu.Media)
					ep := nu.Episode
					epTag := fmt.Sprintf("S%02dE%02d", ep.SeasonNumber, ep.EpisodeNumber)
					art := firstCatalogText(ep.StillUrl.Value, m.BackdropURL, m.PosterURL)
					ui.ButtonBase().Label(m.Title).Style(
						style.Grow(1), style.MinWidth(0),
						style.Direction(style.Vertical), style.Align(style.Stretch),
						style.Radius(16), style.Overflow(style.Clip),
						style.Background(surface), style.BorderWidth(1), style.BorderColor(line),
						style.Padding(0), style.Cursor(style.CursorPointer),
						style.Hover(style.BorderColor(lineHover), style.Y(-2)),
						style.Pressed(style.Scale(0.985)), animUI,
					).OnClick(func() {
						a.openPlayer(m.mediaID(), uuid.UUID(ep.ID).String(), m.Title)
					}).Children(func() {
						ui.Box().Style(style.Width(style.Fill), style.Height(164), style.Overflow(style.Clip), style.Background(surfaceElevated)).Children(func() {
							if uri := a.assetURL(art); uri != "" {
								netimage.Image(uri, netimage.Options{Fit: ui.Cover, MaxSide: 640, Placeholder: surface}).
									Label(ep.Title).Style(style.Position(style.Absolute), style.Insets(0), style.Width(style.Fill), style.Height(style.Fill))
							}
							ui.Box().Style(
								style.Position(style.Absolute), style.Insets(0), style.Width(style.Fill), style.Height(style.Fill),
								ui.GradientFill(ui.LinearGradient{Angle: 180, From: canvas.Alpha(0.0), To: canvas.Alpha(0.80)}),
							)
							ui.Row().Style(style.Position(style.Absolute), style.Top(8), style.Left(8)).Children(func() {
								aetherTag(epTag, badgeCanvas)
							})
						})
						ui.Column().Style(style.Width(style.Fill), style.Padding(12), style.Gap(2), style.Align(style.Start)).Children(func() {
							ui.Text(m.Title).Style(style.FontSize(12), style.FontWeight(style.Semibold), style.TextColor(ink), style.SingleLine(true), style.Ellipsis("…"))
							ui.Text(ep.Title).Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true), style.Ellipsis("…"))
						})
					})
				}
				for pad := len(row); pad < 4; pad++ {
					ui.Box().Style(style.Grow(1), style.MinWidth(0))
				}
			})
		}
	})
}

func (a *app) catalogDetail(id string) {
	pageFullBleed(func() {
		revision, seasonNum := ui.NewSignal(0), ui.NewSignal("")
		changed := func() { revision.Set(revision.Get() + 1) }

		ui.DynamicOn(revision.Get, func(int) {
			catalogViewQuery(a, "media-detail", func() oas.GetMediaDetailParams { return oas.GetMediaDetailParams{MediaId: id} }, catalogCall[*oas.MediaDetail](a.client.GetMediaDetail), func(detail *oas.MediaDetail) {
				m := catalogFromMedia(detail.Item)

				a.catalogDetailHero(m, detail, func() {
					if m.Kind == "series" {
						if ep, ok := catalogHeroEpisode(detail.Seasons); ok {
							playLabel := fmt.Sprintf("%s S%02dE%02d", catalogPlayLabel(ep.Progress.Value, "Play"), ep.SeasonNumber, ep.EpisodeNumber)
							aetherButton(btnAccent, playLabel, iconPlay, func() { a.openPlayer(id, uuid.UUID(ep.ID).String(), m.Title) })
						}
					} else {
						aetherButton(btnAccent, catalogPlayLabel(detail.Progress.Value, "Play"), iconPlay, func() { a.openPlayer(id, "", m.Title) })
					}
					if len(detail.Videos) > 0 {
						a.catalogTrailerButton(m.Title, detail.Videos)
					}
					a.catalogMembership(id, m)
					if m.Kind != "series" {
						a.catalogWatchedButton(id, oas.OptUUID{}, detail.Progress.Value.Completed, changed, false)
					}
					if a.isAdmin() && !strings.HasPrefix(id, "tmdb:") {
						a.catalogRefreshMetadata(id)
						a.catalogIdentify(id, m)
						a.catalogDeleteMedia(id, m)
					}
				})

				ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(24, 48, 80, 48), style.Gap(40)).Children(func() {
					if m.Kind == "series" {
						a.catalogSeasons(id, m, detail.Seasons, seasonNum, changed)
					}
					a.catalogCast(detail.Credits)
					catalogViewQuery(a, "similar", func() oas.GetSimilarMediaParams {
						return oas.GetSimilarMediaParams{MediaId: id, Limit: oas.NewOptInt32(12)}
					}, catalogCall[*oas.MediaListResponse](a.client.GetSimilarMedia), func(data *oas.MediaListResponse) {
						a.catalogSimilarGrid(catalogMap(data.Items, catalogFromMedia))
					})
				})
			})
		})
	})
}

// catalogDetailHero matches MovieDetailPage.tsx and SeriesDetailPage.tsx hero layout pixel-for-pixel.
func (a *app) catalogDetailHero(m catalogMedia, detail *oas.MediaDetail, controls func()) {
	minH := float32(480)
	if m.Kind == "series" {
		minH = 460
	}
	ui.Box().Style(
		style.Width(style.Fill), style.MinWidth(0), style.MinHeight(minH),
		style.Overflow(style.Clip), style.Background(surface),
	).Children(func() {
		if uri := a.assetURL(firstCatalogText(m.BackdropURL, m.PosterURL)); uri != "" {
			netimage.Image(uri, netimage.Options{Fit: ui.Cover, MaxSide: 1920, Placeholder: surface}).
				Style(style.Position(style.Absolute), style.Insets(0), style.Width(style.Fill), style.Height(style.Fill))
		}
		ui.Box().Style(
			style.Position(style.Absolute), style.Insets(0), style.Width(style.Fill), style.Height(style.Fill),
			ui.GradientFill(ui.LinearGradient{Angle: 90, From: canvas, To: canvas.Alpha(0.25)}),
		)
		ui.Box().Style(
			style.Position(style.Absolute), style.Insets(0), style.Width(style.Fill), style.Height(style.Fill),
			ui.GradientFill(ui.LinearGradient{Angle: 180, From: canvas.Alpha(0.05), To: canvas}),
		)

		ui.Column().Style(
			style.Width(style.Fill), style.MinHeight(minH),
			style.Padding(40, 48, 48, 48), style.Justify(style.End), style.Gap(24), style.ZIndex(4),
		).Children(func() {
			// Back to Home subtle link (matches <Link to="/"> ← Back to Home)
			ui.ButtonBase().Label("Back to Home").Style(
				style.AlignSelf(style.Start), style.Background(style.Transparent), style.Padding(0),
				style.Align(style.Center), style.Gap(8), style.Cursor(style.CursorPointer),
				style.Hover(style.Opacity(0.85)), style.Pressed(style.Scale(0.98)), animPress,
			).OnClick(func() {
				if a.router.CanGoBack() {
					a.router.Back()
				} else {
					a.router.Replace("/")
				}
			}).Children(func() {
				ui.Icon(iconArrowLeft).Style(style.Width(14), style.Height(14), style.TextColor(muted))
				ui.Text("Back to Home").Style(style.FontSize(12), style.TextColor(muted))
			})

			ui.Row().Style(style.Width(style.Fill), style.Align(style.End), style.Gap(32)).Children(func() {
				// 160x240 (w-40 aspect-[2/3]) rounded-2xl poster
				ui.Box().Style(
					style.Width(160), style.Height(240), style.NoShrink(true),
					style.Radius(16), style.Overflow(style.Clip),
					style.BorderWidth(1), style.BorderColor(lineStrong),
					style.Shadow(shadowElevated), style.Background(surface),
				).Children(func() {
					a.catalogArtRounded(m.PosterURL, m.Title, 160, 240, 16)
				})

				// Right column: max-w-2xl (672px), space-y-3 (Gap 12)
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.MaxWidth(672), style.Gap(12)).Children(func() {
					// Metadata row: year · runtime/seasons, contentRating glass tag, ★ rating (votes), StatusBadge, language
					ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(8)).Children(func() {
						yearStr := "—"
						if m.ReleaseYear > 0 {
							yearStr = strconv.Itoa(int(m.ReleaseYear))
						}
						primaryMeta := yearStr
						if m.Kind == "series" {
							unit := "Seasons"
							if len(detail.Seasons) == 1 {
								unit = "Season"
							}
							primaryMeta = fmt.Sprintf("%s · %d %s", yearStr, len(detail.Seasons), unit)
						} else if rt := formatRuntime(m.RuntimeSeconds); rt != "" {
							primaryMeta = yearStr + " · " + rt
						}
						ui.Text(primaryMeta).Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true))

						if m.ContentRating != "" {
							aetherTag(m.ContentRating, badgeGlass)
						}
						if m.Rating > 0 {
							ui.Row().Style(style.Align(style.Center), style.Gap(4)).Children(func() {
								ui.Text(fmt.Sprintf("★ %.1f", m.Rating)).Style(style.FontSize(12), style.FontWeight(style.Semibold), style.TextColor(colWarning), style.SingleLine(true))
								if votes := formatVoteCount(detail.VoteCount.Value); votes != "" {
									ui.Text("("+votes+")").Style(style.FontSize(12), style.TextColor(inkSubtle), style.SingleLine(true))
								}
							})
						}
						if detail.Status.Set && strings.TrimSpace(detail.Status.Value) != "" {
							aetherTag(strings.TrimSpace(detail.Status.Value), statusBadgeTone(detail.Status.Value))
						}
						if lang := formatLanguageName(detail.OriginalLanguage.Value); lang != "" {
							ui.Text(lang).Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
						}
					})

					// HeroTitleLogo
					if detail.LogoUrl.Set && strings.TrimSpace(detail.LogoUrl.Value) != "" {
						if uri := a.assetURL(detail.LogoUrl.Value); uri != "" {
							netimage.Image(uri, netimage.Options{Fit: ui.Contain, MaxSide: 840}).
								Label(m.Title).Style(style.Height(84), style.MaxWidth(420), style.AlignSelf(style.Start))
						} else {
							ui.Text(m.Title).Style(style.FontSize(46), style.FontWeight(style.Bold), style.TextColor(ink), style.LetterSpacing(-0.9))
						}
					} else {
						ui.Text(m.Title).Style(style.FontSize(46), style.FontWeight(style.Bold), style.TextColor(ink), style.LetterSpacing(-0.9))
					}

					// Original title (when different)
					if m.OriginalTitle != "" && !strings.EqualFold(strings.TrimSpace(m.Title), strings.TrimSpace(m.OriginalTitle)) {
						ui.Text(m.OriginalTitle).Style(style.FontSize(12), style.TextColor(inkSubtle))
					}

					// Tagline
					if m.Tagline != "" {
						ui.Text(m.Tagline).Style(style.FontSize(12), style.TextColor(muted))
					}

					// Full overview (not truncated)
					if m.Overview != "" {
						ui.Text(m.Overview).Style(style.FontSize(14), style.TextColor(inkSecondary))
					}

					// Studios / Creators mono line
					var metaParts []string
					if len(detail.Creators) > 0 {
						metaParts = append(metaParts, "Created by "+strings.Join(detail.Creators[:min(2, len(detail.Creators))], ", "))
					}
					studios := detail.Networks
					if len(studios) == 0 {
						studios = m.Studios
					}
					if len(studios) > 0 {
						metaParts = append(metaParts, strings.Join(studios[:min(3, len(studios))], " · "))
					}
					if len(metaParts) > 0 {
						ui.Text(strings.Join(metaParts, " · ")).Style(style.FontSize(10), style.TextColor(inkSubtle))
					}

					// Genres pills
					if len(m.Genres) > 0 {
						ui.Row().Style(style.Wrap(true), style.Gap(6), style.Padding(4, 0, 0, 0)).Children(func() {
							for _, g := range m.Genres {
								aetherBadge(g, badgeNeutral)
							}
						})
					}

					// Action buttons row
					if controls != nil {
						ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(12), style.Padding(8, 0, 0, 0)).Children(controls)
					}
				})
			})
		})
	})
}

func (a *app) catalogTrailerButton(title string, videos []oas.MediaVideo) {
	links := make([]oas.MediaVideo, 0, len(videos))
	for _, v := range videos {
		if strings.EqualFold(v.Site, "YouTube") && v.Key != "" {
			links = append(links, v)
		}
	}
	if len(links) == 0 {
		return
	}
	view := ui.Current()
	open := ui.NewSignal(false)
	aetherButton(btnGlass, "Trailer", iconFilm, func() {
		if len(links) == 1 {
			view.OpenURLThen(catalogURL("https://www.youtube.com/watch", "v", links[0].Key), func(error) {})
			return
		}
		open.Set(true)
	})
	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(
			style.Width(520), style.MaxWidth(style.Fill), style.Padding(24), style.Gap(14),
			style.Radius(20), style.Background(surface), style.BorderWidth(1), style.BorderColor(lineStrong),
			style.Shadow(shadowModal),
		).Children(func() {
			catalogRow(func() {
				ui.Text(title+" · Trailers").Style(style.FontSize(18), style.FontWeight(style.Bold), style.TextColor(ink), style.Grow(1))
				aetherButton(btnGhost, "Close", nil, func() { open.Set(false) })
			})
			ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
				for _, video := range links {
					v := video
					target := catalogURL("https://www.youtube.com/watch", "v", v.Key)
					aetherButton(btnSurface, firstCatalogText(v.Name, v.Type, "Watch Trailer"), iconPlay, func() {
						view.OpenURLThen(target, func(error) {})
					})
				}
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

func (a *app) catalogWatchedButton(id string, episode oas.OptUUID, watched bool, changed func(), compact bool) {
	busy, notice, run := catalogAction()
	label := "Mark Watched"
	if watched {
		label = "Watched"
	}
	variant := btnGlass
	var extra []style.Attr
	if compact {
		variant = btnGhost
		extra = []style.Attr{style.Padding(6, 10), style.Radius(10)}
	}
	aetherButton(variant, label, iconCheck, func() {
		if busy.Get() {
			return
		}
		run(func(ctx context.Context) error { return a.catalogMark(ctx, id, episode, !watched) }, changed)
	}, extra...)
	catalogNotice(notice)
}

func (a *app) catalogRefreshMetadata(id string) {
	busy, notice, run := catalogAction()
	aetherButton(btnGhost, "Refresh", iconRefresh, func() {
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
	aetherButton(btnGhost, "Identify", iconSearch, func() { open.Set(true) })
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
	aetherButton(btnDanger, "Delete", iconTrash, func() { open.Set(true) }, style.Padding(7, 12))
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

// catalogSeasons matches SeriesDetailPage.tsx seasons & episode cards:
// Season FilterPills with episode count, season overview, clickable episode cards
// with 176x99 still + hover play badge + E01 + Watched badge + overview + footer meta + compact Mark Watched button.
func (a *app) catalogSeasons(id string, media catalogMedia, seasons []oas.Season, selected *ui.Signal[string], changed func()) {
	ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(24)).Children(func() {
		if len(seasons) == 0 {
			catalogMessage("No episodes indexed for this season yet.")
			return
		}
		ui.Column().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(8)).Children(func() {
				for i, s := range seasons {
					key := ""
					if i != 0 {
						key = strconv.Itoa(int(s.SeasonNumber))
					}
					k := key
					seasonTitle := firstCatalogText(s.Title, fmt.Sprintf("Season %d", s.SeasonNumber))
					count := strconv.Itoa(len(s.Episodes))
					active := func() bool { return selected.Get() == k }
					ui.ButtonBase().Label(seasonTitle).Style(
						style.Radius(999), style.Padding(6, 16), style.BorderWidth(1), style.Shrink(0),
						style.Align(style.Center), style.Gap(6), style.Cursor(style.CursorPointer),
						style.Pressed(style.Scale(0.97)),
						style.Background(func() style.Color {
							if active() {
								return style.Palette.Accent
							}
							return surface
						}),
						style.BorderColor(func() style.Color {
							if active() {
								return style.Transparent
							}
							return line
						}),
						style.Hover(style.BorderColor(lineHover)), animPress,
					).OnClick(func() { selected.Set(k) }).Children(func() {
						ui.Text(seasonTitle).Style(
							style.FontSize(12), style.FontWeight(style.Semibold), style.SingleLine(true),
							style.TextColor(func() style.Color {
								if active() {
									return onAccent
								}
								return muted
							}),
						)
						ui.Text(count).Style(
							style.FontSize(10), style.SingleLine(true),
							style.TextColor(func() style.Color {
								if active() {
									return onAccent.Alpha(0.65)
								}
								return inkSubtle
							}),
						)
					})
				}
			})

			ui.DynamicOn(selected.Get, func(key string) {
				s := seasons[0]
				for _, season := range seasons {
					if strconv.Itoa(int(season.SeasonNumber)) == key {
						s = season
						break
					}
				}
				if s.Overview.Set && strings.TrimSpace(s.Overview.Value) != "" {
					ui.Text(s.Overview.Value).Style(style.FontSize(12), style.TextColor(muted), style.MaxWidth(768))
				}
			})
		})

		ui.DynamicOn(selected.Get, func(key string) {
			s := seasons[0]
			for _, season := range seasons {
				if strconv.Itoa(int(season.SeasonNumber)) == key {
					s = season
					break
				}
			}
			if len(s.Episodes) == 0 {
				catalogMessage("No episodes indexed for this season yet.")
				return
			}
			ui.Column().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
				for _, ep := range s.Episodes {
					e := ep
					art := firstCatalogText(e.StillUrl.Value, media.BackdropURL)
					var metadata []string
					if air := formatAirDate(e.AirDate.Value); air != "" {
						metadata = append(metadata, air)
					}
					if e.RuntimeSeconds.Value > 0 {
						metadata = append(metadata, fmt.Sprintf("%d min", int(math.Round(float64(e.RuntimeSeconds.Value)/60.0))))
					}
					if len(e.Files) > 0 {
						f := e.Files[0]
						art = firstCatalogText(e.StillUrl.Value, f.ThumbnailUrl.Value, media.BackdropURL)
						if f.Resolution.Set && f.Resolution.Value != "" {
							metadata = append(metadata, f.Resolution.Value)
						}
						if f.Video.Codec != "" {
							metadata = append(metadata, strings.ToUpper(f.Video.Codec))
						}
					}
					isCompleted := e.Progress.Value.Completed
					var pct float32
					if p := e.Progress.Value; !p.Completed && p.PositionSeconds > 10 && p.DurationSeconds > 0 {
						pct = float32(min(1, max(0, p.PositionSeconds/p.DurationSeconds)))
					}
					hovered := ui.NewSignal(false)

					ui.Row().Style(
						style.Width(style.Fill), style.Align(style.Center), style.Gap(16),
						style.Padding(14), style.Radius(16),
						style.Background(surface), style.BorderWidth(1), style.BorderColor(line),
						style.Hover(style.BorderColor(lineHover)), animUI,
					).OnHover(hovered.Set).Children(func() {
						// Clickable left+middle area opens player
						ui.ButtonBase().Label(e.Title).Style(
							style.Grow(1), style.MinWidth(0),
							style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(16),
							style.Background(style.Transparent), style.Padding(0), style.Cursor(style.CursorPointer),
						).OnClick(func() {
							a.openPlayer(id, uuid.UUID(e.ID).String(), media.Title)
						}).Children(func() {
							ui.Box().Style(style.Width(176), style.Height(99), style.NoShrink(true), style.Radius(12), style.Overflow(style.Clip), style.Background(surfaceElevated)).Children(func() {
								a.catalogArtRounded(art, e.Title, 176, 99, 12)
								ui.Box().Style(
									style.Position(style.Absolute), style.Insets(0),
									style.Background(canvas.Alpha(0.35)),
									style.Align(style.Center), style.Justify(style.Center),
									style.Opacity(func() float32 {
										if hovered.Get() {
											return 1
										}
										return 0
									}),
									animUI,
								).Children(func() {
									ui.Box().Style(
										style.Width(36), style.Height(36), style.Radius(999),
										style.Background(ink), style.Shadow(shadowElevated),
										style.Align(style.Center), style.Justify(style.Center),
									).Children(func() {
										ui.Icon(iconPlay).Style(style.Width(14), style.Height(14), style.TextColor(canvas))
									})
								})
								if pct > 0 {
									ui.Box().Style(
										style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0),
										style.Padding(6),
										ui.GradientFill(ui.LinearGradient{Angle: 180, From: canvas.Alpha(0), To: canvas.Alpha(0.85)}),
									).Children(func() {
										ui.Box().Style(style.Width(164), style.Height(3), style.Radius(999), style.Background(ink.Alpha(0.22)), style.Overflow(style.Clip)).Children(func() {
											ui.Box().Style(style.Width(pct*164), style.Height(3), style.Radius(999), style.Background(style.Palette.Accent))
										})
									})
								}
							})

							ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4), style.Align(style.Start)).Children(func() {
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
									ui.Text(fmt.Sprintf("E%02d", e.EpisodeNumber)).Style(style.FontSize(11), style.TextColor(inkSubtle), style.NoShrink(true), style.SingleLine(true))
									ui.Text(e.Title).Style(style.FontSize(14), style.FontWeight(style.Semibold), style.TextColor(ink), style.SingleLine(true), style.Ellipsis("…"))
									if isCompleted {
										aetherTag("Watched", badgeSuccess)
									}
								})
								if e.Overview.Set && e.Overview.Value != "" {
									ui.Text(e.Overview.Value).Style(style.FontSize(12), style.TextColor(muted), style.MaxLines(2), style.Ellipsis("…"))
								}
								metaLine := "—"
								if len(metadata) > 0 {
									metaLine = strings.Join(metadata, " · ")
								}
								ui.Text(metaLine).Style(style.FontSize(10), style.TextColor(inkFaint), style.SingleLine(true), style.Ellipsis("…"))
							})
						})

						ui.Row().Style(style.Align(style.Center), style.Gap(8), style.NoShrink(true)).Children(func() {
							a.catalogWatchedButton(id, oas.NewOptUUID(e.ID), isCompleted, changed, true)
						})
					})
				}
			})
		})
	})
}

// catalogCast matches MediaDetailShared.tsx CastCrewGrid:
// 14px semibold header + wrapping row of centered 112px cards with 72x72 circular portraits.
func (a *app) catalogCast(credits []oas.MediaCredit) {
	if len(credits) == 0 {
		return
	}
	ordered := slices.Clone(credits)
	slices.SortStableFunc(ordered, func(a, b oas.MediaCredit) int { return int(a.Order - b.Order) })
	if len(ordered) > 12 {
		ordered = ordered[:12]
	}
	ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(12)).Children(func() {
		ui.Text("Cast & Crew").Style(style.FontSize(14), style.FontWeight(style.Semibold), style.TextColor(ink))
		ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Wrap(true), style.Align(style.Start), style.Gap(12)).Children(func() {
			for _, credit := range ordered {
				c := credit
				p := c.Person
				role := firstCatalogText(c.CharacterName.Value, c.Role)
				a.catalogPersonCard(p, role)
			}
		})
	})
}

func (a *app) catalogPersonCard(p oas.Person, role string) {
	open := ui.NewSignal(false)
	hasProfile := uuid.UUID(p.ID) != uuid.NewSHA1(uuid.NameSpaceURL, []byte("person:"+p.Name))
	cardContent := func() {
		ui.Box().Style(
			style.Width(72), style.Height(72), style.NoShrink(true),
			style.Radius(999), style.Overflow(style.Clip),
			style.Background(surfaceElevated), style.BorderWidth(1), style.BorderColor(lineSubtle),
			style.Align(style.Center), style.Justify(style.Center),
		).Children(func() {
			if uri := a.assetURL(p.ProfileUrl.Value); uri != "" {
				netimage.Image(uri, netimage.Options{Fit: ui.Cover, MaxSide: 160, Placeholder: surfaceElevated}).
					Label(p.Name).Style(style.Width(72), style.Height(72), style.Radius(999))
			} else {
				ui.Text(personInitials(p.Name)).Style(style.FontSize(14), style.FontWeight(style.Semibold), style.TextColor(muted))
			}
		})
		ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Gap(2)).Children(func() {
			ui.Text(p.Name).Style(style.FontSize(12), style.FontWeight(style.Semibold), style.TextColor(ink), style.TextAlign(style.Center), style.SingleLine(true), style.Ellipsis("…"))
			ui.Text(role).Style(style.FontSize(11), style.TextColor(inkSubtle), style.TextAlign(style.Center), style.SingleLine(true), style.Ellipsis("…"))
		})
	}

	ui.ButtonBase().Label(p.Name).Style(
		style.Width(112), style.NoShrink(true),
		style.Direction(style.Vertical), style.Align(style.Center),
		style.Padding(8), style.Gap(6), style.Radius(16),
		style.Background(style.Transparent), style.Cursor(style.CursorPointer),
		style.Hover(style.Background(surfaceHover)), style.Pressed(style.Scale(0.98)), animPress,
	).OnClick(func() {
		if hasProfile {
			open.Set(true)
		}
	}).Children(cardContent)

	if hasProfile {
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
								ui.Box().Style(
									style.Width(48), style.Height(48), style.Radius(999), style.Overflow(style.Clip),
									style.Background(surfaceElevated), style.BorderWidth(1), style.BorderColor(lineSubtle),
									style.Align(style.Center), style.Justify(style.Center),
								).Children(func() {
									if uri := a.assetURL(data.Person.ProfileUrl.Value); uri != "" {
										netimage.Image(uri, netimage.Options{Fit: ui.Cover, MaxSide: 120, Placeholder: surfaceElevated}).
											Label(p.Name).Style(style.Width(48), style.Height(48), style.Radius(999))
									} else {
										ui.Text(personInitials(p.Name)).Style(style.FontSize(12), style.FontWeight(style.Semibold), style.TextColor(muted))
									}
								})
								ui.Text(data.Person.Bio.Or("Filmography")).Style(style.Grow(1), style.MinWidth(150), style.FontSize(12), style.TextColor(muted), style.MaxLines(2), style.Ellipsis("…"))
							})
							section("Filmography", func() {
								a.catalogGrid(catalogMap(data.Credits, catalogFromMedia), "No titles found for this person.")
							})
						})
					})
				})
			})
		})
	}
}

// catalogSimilarGrid matches MovieDetailPage.tsx & SeriesDetailPage.tsx More Like This:
// 14px semibold header + 6-column poster grid (up to 12 items).
func (a *app) catalogSimilarGrid(items []catalogMedia) {
	if len(items) == 0 {
		return
	}
	visible := items
	if len(visible) > 12 {
		visible = visible[:12]
	}
	ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(16)).Children(func() {
		ui.Text("More Like This").Style(style.FontSize(14), style.FontWeight(style.Semibold), style.TextColor(ink))
		for start := 0; start < len(visible); start += 6 {
			end := min(start+6, len(visible))
			row := visible[start:end]
			ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(16)).Children(func() {
				for _, item := range row {
					m := item
					ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
						a.catalogPosterHoverGlow(m, "")
					})
				}
				for pad := len(row); pad < 6; pad++ {
					ui.Box().Style(style.Grow(1), style.MinWidth(0))
				}
			})
		}
	})
}
