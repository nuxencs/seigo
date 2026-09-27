import { expect, test } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";
import { ActivityDetailDialog } from "../src/components/ActivityDetailDialog";

test("check details expose the recorded trigger, scope, results, and error", () => {
  const html = renderToStaticMarkup(<ActivityDetailDialog onClose={() => {}} activity={{
    id: "check-1", kind: "run", state: "degraded", title: "Webhook check degraded",
    detail: "Playback stopped · Plex · 1 failure", at: "2026-09-27T12:00:00Z",
    facts: [
      { label: "Started by", value: "A media server sent a webhook" },
      { label: "Scope", value: "Full playback scan" },
      { label: "Changes sent", value: "0" },
      { label: "Full scan reason", value: "The webhook item was not in the account's scanned library" },
    ], diagnostic: "Plex was unavailable",
  }} />);
  for (const label of ["Started by", "Scope", "Changes sent", "Full scan reason", "Plex was unavailable"]) expect(html).toContain(label);
  expect(html).toContain("A media server sent a webhook");
  expect(html).toContain("Full playback scan");
});
