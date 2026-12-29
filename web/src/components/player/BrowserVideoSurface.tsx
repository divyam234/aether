import type { CSSProperties, ReactNode, RefObject } from "react";
import { Container, Gesture, Hotkey } from "@videojs/react";
import { Video, VideoPlayer } from "@videojs/react/video";
import { HlsJsVideo } from "@videojs/react/media/hlsjs-video";
import { withStreamAuth } from "@/api/client";
import { cn } from "@/lib/cn";
import type { PlayerPopoverKind } from "./PlayerPopovers";

export interface BrowserVideoSurfaceProps {
  containerRef: RefObject<HTMLDivElement | null>;
  cueStyle: CSSProperties;
  hudVisible: boolean;
  paused: boolean;
  popover: PlayerPopoverKind;
  isHLS: boolean;
  selectedSubUrl: string;
  isAssSub: boolean;
  activeEmbeddedSub: number | undefined;
  mediaProps: Omit<React.ComponentProps<"video">, "preload">;
  onBumpHud: () => void;
  onToggleHud: () => void;
  children: ReactNode;
}

export default function BrowserVideoSurface({
  containerRef,
  cueStyle,
  hudVisible,
  paused,
  popover,
  isHLS,
  selectedSubUrl,
  isAssSub,
  activeEmbeddedSub,
  mediaProps,
  onBumpHud,
  onToggleHud,
  children,
}: BrowserVideoSurfaceProps) {
  return (
    <VideoPlayer>
      <Container
        ref={containerRef}
        data-testid="aether-player-overlay"
        style={cueStyle}
        className={cn(
          "aether-player-overlay fixed inset-0 z-50 bg-canvas text-ink overflow-hidden select-none",
          !hudVisible && !paused && "cursor-none",
        )}
        onMouseMove={onBumpHud}
      >
        <Hotkey
          target="document"
          disabled={popover !== null}
          keys="Space"
          action="togglePaused"
        />
        <Hotkey
          target="document"
          disabled={popover !== null}
          keys="k"
          action="togglePaused"
        />
        <Hotkey
          target="document"
          disabled={popover !== null}
          keys="m"
          action="toggleMuted"
        />
        <Hotkey
          target="document"
          disabled={popover !== null}
          keys="f"
          action="toggleFullscreen"
        />
        <Hotkey
          target="document"
          disabled={popover !== null}
          keys="c"
          action="toggleSubtitles"
        />
        <Hotkey
          target="document"
          disabled={popover !== null}
          keys="i"
          action="togglePictureInPicture"
        />
        <Hotkey
          target="document"
          disabled={popover !== null}
          keys="ArrowLeft"
          action="seekStep"
          value={-10}
        />
        <Hotkey
          target="document"
          disabled={popover !== null}
          keys="ArrowRight"
          action="seekStep"
          value={10}
        />
        <Hotkey
          target="document"
          disabled={popover !== null}
          keys="j"
          action="seekStep"
          value={-10}
        />
        <Hotkey
          target="document"
          disabled={popover !== null}
          keys="l"
          action="seekStep"
          value={10}
        />
        <Hotkey
          target="document"
          disabled={popover !== null}
          keys="ArrowUp"
          action="volumeStep"
          value={0.1}
        />
        <Hotkey
          target="document"
          disabled={popover !== null}
          keys="ArrowDown"
          action="volumeStep"
          value={-0.1}
        />
        <Gesture type="doubletap" action="toggleFullscreen" />

        {/* Video.js 10 Player Surface */}
        <div
          onClick={onToggleHud}
          className={cn(
            "absolute inset-0 flex items-center justify-center bg-canvas",
            hudVisible || paused ? "cursor-pointer" : "cursor-none",
          )}
        >
          {isHLS ? (
            <HlsJsVideo {...mediaProps}>
              {selectedSubUrl &&
                !isAssSub &&
                activeEmbeddedSub === undefined && (
                  <track
                    kind="subtitles"
                    src={withStreamAuth(selectedSubUrl)}
                    default
                    label="Subtitle"
                  />
                )}
            </HlsJsVideo>
          ) : (
            <Video {...mediaProps}>
              {selectedSubUrl &&
                !isAssSub &&
                activeEmbeddedSub === undefined && (
                  <track
                    kind="subtitles"
                    src={withStreamAuth(selectedSubUrl)}
                    default
                    label="Subtitle"
                  />
                )}
            </Video>
          )}
        </div>
        {children}
      </Container>
    </VideoPlayer>
  );
}
