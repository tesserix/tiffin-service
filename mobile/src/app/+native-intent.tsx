// The system browser completes PKCE in memory. Never route callback parameters into a screen.
export function redirectSystemPath({ path }: { path: string; initial: boolean }) {
  return path.startsWith("app.tesserix.tiffin://callback") ? "/account" : path;
}
