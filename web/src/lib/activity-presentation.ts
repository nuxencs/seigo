import type { ActivityItem, ActivityKind } from "./api";

export function activityFilterLabel(value: ActivityKind) {
  return value === "all" ? "All" : value === "run" ? "Checks" : value === "conflict" ? "Problems" : "Playback";
}

export function plainActivityKind(value: ActivityItem["kind"]) {
  return value === "run" ? "Check" : value === "conflict" ? "Problem" : "Playback";
}

export function plainActivityState(value: string) {
  switch (value) {
    case "completed": return "Done";
    case "degraded": return "Problem";
    case "blocked": return "Needs attention";
    case "observation": return "Read";
    case "write": return "Synced";
    default: return sentenceCase(value);
  }
}

function sentenceCase(value: string) {
  const words = value.replaceAll("_", " ").trim().toLowerCase();
  return words ? words[0].toUpperCase() + words.slice(1) : "Unknown";
}
