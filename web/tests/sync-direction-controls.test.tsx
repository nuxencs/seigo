import { describe, expect, test } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";
import { ProviderMark } from "../src/components/ProviderMark";
import { SyncDirectionField } from "../src/components/SyncDirectionField";
import { SyncDirectionIcon } from "../src/components/SyncDirectionIcon";
import { SyncDirectionPill } from "../src/components/SyncDirectionPill";

describe("sync direction controls", () => {
  test("account inheritance selects Server default without making it available for server settings", () => {
    const inherited = renderToStaticMarkup(<SyncDirectionField allowDefault label="Sync direction for Alex" onChange={() => {}} value={null} />);
    expect(inherited).toContain('<option value="default" selected="">Server default</option>');
    expect(inherited).toContain("Sync direction for Alex");

    const server = renderToStaticMarkup(<SyncDirectionField label="Sync direction for Plex" onChange={() => {}} value="send_only" />);
    expect(server).not.toContain('value="default"');
    expect(server).toContain('<option value="send_only" selected="">Send only</option>');

    const override = renderToStaticMarkup(<SyncDirectionField allowDefault label="Sync direction for Alex" onChange={() => {}} value="send_receive" />);
    expect(override).toContain('<option value="send_receive" selected="">Send and receive</option>');
    expect(override).not.toContain('<option value="default" selected="">');
  });

  test("busy and invalid states preserve the field name and associated help", () => {
    const html = renderToStaticMarkup(<SyncDirectionField aria-describedby="direction-error" aria-invalid busy description="Accounts follow this default unless overridden." descriptionHidden={false} label="Sync direction for Plex" onChange={() => {}} value="send_receive" />);
    expect(html).toContain("Sync direction for Plex");
    expect(html).toContain('aria-busy="true"');
    expect(html).toContain('disabled=""');
    expect(html).toContain('aria-invalid="true"');
    const helpID = html.match(/<small id="([^"]+)"/)?.[1];
    expect(helpID).toBeDefined();
    expect(html).toContain(`aria-describedby="direction-error ${helpID}"`);
  });

  test("both directions have readable icons and neutral labels", () => {
    for (const direction of ["send_only", "send_receive"] as const) {
      const label = direction === "send_only" ? "Send only" : "Send and receive";
      const icon = renderToStaticMarkup(<SyncDirectionIcon direction={direction} />);
      expect(icon).toContain(`<span class="sr-only">${label}</span>`);
      expect(icon).toContain(`title="${label}. Supplies`);

      const pill = renderToStaticMarkup(<SyncDirectionPill direction={direction} />);
      expect(pill).toContain("pill--neutral");
      expect(pill).not.toContain('class="sr-only"');
      expect(pill).toContain(label);
    }
  });

  test("provider marks support decorative and named contexts with an unknown fallback", () => {
    const dot = renderToStaticMarkup(<ProviderMark />);
    expect(dot).toContain("provider-mark--unknown");
    expect(dot).toContain('aria-hidden="true"');
    const tile = renderToStaticMarkup(<ProviderMark kind="plex" label="Plex" variant="tile" />);
    expect(tile).toContain('role="img"');
    expect(tile).toContain('aria-label="Plex"');
    expect(tile).not.toContain('aria-hidden="true"');
  });
});
