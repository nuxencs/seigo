import { expect, test } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";
import { AuthLayout } from "../src/components/AuthLayout";
import { BrandLogo, BrandMark } from "../src/components/BrandLogo";

test("BrandLogo keeps the wordmark decorative and exposes the rest group for collapse fade", () => {
  const html = renderToStaticMarkup(
    <BrandLogo className="sidebar__brand-logo" restClassName="sidebar__brand-rest" />,
  );
  expect(html).toContain('aria-hidden="true"');
  expect(html).toContain('class="sidebar__brand-logo"');
  expect(html).toContain('class="sidebar__brand-rest"');
});

test("BrandMark renders as a decorative SVG", () => {
  const html = renderToStaticMarkup(<BrandMark />);
  expect(html).toContain('aria-hidden="true"');
  expect(html).toContain('viewBox="0 52 220 258"');
});

test("AuthLayout retains the accessible product name alongside the SVG wordmark", () => {
  const html = renderToStaticMarkup(
    <AuthLayout title="Sign in">
      <div />
    </AuthLayout>,
  );
  expect(html).toContain('id="product-name"');
  expect(html).toContain('<span class="sr-only">seigo</span>');
  expect(html).toContain('class="auth-wordmark__logo"');
});
