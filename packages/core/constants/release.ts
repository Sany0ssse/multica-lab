// Modified by Multica community fork contributors.
// A documentation link is not a binary release channel. Both the web and
// Desktop hosts must explicitly configure a compatible release source.
export function forkReleaseRepository(value?: string): string | null {
  const repo = value?.trim().toLowerCase();
  if (!repo || repo === "multica-ai/multica") return null;
  return /^[a-z\d][a-z\d_.-]*\/[a-z\d][a-z\d_.-]*$/.test(repo) ? repo : null;
}
