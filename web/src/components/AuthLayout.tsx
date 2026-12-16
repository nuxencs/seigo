import type { ReactNode } from "react";
import { BrandLogo } from "./BrandLogo";

type AuthLayoutProps = {
  title: string;
  description?: string;
  children: ReactNode;
};

export function AuthLayout({ title, description, children }: AuthLayoutProps) {
  return (
    <main className="auth-layout">
      <section className="auth-summary" aria-labelledby="product-name">
        <div className="auth-wordmark" id="product-name">
          <span className="sr-only">seigo</span>
          <BrandLogo className="auth-wordmark__logo" />
        </div>
        <div>
          <h1>Keep watch state in sync.</h1>
          <p>One small service for Plex, Jellyfin, and Emby.</p>
        </div>
      </section>
      <section className="auth-panel">
        <div className="auth-panel__inner">
          <header className="auth-panel__header">
            <h2>{title}</h2>
            {description && <p className="auth-description">{description}</p>}
          </header>
          {children}
        </div>
      </section>
    </main>
  );
}
