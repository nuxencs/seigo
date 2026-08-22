import { describe, expect, test } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";
import { WorkingIcon } from "../src/components/WorkingIcon";

describe("WorkingIcon", () => {
  test("uses a declarative active class that survives remounts", () => {
    const active = renderToStaticMarkup(<WorkingIcon active />);
    const idle = renderToStaticMarkup(<WorkingIcon active={false} />);

    expect(active).toContain("working-icon--active");
    expect(idle).not.toContain("working-icon--active");
  });
});
