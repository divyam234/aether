// Turns Matroska/WebM subtitle blocks into plain timed text cues for browser rendering.
// Bitmap subtitle formats (PGS, VobSub) are reported as unsupported.

import type { MkvBlock, MkvTrack } from "./matroska";

export type TextCue = { start: number; end: number; text: string };

export type SubtitleFormat = "srt" | "ass" | "webvtt";

const TEXT_CODECS: Record<string, SubtitleFormat> = {
  "S_TEXT/UTF8": "srt",
  "S_TEXT/ASCII": "srt",
  "S_TEXT/SSA": "ass",
  "S_TEXT/ASS": "ass",
  S_SSA: "ass",
  S_ASS: "ass",
  "S_TEXT/WEBVTT": "webvtt",
};

export function subtitleFormat(
  track: Pick<MkvTrack, "codecId">,
): SubtitleFormat | undefined {
  return TEXT_CODECS[track.codecId];
}

const DEFAULT_DURATION = 4;

const ENTITIES: Record<string, string> = {
  "&amp;": "&",
  "&lt;": "<",
  "&gt;": ">",
  "&quot;": '"',
  "&apos;": "'",
  "&nbsp;": "\u00a0",
  "&lrm;": "\u200e",
  "&rlm;": "\u200f",
};

function decodeEntities(value: string): string {
  return value.replace(
    /&(?:amp|lt|gt|quot|apos|nbsp|lrm|rlm);/g,
    (entity) => ENTITIES[entity] ?? entity,
  );
}

function stripMarkup(value: string): string {
  return decodeEntities(value.replace(/<\/?[a-zA-Z][^>]*>/g, "")).replace(
    /\{\\[^}]*\}/g,
    "",
  );
}

function tidy(value: string): string {
  return value
    .split("\n")
    .map((line) => line.replace(/[ \t]+/g, " ").trim())
    .filter(Boolean)
    .join("\n");
}

/**
 * Extracts text from an ASS/SSA "Dialogue" event payload as stored in Matroska:
 * `ReadOrder,Layer,Style,Name,MarginL,MarginR,MarginV,Effect,Text`.
 */
export function assEventText(line: string): string | undefined {
  let commas = 0;
  let index = -1;
  for (let i = 0; i < line.length && commas < 8; i++) {
    if (line[i] === ",") {
      commas++;
      index = i;
    }
  }
  if (commas < 8) return undefined;
  const raw = line.slice(index + 1);
  if (/\{[^}]*\\p[1-9]/.test(raw)) return undefined;
  const text = raw
    .replace(/\{[^}]*\}/g, "")
    .replace(/\\[Nn]/g, "\n")
    .replace(/\\h/g, "\u00a0");
  return tidy(text) || undefined;
}

/** Strips SRT/WebVTT tags and entities and normalizes whitespace. */
export function cleanSubtitleText(raw: string): string | undefined {
  const normalized = raw.replace(/\r\n?/g, "\n");
  return tidy(stripMarkup(normalized)) || undefined;
}

/** Converts one container block to a cue, or undefined when it holds no text. */
export function blockToCue(
  block: MkvBlock,
  format: SubtitleFormat,
): TextCue | undefined {
  const body = new TextDecoder().decode(block.data).replace(/\r\n?/g, "\n");
  const text = format === "ass" ? assEventText(body) : cleanSubtitleText(body);
  if (!text) return undefined;
  const duration =
    block.duration && block.duration > 0 ? block.duration : DEFAULT_DURATION;
  return { start: block.time, end: block.time + duration, text };
}

/** Merges overlapping cues into sorted, non-overlapping intervals for binary search lookup. */
export function mergeOverlapping(cues: readonly TextCue[]): TextCue[] {
  const sorted = [...cues].sort((a, b) => a.start - b.start || a.end - b.end);
  const boundaries = new Set<number>();
  for (const cue of sorted) {
    boundaries.add(cue.start);
    boundaries.add(cue.end);
  }
  const points = [...boundaries].sort((a, b) => a - b);
  const out: TextCue[] = [];
  let active: TextCue[] = [];
  let next = 0;
  for (let i = 0; i < points.length - 1; i++) {
    const from = points[i];
    const to = points[i + 1];
    while (next < sorted.length && sorted[next].start <= from) {
      active.push(sorted[next++]);
    }
    active = active.filter((cue) => cue.end > from);
    if (active.length === 0) continue;
    const lines: string[] = [];
    for (const cue of active) {
      if (!lines.includes(cue.text)) lines.push(cue.text);
    }
    const text = lines.join("\n");
    const previous = out[out.length - 1];
    if (previous && previous.end === from && previous.text === text) {
      previous.end = to;
    } else {
      out.push({ start: from, end: to, text });
    }
  }
  return out;
}

/** Binary-searches sorted non-overlapping cues for the active cue at `time`. */
export function getActiveCue(
  cues: readonly TextCue[],
  time: number,
): TextCue | null {
  let lo = 0;
  let hi = cues.length - 1;
  while (lo <= hi) {
    const mid = (lo + hi) >> 1;
    const cue = cues[mid];
    if (time < cue.start) {
      hi = mid - 1;
    } else if (time > cue.end) {
      lo = mid + 1;
    } else {
      return cue;
    }
  }
  return null;
}
