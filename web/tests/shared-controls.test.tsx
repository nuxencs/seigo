import { describe, expect, test } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";
import { ActionPill, PillAction } from "../src/components/ActionPill";
import { Pill, PillButton } from "../src/components/Pill";
import { StatusLabel } from "../src/components/StatusLabel";
import { Toggle } from "../src/components/Toggle";

describe("shared controls", () => {
  test("labels stay non-interactive while pill actions are independent named buttons", () => {
    const label = renderToStaticMarkup(<Pill>Send only</Pill>);
    expect(label).not.toContain("<button");
    const actions = renderToStaticMarkup(<ActionPill actions={<><PillAction aria-label="Accept suggested account">Accept</PillAction><PillAction aria-label="Hide suggested account">Hide</PillAction></>}>Server account</ActionPill>);
    expect(actions.match(/<button\b/g)).toHaveLength(2);
    expect(actions).toContain('aria-label="Accept suggested account"');
    expect(actions).toContain('aria-label="Hide suggested account"');
    expect(actions).not.toMatch(/<button\b[^>]*>(?:(?!<\/button>)[\s\S])*<button\b/);
    const button = renderToStaticMarkup(<PillButton aria-expanded={false} popoverTarget="accounts">Link account</PillButton>);
    expect(button).toContain('type="button"');
    expect(button).toContain('popoverTarget="accounts"');
  });

  test("unknown statuses remain readable without implying success", () => {
    const html = renderToStaticMarkup(<StatusLabel state="waiting_for_server" />);
    expect(html).toContain("Waiting for server");
    expect(html).toContain("pill--neutral");
  });

  test("routine labels stay neutral while actionable states retain their meaning", () => {
    for (const state of ["completed", "succeeded", "applied", "matched", "automatic", "manual", "observation", "write", "preview", "pending"]) {
      expect(renderToStaticMarkup(<StatusLabel state={state} />)).toContain("pill--neutral");
    }
    for (const [state, tone] of [["conflict", "danger"], ["failed", "danger"], ["suggested", "warning"], ["running", "info"]]) {
      expect(renderToStaticMarkup(<StatusLabel state={state} />)).toContain(`pill--${tone}`);
    }
  });

  test("an unlabeled visual toggle still has a name, checked state, and busy lock", () => {
    const html = renderToStaticMarkup(<Toggle busy checked label="Include Movies in sync" labelHidden onChange={() => {}} />);
    expect(html).toContain("Include Movies in sync");
    expect(html).toContain('role="switch"');
    expect(html).toContain('checked=""');
    expect(html).toContain('disabled=""');
    expect(html).toContain('aria-busy="true"');
    expect(html).not.toContain("Included");
  });
});
