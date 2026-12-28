import type React from "react";
import { Popover } from "@base-ui/react/popover";
import { FileText, Persons, Sliders } from "@gravity-ui/icons";
import type { AudioTrack, StreamSource, WatchPartyState } from "@/api/client";
import { cn } from "@/lib/cn";
import type { SubtitleSettings } from "@/state/store";
import {
  BaseButton,
  Button,
  Divider,
  Input,
  Tooltip,
} from "@/components/ui/primitives";
import { buttonVariants, popoverVariants } from "@/components/ui/variants";
import { formatBitrate } from "./PlayerStatsOverlay";

export type PlayerPopoverKind = "audio" | "stream" | "speed" | "party" | null;

export interface SubtitleTrackOption {
  index: number;
  url?: string;
  title?: string;
  language?: string;
  codec: string;
}

const PLAYBACK_SPEEDS = [0.75, 1, 1.25, 1.5, 2] as const;

export function PlayerPopovers({
  containerRef,
  popover,
  setPopover,
  partyState,
  joinCode,
  setJoinCode,
  onCreateParty,
  onJoinParty,
  onLeaveParty,
  speed,
  onChangeSpeed,
  activeStream,
  allStreams,
  onSwitchStream,
  audioTracks,
  selectedAudioIndex,
  onSelectAudio,
  subtitleTracks,
  selectedSubUrl,
  onSelectSubtitle,
  subtitleSettings,
}: {
  containerRef: React.RefObject<HTMLDivElement | null>;
  popover: PlayerPopoverKind;
  setPopover: (next: PlayerPopoverKind) => void;
  partyState: WatchPartyState | null;
  joinCode: string;
  setJoinCode: (code: string) => void;
  onCreateParty: () => void;
  onJoinParty: () => void;
  onLeaveParty: () => void;
  speed: number;
  onChangeSpeed: (nextSpeed: number) => void;
  activeStream: StreamSource;
  allStreams: StreamSource[];
  onSwitchStream: (stream: StreamSource) => void;
  audioTracks: AudioTrack[];
  selectedAudioIndex: number;
  onSelectAudio: (idx: number) => void;
  subtitleTracks: SubtitleTrackOption[];
  selectedSubUrl: string;
  onSelectSubtitle: (url: string) => void;
  subtitleSettings: SubtitleSettings;
}) {
  const pop = popoverVariants();

  return (
    <>
      {/* Popover: Watch Party */}
      <Popover.Root
        open={popover === "party"}
        onOpenChange={(open) => setPopover(open ? "party" : null)}
      >
        <Tooltip content="Watch Party" container={containerRef}>
          <Popover.Trigger
            className={cn(
              buttonVariants({ variant: "iconSubtle", size: "none" }),
              "border border-transparent px-2.5 py-1.5 font-mono text-[11px] gap-1.5",
              partyState &&
                "bg-success-soft border-success-border text-success hover:bg-success-soft",
            )}
          >
            <Persons className="w-3.5 h-3.5" />{" "}
            {partyState ? partyState.code : "Party"}
          </Popover.Trigger>
        </Tooltip>
        <Popover.Portal container={containerRef}>
          <Popover.Positioner
            side="top"
            align="end"
            sideOffset={12}
            className="z-[60]"
          >
            <Popover.Popup className={cn(pop.popup(), "w-72 space-y-3")}>
              <div className={pop.title()}>Watch Party Sync</div>
              {partyState ? (
                <div className="space-y-2 text-xs">
                  <div className="font-mono tabular-nums text-success font-bold">
                    Room Code: {partyState.code}
                  </div>
                  <div className="text-ink-muted">
                    {partyState.participants.length} participant(s) connected
                  </div>
                  <Button
                    variant="danger"
                    size="xs"
                    fullWidth
                    onClick={onLeaveParty}
                    className="py-1.5"
                  >
                    Leave Party
                  </Button>
                </div>
              ) : (
                <div className="space-y-2">
                  <Button
                    variant="accent"
                    size="sm"
                    fullWidth
                    onClick={onCreateParty}
                    className="rounded-xl py-2"
                  >
                    Start Watch Party
                  </Button>
                  <div className="flex gap-1.5">
                    <Input
                      mono
                      size="sm"
                      value={joinCode}
                      onChange={(e) => setJoinCode(e.target.value)}
                      placeholder="Room code"
                      className="flex-1 uppercase"
                    />
                    <Button
                      variant="subtle"
                      size="xs"
                      onClick={onJoinParty}
                      className="px-3 py-1.5 rounded-xl text-xs"
                    >
                      Join
                    </Button>
                  </div>
                </div>
              )}
            </Popover.Popup>
          </Popover.Positioner>
        </Popover.Portal>
      </Popover.Root>

      {/* Popover: Playback Speed */}
      <Popover.Root
        open={popover === "speed"}
        onOpenChange={(open) => setPopover(open ? "speed" : null)}
      >
        <Tooltip content="Playback speed" container={containerRef}>
          <Popover.Trigger
            className={cn(
              buttonVariants({ variant: "iconSubtle", size: "none" }),
              "min-w-[5.5ch] justify-center px-2.5 py-1.5 font-mono tabular-nums text-[11px]",
            )}
          >
            {speed.toFixed(2).replace(/\.00$/, ".0")}x
          </Popover.Trigger>
        </Tooltip>
        <Popover.Portal container={containerRef}>
          <Popover.Positioner
            side="top"
            align="end"
            sideOffset={12}
            className="z-[60]"
          >
            <Popover.Popup className={cn(pop.popup(), "w-36 p-2 space-y-1")}>
              {PLAYBACK_SPEEDS.map((sp) => (
                <BaseButton
                  key={sp}
                  type="button"
                  onClick={() => {
                    onChangeSpeed(sp);
                    setPopover(null);
                  }}
                  className={cn(
                    popoverVariants({ active: speed === sp }).item(),
                    "px-3 font-mono tabular-nums",
                  )}
                >
                  {sp.toFixed(2).replace(/\.00$/, ".0")}x
                </BaseButton>
              ))}
            </Popover.Popup>
          </Popover.Positioner>
        </Popover.Portal>
      </Popover.Root>

      {/* Popover: Stream Switcher */}
      <Popover.Root
        open={popover === "stream"}
        onOpenChange={(open) => setPopover(open ? "stream" : null)}
      >
        <Tooltip content="Stream source" container={containerRef}>
          <Popover.Trigger
            className={cn(
              buttonVariants({ variant: "iconSubtle", size: "none" }),
              "px-3 py-1.5 font-mono tabular-nums text-[11px] gap-1.5",
            )}
          >
            <Sliders className="w-3.5 h-3.5" />{" "}
            {activeStream.resolution || "Stream"}
          </Popover.Trigger>
        </Tooltip>
        <Popover.Portal container={containerRef}>
          <Popover.Positioner
            side="top"
            align="end"
            sideOffset={12}
            className="z-[60]"
          >
            <Popover.Popup
              className={cn(pop.popup(), "w-72 max-h-72 overflow-y-auto")}
            >
              <div className={pop.title()}>Switch Stream Source</div>
              {activeStream.remuxUrl && (
                <BaseButton
                  type="button"
                  onClick={() => {
                    onSwitchStream({
                      ...activeStream,
                      playbackMode:
                        activeStream.playbackMode === "remux"
                          ? "direct_play"
                          : "remux",
                    });
                    setPopover(null);
                  }}
                  className={popoverVariants({
                    active: activeStream.playbackMode === "remux",
                  }).item()}
                >
                  {activeStream.playbackMode === "remux"
                    ? "FFmpeg Remux: On (Switch to Direct)"
                    : "Try FFmpeg Remux (MKV / Audio fix)"}
                </BaseButton>
              )}
              {allStreams.map((st) => {
                const originLabel =
                  st.origin === "local"
                    ? "Local"
                    : st.origin === "debrid"
                      ? st.cached
                        ? "Debrid · Cached"
                        : "Debrid"
                      : st.playbackMode === "external"
                        ? "External"
                        : "Add-on";
                return (
                  <BaseButton
                    key={st.id}
                    type="button"
                    onClick={() => {
                      onSwitchStream(st);
                      setPopover(null);
                    }}
                    className={popoverVariants({
                      active: activeStream.id === st.id,
                    }).streamCard()}
                  >
                    <div className="font-semibold truncate">{st.title}</div>
                    <div className="font-mono tabular-nums text-[10px] text-ink-muted">
                      {originLabel} · {st.resolution || "Auto"} ·{" "}
                      {formatBitrate(st.bitrate)} ·{" "}
                      {st.videoCodec || st.playbackMode}
                    </div>
                  </BaseButton>
                );
              })}
            </Popover.Popup>
          </Popover.Positioner>
        </Popover.Portal>
      </Popover.Root>

      {/* Popover: Audio & Subtitles */}
      <Popover.Root
        open={popover === "audio"}
        onOpenChange={(open) => setPopover(open ? "audio" : null)}
      >
        <Tooltip content="Audio & Subtitles" container={containerRef}>
          <Popover.Trigger
            aria-label="Audio & Subtitles"
            className={cn(
              buttonVariants({ variant: "iconSubtle", size: "none" }),
              "p-2",
            )}
          >
            <FileText className="w-4 h-4" />
          </Popover.Trigger>
        </Tooltip>
        <Popover.Portal container={containerRef}>
          <Popover.Positioner
            side="top"
            align="end"
            sideOffset={12}
            className="z-[60]"
          >
            <Popover.Popup
              className={cn(pop.popup(), "w-68 max-h-80 overflow-y-auto")}
            >
              {(audioTracks.length > 0 || Boolean(activeStream.remuxUrl)) && (
                <>
                  <div className={pop.title()}>Audio Track</div>
                  {audioTracks.length > 0
                    ? audioTracks.map((track, idx) => (
                        <BaseButton
                          key={`${track.index}-${track.codec}`}
                          type="button"
                          onClick={() => {
                            onSelectAudio(idx);
                            setPopover(null);
                          }}
                          className={popoverVariants({
                            active: selectedAudioIndex === idx,
                          }).item()}
                        >
                          {track.title ||
                            track.language?.toUpperCase() ||
                            `Track ${idx + 1}`}{" "}
                          · {track.codec.toUpperCase()} {track.channels}ch
                        </BaseButton>
                      ))
                    : ([0, 1, 2] as const).map((idx) => (
                        <BaseButton
                          key={`remote-audio-${idx}`}
                          type="button"
                          onClick={() => {
                            onSelectAudio(idx);
                            setPopover(null);
                          }}
                          className={popoverVariants({
                            active: selectedAudioIndex === idx,
                          }).item()}
                        >
                          {idx === 0 ? "Track 1 (Default)" : `Track ${idx + 1}`}
                        </BaseButton>
                      ))}
                  <Divider className="my-1" />
                </>
              )}
              <div className={pop.title()}>Subtitles</div>
              <BaseButton
                type="button"
                onClick={() => {
                  onSelectSubtitle("");
                  setPopover(null);
                }}
                className={popoverVariants({ active: !selectedSubUrl }).item()}
              >
                Off
              </BaseButton>
              {subtitleTracks.map((sub) => (
                <BaseButton
                  key={`${sub.index}-${sub.url ?? "inline"}`}
                  type="button"
                  onClick={() => {
                    onSelectSubtitle(sub.url || "");
                    setPopover(null);
                  }}
                  className={popoverVariants({
                    active: selectedSubUrl === sub.url,
                  }).item()}
                >
                  {sub.title || sub.language || `Track ${sub.index}`} (
                  {sub.codec})
                </BaseButton>
              ))}
              <div className="font-mono tabular-nums text-[10px] text-ink-faint pt-1">
                Font: {subtitleSettings.size}px · BG:{" "}
                {subtitleSettings.bgOpacity}%
              </div>
            </Popover.Popup>
          </Popover.Positioner>
        </Popover.Portal>
      </Popover.Root>
    </>
  );
}
