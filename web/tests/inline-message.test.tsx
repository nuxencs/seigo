import { expect, test } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";
import { Button } from "../src/components/Button";
import { InlineMessage } from "../src/components/InlineMessage";

test("inline errors preserve their form association and a named retry action", () => {
  const html = renderToStaticMarkup(<InlineMessage actions={<Button>Try again</Button>} id="load-error">Server unavailable</InlineMessage>);
  expect(html).toContain('id="load-error"');
  expect(html).toContain('role="alert"');
  expect(html).toContain("Server unavailable");
  expect(html).toMatch(/<button\b[^>]*type="button"[^>]*>Try again<\/button>/);
});

test("informational feedback uses a polite status with an explicit role override", () => {
  expect(renderToStaticMarkup(<InlineMessage tone="info">Checking server</InlineMessage>)).toContain('role="status"');
  expect(renderToStaticMarkup(<InlineMessage role="status">Connection lost</InlineMessage>)).toContain('role="status"');
});
