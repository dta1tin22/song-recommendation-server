import { PATHS } from "@/app/routes/paths";

/** "Electronic---House" is shown as "House". */
export function genreLabel(genre: string): string {
  const at = genre.indexOf("---");
  return at < 0 ? genre : genre.slice(at + 3);
}

export function genreSearchPath(genre: string): string {
  return `${PATHS.home}?${new URLSearchParams({ genre })}`;
}
