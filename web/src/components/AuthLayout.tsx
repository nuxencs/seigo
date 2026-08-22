import { CheckCircle2 } from "lucide-react";
import type { ReactNode } from "react";

type AuthLayoutProps = {
  title: string;
  description: string;
  children: ReactNode;
};

export function AuthLayout({ title, description, children }: AuthLayoutProps) {
  return (
    <main className="auth-layout">
      <section className="auth-summary" aria-labelledby="product-name">
        <div className="auth-wordmark" id="product-name">seigo</div>
        <div>
          <h1>Keep watch state in sync.</h1>
          <p>One small service for Plex, Jellyfin, and Emby.</p>
          <ul>
            <li><CheckCircle2 aria-hidden="true" /> One administrator</li>
            <li><CheckCircle2 aria-hidden="true" /> Safe first-sync preview</li>
            <li><CheckCircle2 aria-hidden="true" /> Automatic checks and retries</li>
          </ul>
        </div>
      </section>
      <section className="auth-panel">
        <div className="auth-panel__inner">
          <h2>{title}</h2>
          <p className="auth-description">{description}</p>
          {children}
        </div>
        <p className="auth-footnote">Local authentication. Your password stays on this server.</p>
      </section>
    </main>
  );
}
