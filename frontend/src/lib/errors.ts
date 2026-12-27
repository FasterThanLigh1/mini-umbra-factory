/** The text of an error from a Go method, ready to show. */
export function messageOf(error: unknown): string {
  const text = error instanceof Error ? error.message : String(error);
  const startsWithFileName = /^[\w-]+\.(md|json)\b/.test(text);
  return startsWithFileName ? text : text.charAt(0).toUpperCase() + text.slice(1);
}
