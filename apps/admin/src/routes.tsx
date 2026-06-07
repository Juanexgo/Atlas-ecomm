import {
  createRootRoute, createRoute, createRouter, redirect, Outlet, Link, useLocation,
} from "@tanstack/react-router";
import { lazy, Suspense, type ComponentType } from "react";
import { ThemeToggle } from "@atlas/ui";
import { useAuth } from "./store/auth";

const Dashboard = lazy(() => import("./pages/Dashboard").then((m) => ({ default: m.Dashboard })));
const AdminLoginPage = lazy(() => import("./pages/LoginPage").then((m) => ({ default: m.AdminLoginPage })));
const OrdersPage = lazy(() => import("./pages/OrdersPage").then((m) => ({ default: m.OrdersPage })));
const OrderDetailPage = lazy(() => import("./pages/OrderDetailPage").then((m) => ({ default: m.OrderDetailPage })));
const FraudPage = lazy(() => import("./pages/FraudPage").then((m) => ({ default: m.FraudPage })));
const CouponsPage = lazy(() => import("./pages/CouponsPage").then((m) => ({ default: m.CouponsPage })));
const AnalyticsPage = lazy(() => import("./pages/AnalyticsPage").then((m) => ({ default: m.AnalyticsPage })));
const ReturnsPage = lazy(() => import("./pages/ReturnsPage").then((m) => ({ default: m.ReturnsPage })));
const InventoryPage = lazy(() => import("./pages/InventoryPage").then((m) => ({ default: m.InventoryPage })));
const ProductsPage = lazy(() => import("./pages/ProductsPage").then((m) => ({ default: m.ProductsPage })));
const AuditPage = lazy(() => import("./pages/AuditPage").then((m) => ({ default: m.AuditPage })));

const NAV = [
  { to: "/", label: "Live" },
  { to: "/analytics", label: "Analytics" },
  { to: "/orders", label: "Orders" },
  { to: "/products", label: "Products" },
  { to: "/inventory", label: "Inventory" },
  { to: "/fraud", label: "Fraud" },
  { to: "/returns", label: "Returns" },
  { to: "/promotions", label: "Promotions" },
  { to: "/audit", label: "Audit" },
] as const;

function Shell() {
  const { pathname } = useLocation();
  const authed = useAuth((s) => s.isAuthenticated());
  const logout = useAuth((s) => s.logout);

  if (pathname === "/login") {
    return <Outlet />;
  }

  return (
    <div className="flex min-h-screen">
      <aside className="w-56 border-r border-border p-4">
        <p className="mb-6 flex items-center gap-2 text-lg font-semibold">
          <img src={`${import.meta.env.BASE_URL}brand-mark.svg`} alt="" className="h-8 w-8 rounded-lg" />
          Atlas Ops
        </p>
        <nav className="flex flex-col gap-1 text-sm">
          {NAV.map((item) => (
            <Link
              key={item.to}
              to={item.to}
              className="rounded-md px-3 py-2 text-muted-foreground hover:bg-muted hover:text-foreground"
              activeProps={{ className: "rounded-md px-3 py-2 bg-muted text-foreground" }}
            >
              {item.label}
            </Link>
          ))}
        </nav>
      </aside>
      <div className="flex-1">
        <header className="flex items-center justify-between border-b border-border px-6 py-3">
          <span className="text-sm text-muted-foreground">Operations</span>
          <div className="flex items-center gap-3">
            {authed && (
              <button onClick={logout} className="text-sm text-muted-foreground hover:text-foreground">
                Sign out
              </button>
            )}
            <ThemeToggle />
          </div>
        </header>
        <main className="p-6"><Outlet /></main>
      </div>
    </div>
  );
}

const rootRoute = createRootRoute({ component: Shell });
const p = () => rootRoute;

// Route guard: every screen except /login requires an authenticated operator.
// Unauthenticated visits are redirected to /login instead of hitting 401s.
const requireAuth = () => {
  if (!useAuth.getState().isAuthenticated()) {
    throw redirect({ to: "/login" });
  }
};
function page(Component: ComponentType) {
  return function LazyPage() {
    return (
      <Suspense fallback={<RouteFallback />}>
        <Component />
      </Suspense>
    );
  };
}
const guarded = (path: string, component: Parameters<typeof createRoute>[0]["component"]) =>
  createRoute({ getParentRoute: p, path, component, beforeLoad: requireAuth });

const routeTree = rootRoute.addChildren([
  createRoute({ getParentRoute: p, path: "/login", component: page(AdminLoginPage) }),
  guarded("/", page(Dashboard)),
  guarded("/orders", page(OrdersPage)),
  guarded("/orders/$slug", page(OrderDetailPage)),
  guarded("/products", page(ProductsPage)),
  guarded("/fraud", page(FraudPage)),
  guarded("/promotions", page(CouponsPage)),
  guarded("/analytics", page(AnalyticsPage)),
  guarded("/returns", page(ReturnsPage)),
  guarded("/inventory", page(InventoryPage)),
  guarded("/audit", page(AuditPage)),
]);

const basepath = import.meta.env.BASE_URL.replace(/\/$/, "") || "/";

export const router = createRouter({ routeTree, basepath });

declare module "@tanstack/react-router" {
  interface Register { router: typeof router }
}

function RouteFallback() {
  return (
    <div className="grid min-h-[320px] place-items-center">
      <div className="h-8 w-8 animate-spin rounded-full border-2 border-border border-t-primary" />
    </div>
  );
}
