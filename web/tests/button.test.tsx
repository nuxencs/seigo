import { describe, expect, test } from "bun:test";
import { createRef } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { Button, IconButton } from "../src/components/Button";
import { StatefulButton } from "../src/components/StatefulButton";

describe("Button", () => {
  test("does not submit a surrounding form unless explicitly requested", () => {
    const html = renderToStaticMarkup(<form><Button>Cancel</Button><Button name="action" type="submit" value="save">Save</Button></form>);
    const saveButton = html.match(/<button\b[^>]*>Save<\/button>/)?.[0];

    expect(html).toMatch(/<button\b[^>]*type="button"[^>]*>Cancel<\/button>/);
    expect(saveButton).toContain('type="submit"');
    expect(saveButton).toContain('name="action"');
    expect(saveButton).toContain('value="save"');
  });

  test("forwards a native ref and event handler for focus management", () => {
    const ref = createRef<HTMLButtonElement>();
    const onClick = () => {};
    const button = Button({ children: "Cancel", onClick, ref });

    expect(button.type).toBe("button");
    expect(button.props.ref).toBe(ref);
    expect(button.props.onClick).toBe(onClick);
  });
});

describe("IconButton", () => {
  test("provides the accessible name and tooltip from one label", () => {
    const html = renderToStaticMarkup(<IconButton label="Close details" />);

    expect(html).toContain('aria-label="Close details"');
    expect(html).toContain('title="Close details"');
    expect(html).toContain('type="button"');
  });

  test("keeps explicit accessibility and tooltip overrides", () => {
    const ref = createRef<HTMLButtonElement>();
    const button = IconButton({ label: "Refresh", "aria-label": "Refreshing server", title: "Refresh server", "aria-busy": true, ref });

    expect(button.props["aria-label"]).toBe("Refreshing server");
    expect(button.props.title).toBe("Refresh server");
    expect(button.props["aria-busy"]).toBe(true);
    expect(button.props.ref).toBe(ref);
  });
});

describe("StatefulButton", () => {
  test("uses a non-submit default without disabling an active toggle", () => {
    const html = renderToStaticMarkup(<StatefulButton active activeContent="Hide" idleContent="Show" />);
    const button = html.match(/<button\b[^>]*>/)?.[0];

    expect(button).toContain('type="button"');
    expect(button).not.toContain("disabled");
  });

  test("retains explicit submission and disabled behavior", () => {
    const html = renderToStaticMarkup(<StatefulButton active activeContent="Saving..." disabled idleContent="Save" type="submit" />);
    const button = html.match(/<button\b[^>]*>/)?.[0];

    expect(button).toContain('type="submit"');
    expect(button).toContain("disabled");
  });
});
