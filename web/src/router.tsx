import { createRootRoute, createRoute, createRouter, lazyRouteComponent, Navigate } from "@tanstack/react-router";
import { App } from "./App";
import type { ActivityKind, InventoryMediaType, InventoryPageView } from "./lib/api";

const rootRoute = createRootRoute({
  component: App,
  notFoundComponent: () => <Navigate to="/" replace />,
});

const authenticatedRoute = createRoute({
  getParentRoute: () => rootRoute,
  id: "authenticated",
  component: lazyRouteComponent(() => import("./components/AppShell"), "AppShell"),
});

const inventoryViews = new Set<InventoryPageView>(["all", "review", "conflict", "suggested", "dismissed", "unmatched", "matched"]);
const inventoryMediaTypes = new Set<InventoryMediaType>(["all", "movie", "episode"]);

export const matchesRoute = createRoute({
  getParentRoute: () => authenticatedRoute,
  path: "/matches",
  validateSearch: (search: Record<string, unknown>) => {
    const view = inventoryViews.has(search.view as InventoryPageView) ? search.view as InventoryPageView : "review";
    const media = inventoryMediaTypes.has(search.media as InventoryMediaType) ? search.media as InventoryMediaType : "all";
    const parsedPage = Number(search.page);
    const query = typeof search.query === "string" ? search.query.trim().slice(0, 100) : "";
    return { view, media, query, page: Number.isInteger(parsedPage) && parsedPage > 0 ? parsedPage : 1 };
  },
  component: lazyRouteComponent(() => import("./pages/MatchesPage"), "MatchesPage"),
});

const activityKinds = new Set<ActivityKind>(["all", "playback", "conflict", "run"]);

export const peopleRoute = createRoute({
  getParentRoute: () => authenticatedRoute,
  path: "/people",
  validateSearch: (search: Record<string, unknown>): { variant?: "A" | "B" | "C" | "D" | "E" } => ({
    variant: import.meta.env.DEV && (search.variant === "A" || search.variant === "B" || search.variant === "C" || search.variant === "D" || search.variant === "E") ? search.variant : undefined,
  }),
  component: lazyRouteComponent(() => import("./pages/PeoplePage"), "PeoplePage"),
});

export const activityRoute = createRoute({
  getParentRoute: () => authenticatedRoute,
  path: "/activity",
  validateSearch: (search: Record<string, unknown>) => {
    const kind = activityKinds.has(search.kind as ActivityKind) ? search.kind as ActivityKind : "all";
    const parsedPage = Number(search.page);
    return { kind, page: Number.isInteger(parsedPage) && parsedPage > 0 ? parsedPage : 1 };
  },
  component: lazyRouteComponent(() => import("./pages/ActivityPage"), "ActivityPage"),
});

const routes = [
  createRoute({ getParentRoute: () => authenticatedRoute, path: "/", component: lazyRouteComponent(() => import("./pages/OverviewPage"), "OverviewPage") }),
  createRoute({ getParentRoute: () => authenticatedRoute, path: "/connections", component: lazyRouteComponent(() => import("./pages/ConnectionsPage"), "ConnectionsPage") }),
  peopleRoute,
  matchesRoute,
  createRoute({ getParentRoute: () => authenticatedRoute, path: "/sync", component: lazyRouteComponent(() => import("./pages/SyncPage"), "SyncPage") }),
  activityRoute,
  createRoute({ getParentRoute: () => authenticatedRoute, path: "/settings", component: lazyRouteComponent(() => import("./pages/SettingsPage"), "SettingsPage") }),
];

const routeTree = rootRoute.addChildren([authenticatedRoute.addChildren(routes)]);

export const router = createRouter({ routeTree, defaultPreload: "intent" });

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}
