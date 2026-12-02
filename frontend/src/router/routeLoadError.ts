export function isRouteLoadError(error: unknown): boolean {
  if (!(error instanceof Error)) return false

  return error.name === 'ChunkLoadError' ||
    /Failed to fetch dynamically imported module|Importing a module script failed|error loading dynamically imported module|Loading (?:CSS )?chunk|Unable to preload CSS/i.test(error.message)
}
