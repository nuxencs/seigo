import { expect, test } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";
import { LoginPage } from "../src/pages/LoginPage";

test("OIDC-only login presents an explicit action without a password form", () => {
  const html = renderToStaticMarkup(<LoginPage onComplete={() => {}} methods={{ password_enabled: false, oidc_enabled: true, provider_name: "TSIDP" }} />);
  expect(html).toContain("Sign in with TSIDP");
  expect(html).not.toContain('type="password"');
  expect(html).not.toContain('http-equiv="refresh"');
});
