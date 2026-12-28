/**
 * A `fetch` wrapper for Mediabunny's UrlSource that rewrites FlagEnabled = 0 bytes to 1
 * as they stream past, so alternate-language audio tracks marked disabled remain selectable.
 */
export function fetchWithEnabledFlags(
  offsets: readonly number[],
  base: typeof fetch = (...args) => fetch(...args),
): typeof fetch {
  const sorted = [...offsets].sort((a, b) => a - b);
  const last = sorted.at(-1);
  if (last === undefined) return base;
  return async (input, init) => {
    const response = await base(input, init);
    if (
      !response.body ||
      !(response.status === 200 || response.status === 206)
    ) {
      return response;
    }
    const range = /^bytes\s+(\d+)-/.exec(
      response.headers.get("Content-Range") ?? "",
    );
    const start =
      response.status === 206 ? (range ? Number(range[1]) : undefined) : 0;
    if (start === undefined || start > last) return response;
    let position = start;
    const body = response.body.pipeThrough(
      new TransformStream<Uint8Array, Uint8Array>({
        transform(chunk, controller) {
          const end = position + chunk.length;
          let patched: Uint8Array | undefined;
          for (const offset of sorted) {
            if (offset < position || offset >= end) continue;
            const at = offset - position;
            if (chunk[at] !== 0) continue;
            patched ??= chunk.slice();
            patched[at] = 1;
          }
          position = end;
          controller.enqueue(patched ?? chunk);
        },
      }),
    );
    return new Response(body, {
      status: response.status,
      statusText: response.statusText,
      headers: response.headers,
    });
  };
}
