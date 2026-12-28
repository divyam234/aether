// Minimal ISOBMFF (MP4 / MOV) reader for browser-side direct play.
// Reads moov track headers over HTTP Range requests to detect multi-audio / non-native audio
// codecs (handed to RemuxSession) and pulls tx3g / wvtt subtitle samples by exact byte offsets.

import type { RangeReader } from "./matroska";
import { cleanSubtitleText, type TextCue } from "./subtitle-text";

const MAX_TOP_LEVEL_BOXES = 64;
const MAX_MOOV_BYTES = 32 * 1024 * 1024;
const MAX_SUBTITLE_SAMPLE_BYTES = 64 * 1024;

const VALID_TOP_LEVEL_BOXES = new Set([
  "ftyp",
  "moov",
  "moof",
  "mdat",
  "free",
  "skip",
  "wide",
  "styp",
  "pdin",
  "uuid",
  "meta",
  "udta",
  "mvhd",
]);

const GENERIC_HANDLER_NAMES = [
  "soundhandler",
  "videohandler",
  "subtitlehandler",
  "timed text media handler",
  "gpac iso",
  "core media",
  "iso media file produced by",
];

export type Mp4TrackType = "video" | "audio" | "subtitle" | "other";
export type Mp4SubtitleFormat = "tx3g" | "wvtt";

export type Mp4Sample = {
  time: number;
  duration: number;
  offset: number;
  size: number;
};

export type Mp4Track = {
  number: number;
  type: Mp4TrackType;
  codec: string;
  language?: string;
  name?: string;
  samples?: Mp4Sample[];
};

export type Mp4Info = {
  size: number;
  durationSeconds?: number;
  tracks: Mp4Track[];
};

export function mp4SubtitleFormat(
  track: Pick<Mp4Track, "codec">,
): Mp4SubtitleFormat | undefined {
  const codec = track.codec.toLowerCase();
  if (codec === "tx3g" || codec === "text") return "tx3g";
  if (codec === "wvtt") return "wvtt";
  return undefined;
}

export function mp4AudioPlaysNatively(codec: string): boolean {
  const normalized = codec.toLowerCase();
  if (normalized === "mp4a" || normalized === "opus" || normalized === "flac") {
    return true;
  }
  if (normalized === "ac-3" || normalized === "ec-3") {
    return (
      typeof MediaSource !== "undefined" &&
      MediaSource.isTypeSupported(`audio/mp4; codecs="${normalized}"`)
    );
  }
  return false;
}

type BoxHeader = {
  type: string;
  size: number;
  headerLength: number;
  hasExplicitSize: boolean;
};

function readFourCC(bytes: Uint8Array, offset: number): string {
  return String.fromCharCode(
    bytes[offset],
    bytes[offset + 1],
    bytes[offset + 2],
    bytes[offset + 3],
  );
}

function readUint64(view: DataView, offset: number): number {
  const hi = view.getUint32(offset);
  const lo = view.getUint32(offset + 4);
  return hi * 2 ** 32 + lo;
}

function parseBoxHeader(bytes: Uint8Array, at = 0): BoxHeader | undefined {
  if (bytes.length - at < 8) return undefined;
  const view = new DataView(bytes.buffer, bytes.byteOffset + at);
  const size = view.getUint32(0);
  const type = readFourCC(bytes, at + 4);
  if (size === 1) {
    if (bytes.length - at < 16) return undefined;
    const ext = readUint64(view, 8);
    if (!Number.isSafeInteger(ext) || ext < 16) return undefined;
    return { type, size: ext, headerLength: 16, hasExplicitSize: true };
  }
  if (size === 0) {
    return { type, size: 0, headerLength: 8, hasExplicitSize: false };
  }
  if (size < 8) return undefined;
  return { type, size, headerLength: 8, hasExplicitSize: true };
}

type ChildBox = { type: string; data: Uint8Array };

function childBoxes(payload: Uint8Array): ChildBox[] {
  const out: ChildBox[] = [];
  let at = 0;
  while (at + 8 <= payload.length) {
    const header = parseBoxHeader(payload, at);
    if (!header) break;
    const start = at + header.headerLength;
    const end = header.hasExplicitSize ? at + header.size : payload.length;
    if (end > payload.length || end < start) break;
    out.push({ type: header.type, data: payload.subarray(start, end) });
    if (!header.hasExplicitSize) break;
    at = end;
  }
  return out;
}

function findChild(payload: Uint8Array, type: string): Uint8Array | undefined {
  return childBoxes(payload).find((box) => box.type === type)?.data;
}

function decodeIso639Packed(code: number): string | undefined {
  const c1 = ((code >> 10) & 0x1f) + 0x60;
  const c2 = ((code >> 5) & 0x1f) + 0x60;
  const c3 = (code & 0x1f) + 0x60;
  if (
    c1 < 0x61 ||
    c1 > 0x7a ||
    c2 < 0x61 ||
    c2 > 0x7a ||
    c3 < 0x61 ||
    c3 > 0x7a
  ) {
    return undefined;
  }
  const lang = String.fromCharCode(c1, c2, c3);
  if (lang === "und" || lang === "zxx") return undefined;
  return lang;
}

function decodeTrimmedText(data: Uint8Array): string {
  let end = data.length;
  while (end > 0 && data[end - 1] === 0) end--;
  return new TextDecoder().decode(data.subarray(0, end)).trim();
}

function cleanTrackName(raw: string): string | undefined {
  const trimmed = raw.trim();
  if (!trimmed) return undefined;
  const lower = trimmed.toLowerCase();
  if (GENERIC_HANDLER_NAMES.some((prefix) => lower.startsWith(prefix))) {
    return undefined;
  }
  return trimmed;
}

function parseMvhd(payload: Uint8Array): {
  timescale: number;
  durationSeconds?: number;
} {
  if (payload.length < 20) return { timescale: 1000 };
  const view = new DataView(
    payload.buffer,
    payload.byteOffset,
    payload.byteLength,
  );
  const version = payload[0];
  if (version === 1) {
    if (payload.length < 32) return { timescale: 1000 };
    const timescale = view.getUint32(20) || 1000;
    const duration = readUint64(view, 24);
    return {
      timescale,
      durationSeconds: duration > 0 ? duration / timescale : undefined,
    };
  }
  const timescale = view.getUint32(12) || 1000;
  const duration = view.getUint32(16);
  return {
    timescale,
    durationSeconds: duration > 0 ? duration / timescale : undefined,
  };
}

function parseTkhdTrackId(payload: Uint8Array): number {
  if (payload.length < 16) return 0;
  const view = new DataView(
    payload.buffer,
    payload.byteOffset,
    payload.byteLength,
  );
  const version = payload[0];
  if (version === 1) {
    return payload.length >= 24 ? view.getUint32(20) : 0;
  }
  return view.getUint32(12);
}

function parseEditListDelay(
  edtsPayload: Uint8Array | undefined,
  movieTimescale: number,
): number {
  if (!edtsPayload || movieTimescale <= 0) return 0;
  const elst = findChild(edtsPayload, "elst");
  if (!elst || elst.length < 8) return 0;
  const view = new DataView(elst.buffer, elst.byteOffset, elst.byteLength);
  const version = elst[0];
  const entryCount = view.getUint32(4);
  if (entryCount === 0) return 0;
  if (version === 1) {
    if (elst.length < 28) return 0;
    const segDuration = readUint64(view, 8);
    const mediaTime = view.getBigInt64(16);
    if (mediaTime === -1n) return segDuration / movieTimescale;
    return 0;
  }
  if (elst.length < 20) return 0;
  const segDuration = view.getUint32(8);
  const mediaTime = view.getInt32(12);
  if (mediaTime === -1) return segDuration / movieTimescale;
  return 0;
}

function parseMdhd(payload: Uint8Array): {
  timescale: number;
  language?: string;
} {
  if (payload.length < 22) return { timescale: 1000 };
  const view = new DataView(
    payload.buffer,
    payload.byteOffset,
    payload.byteLength,
  );
  const version = payload[0];
  if (version === 1) {
    if (payload.length < 34) return { timescale: 1000 };
    return {
      timescale: view.getUint32(20) || 1000,
      language: decodeIso639Packed(view.getUint16(32)),
    };
  }
  return {
    timescale: view.getUint32(12) || 1000,
    language: decodeIso639Packed(view.getUint16(20)),
  };
}

function parseHdlr(payload: Uint8Array): {
  type: Mp4TrackType;
  name?: string;
} {
  if (payload.length < 12) return { type: "other" };
  const handler = readFourCC(payload, 8);
  let type: Mp4TrackType = "other";
  if (handler === "vide") type = "video";
  else if (handler === "soun") type = "audio";
  else if (handler === "sbtl" || handler === "text" || handler === "subt") {
    type = "subtitle";
  }

  let name: string | undefined;
  if (payload.length > 24) {
    const rawName = payload.subarray(24);
    const pascalLen = rawName[0];
    const textBytes =
      pascalLen > 0 && pascalLen === rawName.length - 1
        ? rawName.subarray(1)
        : rawName;
    name = cleanTrackName(decodeTrimmedText(textBytes));
  }
  return { type, name };
}

function parseStsdCodec(payload: Uint8Array): string {
  if (payload.length < 16) return "";
  const view = new DataView(
    payload.buffer,
    payload.byteOffset,
    payload.byteLength,
  );
  const entryCount = view.getUint32(4);
  if (entryCount === 0) return "";
  const firstEntry = parseBoxHeader(payload, 8);
  return firstEntry?.type ?? "";
}

function parseSubtitleSamples(
  stbl: Uint8Array,
  timescale: number,
  editDelaySeconds: number,
): Mp4Sample[] {
  const stts = findChild(stbl, "stts");
  const stsc = findChild(stbl, "stsc");
  const stsz = findChild(stbl, "stsz");
  const stco = findChild(stbl, "stco");
  const co64 = findChild(stbl, "co64");
  if (!stts || !stsc || !stsz || (!stco && !co64)) return [];
  if (stts.length < 8 || stsc.length < 8 || stsz.length < 12) return [];

  const stszView = new DataView(stsz.buffer, stsz.byteOffset, stsz.byteLength);
  const defaultSize = stszView.getUint32(4);
  const sampleCount = stszView.getUint32(8);
  if (sampleCount === 0) return [];
  const sampleSizes: number[] = new Array(sampleCount);
  if (defaultSize > 0) {
    sampleSizes.fill(defaultSize);
  } else {
    if (stsz.length < 12 + sampleCount * 4) return [];
    for (let i = 0; i < sampleCount; i++) {
      sampleSizes[i] = stszView.getUint32(12 + i * 4);
    }
  }

  const chunkOffsets: number[] = [];
  if (stco && stco.length >= 8) {
    const view = new DataView(stco.buffer, stco.byteOffset, stco.byteLength);
    const count = view.getUint32(4);
    if (stco.length < 8 + count * 4) return [];
    for (let i = 0; i < count; i++) {
      chunkOffsets.push(view.getUint32(8 + i * 4));
    }
  } else if (co64 && co64.length >= 8) {
    const view = new DataView(co64.buffer, co64.byteOffset, co64.byteLength);
    const count = view.getUint32(4);
    if (co64.length < 8 + count * 8) return [];
    for (let i = 0; i < count; i++) {
      chunkOffsets.push(readUint64(view, 8 + i * 8));
    }
  }
  if (chunkOffsets.length === 0) return [];

  const stscView = new DataView(stsc.buffer, stsc.byteOffset, stsc.byteLength);
  const stscCount = stscView.getUint32(4);
  if (stsc.length < 8 + stscCount * 12 || stscCount === 0) return [];
  const stscEntries: { firstChunk: number; samplesPerChunk: number }[] = [];
  for (let i = 0; i < stscCount; i++) {
    const firstChunk = stscView.getUint32(8 + i * 12);
    const samplesPerChunk = stscView.getUint32(8 + i * 12 + 4);
    if (firstChunk > 0 && samplesPerChunk > 0) {
      stscEntries.push({ firstChunk: firstChunk - 1, samplesPerChunk });
    }
  }
  if (stscEntries.length === 0) return [];

  const sttsView = new DataView(stts.buffer, stts.byteOffset, stts.byteLength);
  const sttsCount = sttsView.getUint32(4);
  if (stts.length < 8 + sttsCount * 8 || sttsCount === 0) return [];
  const sttsRuns: { count: number; delta: number }[] = [];
  for (let i = 0; i < sttsCount; i++) {
    sttsRuns.push({
      count: sttsView.getUint32(8 + i * 8),
      delta: sttsView.getUint32(8 + i * 8 + 4),
    });
  }

  const samples: Mp4Sample[] = [];
  let sampleIdx = 0;
  let runIdx = 0;
  let runRemaining = sttsRuns[0]?.count ?? 0;
  let runDelta = sttsRuns[0]?.delta ?? 0;
  let tick = 0;
  let entryIdx = 0;

  for (
    let chunkIdx = 0;
    chunkIdx < chunkOffsets.length && sampleIdx < sampleCount;
    chunkIdx++
  ) {
    while (
      entryIdx + 1 < stscEntries.length &&
      chunkIdx >= stscEntries[entryIdx + 1].firstChunk
    ) {
      entryIdx++;
    }
    const countInChunk = stscEntries[entryIdx].samplesPerChunk;
    let offset = chunkOffsets[chunkIdx];
    for (let j = 0; j < countInChunk && sampleIdx < sampleCount; j++) {
      while (runRemaining === 0 && runIdx + 1 < sttsRuns.length) {
        runIdx++;
        runRemaining = sttsRuns[runIdx].count;
        runDelta = sttsRuns[runIdx].delta;
      }
      const size = sampleSizes[sampleIdx];
      const durationTicks = runRemaining > 0 ? runDelta : 0;
      if (runRemaining > 0) runRemaining--;
      samples.push({
        time: editDelaySeconds + tick / timescale,
        duration: durationTicks / timescale,
        offset,
        size,
      });
      tick += durationTicks;
      offset += size;
      sampleIdx++;
    }
  }

  return [...samples].sort((a, b) => a.time - b.time);
}

/** Decodes an MP4 tx3g (mov_text) or wvtt sample payload into plain subtitle text. */
export function decodeMp4SubtitlePayload(
  data: Uint8Array,
  format: Mp4SubtitleFormat,
): string | undefined {
  if (format === "tx3g") {
    if (data.length < 2) return undefined;
    const view = new DataView(data.buffer, data.byteOffset, data.byteLength);
    const textLen = view.getUint16(0);
    if (textLen === 0 || 2 + textLen > data.length) return undefined;
    const raw = new TextDecoder().decode(data.subarray(2, 2 + textLen));
    return cleanSubtitleText(raw);
  }

  const lines: string[] = [];
  for (const box of childBoxes(data)) {
    if (box.type !== "vttc") continue;
    const payl = findChild(box.data, "payl");
    if (!payl) continue;
    const text = cleanSubtitleText(new TextDecoder().decode(payl));
    if (text && !lines.includes(text)) lines.push(text);
  }
  return lines.length > 0 ? lines.join("\n") : undefined;
}

export class Mp4File {
  private readonly subtitleTracks = new Map<number, Mp4Track>();

  private constructor(
    private readonly reader: RangeReader,
    readonly info: Mp4Info,
  ) {
    for (const track of info.tracks) {
      if (track.type === "subtitle") {
        this.subtitleTracks.set(track.number, track);
      }
    }
  }

  static async open(reader: RangeReader): Promise<Mp4File> {
    let at = 0;
    let sawSignature = false;
    let moovOffset: number | undefined;
    let moovSize = 0;

    for (let i = 0; i < MAX_TOP_LEVEL_BOXES; i++) {
      const head = await reader.read(at, 16);
      if (head.length < 8) break;
      const header = parseBoxHeader(head, 0);
      if (!header) break;
      if (i === 0 && !VALID_TOP_LEVEL_BOXES.has(header.type)) {
        throw new Error("Not an MP4 file");
      }
      if (header.type === "ftyp" || header.type === "moov") {
        sawSignature = true;
      }
      if (header.type === "moov") {
        if (!header.hasExplicitSize) {
          if (
            reader.size === undefined ||
            reader.size <= at + header.headerLength
          ) {
            throw new Error("Invalid moov box size");
          }
          moovOffset = at + header.headerLength;
          moovSize = reader.size - moovOffset;
        } else {
          moovOffset = at + header.headerLength;
          moovSize = header.size - header.headerLength;
        }
        break;
      }
      if (!header.hasExplicitSize) break;
      at += header.size;
      if (reader.size !== undefined && at >= reader.size) break;
    }

    if (!sawSignature || moovOffset === undefined || moovSize <= 0) {
      throw new Error("Not an MP4 file");
    }
    if (moovSize > MAX_MOOV_BYTES) {
      throw new Error("MP4 moov box too large");
    }

    const moov = await reader.read(moovOffset, moovSize);
    if (moov.length < moovSize) {
      throw new Error("Truncated MP4 moov box");
    }

    const mvhd = findChild(moov, "mvhd");
    const movieMeta = mvhd ? parseMvhd(mvhd) : { timescale: 1000 };
    const tracks: Mp4Track[] = [];

    for (const box of childBoxes(moov)) {
      if (box.type !== "trak") continue;
      const tkhd = findChild(box.data, "tkhd");
      const mdia = findChild(box.data, "mdia");
      if (!tkhd || !mdia) continue;

      const trackNumber = parseTkhdTrackId(tkhd);
      if (trackNumber <= 0) continue;
      const mdhdPayload = findChild(mdia, "mdhd");
      const hdlrPayload = findChild(mdia, "hdlr");
      if (!hdlrPayload) continue;

      const { timescale, language: mdhdLang } = mdhdPayload
        ? parseMdhd(mdhdPayload)
        : { timescale: 1000 };
      const elngPayload = findChild(mdia, "elng");
      const elngLang =
        elngPayload && elngPayload.length > 4
          ? decodeTrimmedText(elngPayload.subarray(4))
          : undefined;
      const { type, name: hdlrName } = parseHdlr(hdlrPayload);
      const udta = findChild(box.data, "udta");
      const udtaName = udta
        ? cleanTrackName(
            decodeTrimmedText(findChild(udta, "name") ?? new Uint8Array(0)),
          )
        : undefined;

      const minf = findChild(mdia, "minf");
      const stbl = minf ? findChild(minf, "stbl") : undefined;
      const stsd = stbl ? findChild(stbl, "stsd") : undefined;
      const codec = stsd ? parseStsdCodec(stsd) : "";
      const editDelay = parseEditListDelay(
        findChild(box.data, "edts"),
        movieMeta.timescale,
      );

      let samples: Mp4Sample[] | undefined;
      if (type === "subtitle" && stbl && mp4SubtitleFormat({ codec })) {
        samples = parseSubtitleSamples(stbl, timescale, editDelay);
      }

      tracks.push({
        number: trackNumber,
        type,
        codec,
        language: elngLang || mdhdLang,
        name: udtaName || hdlrName,
        samples,
      });
    }

    return new Mp4File(reader, {
      size: reader.size ?? 0,
      durationSeconds: movieMeta.durationSeconds,
      tracks,
    });
  }

  async readSubtitleRange(
    trackNumber: number,
    from: number,
    until: number,
    handlers: {
      onCue: (cue: TextCue) => void;
      signal?: AbortSignal;
      stopBefore?: boolean;
    },
  ): Promise<{
    firstTime: number | undefined;
    lastTime: number;
    reachedEnd: boolean;
  }> {
    const track = this.subtitleTracks.get(trackNumber);
    const format = track ? mp4SubtitleFormat(track) : undefined;
    const samples = track?.samples;
    if (!track || !format || !samples || samples.length === 0) {
      return { firstTime: undefined, lastTime: from, reachedEnd: true };
    }

    // Binary search for the first sample whose end timestamp exceeds `from`.
    let lo = 0;
    let hi = samples.length;
    while (lo < hi) {
      const mid = (lo + hi) >> 1;
      const sample = samples[mid];
      if (sample.time + sample.duration <= from) {
        lo = mid + 1;
      } else {
        hi = mid;
      }
    }

    let firstTime: number | undefined;
    let lastTime = from;
    for (let i = lo; i < samples.length; i++) {
      handlers.signal?.throwIfAborted();
      const sample = samples[i];
      if (handlers.stopBefore ? sample.time >= until : sample.time > until) {
        return { firstTime, lastTime, reachedEnd: false };
      }
      firstTime ??= sample.time;
      lastTime = sample.time + sample.duration;
      if (sample.size === 0 || sample.size > MAX_SUBTITLE_SAMPLE_BYTES)
        continue;
      const payload = await this.reader.read(sample.offset, sample.size);
      const text = decodeMp4SubtitlePayload(payload, format);
      if (text) {
        handlers.onCue({
          start: sample.time,
          end: sample.time + Math.max(sample.duration, 0.2),
          text,
        });
      }
    }

    return { firstTime, lastTime, reachedEnd: true };
  }
}
