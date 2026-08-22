import type { AccountItem, MatchCandidate, ServerItem } from "./api";

type MatchableItem = AccountItem | ServerItem;

export function plainMatchStatus(status: MatchableItem["match_status"] | MatchCandidate["status"]) { return status === "automatic" ? "Automatic" : status === "manual" ? "Manual" : status === "suggested" ? "Suggested" : status === "conflict" ? "Conflict" : "Unmatched"; }

export function displayMediaTitle(item: MatchableItem) { return item.media_type === "episode" ? `${item.series_title} S${String(item.season_number ?? 0).padStart(2, "0")}E${String(item.episode_number ?? 0).padStart(2, "0")} - ${item.title}` : `${item.title}${item.year ? ` (${item.year})` : ""}`; }

export function identityLabel(item: MatchableItem) {
  const ids = item.media_type === "episode" ? item.series_ids : item.direct_ids;
  if (ids.length > 0) return ids.map((value) => `${value.namespace}:${value.value}`).join(", ");
  return item.path || "No strong ID";
}
