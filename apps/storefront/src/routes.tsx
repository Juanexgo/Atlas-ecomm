// Code-based TanStack Router tree (no codegen plugin needed). Routes are declared
// with literal paths + concrete components so the router infers a fully typed tree
// (which makes <Link to> and useParams type-safe across the app).
import {
  createRootRoute, createRoute, createRouter, Outlet, Link,
} from "@tanstack/react-router";
import { lazy, Suspense, type ComponentType, type ReactNode } from "react";
import { ThemeToggle } from "@atlas/ui";
import { useCart } from "./store/cart";
import { useAuth } from "./store/auth";
import { useWishlist } from "./store/wishlist";

const LandingPage = lazy(() => import("./pages/Landing").then((m) => ({ default: m.LandingPage })));
const ProductListingPage = lazy(() => import("./pages/ProductListing").then((m) => ({ default: m.ProductListingPage })));
const ProductDetailPage = lazy(() => import("./pages/ProductDetail").then((m) => ({ default: m.ProductDetailPage })));
const CartPage = lazy(() => import("./pages/CartPage").then((m) => ({ default: m.CartPage })));
const CheckoutPage = lazy(() => import("./pages/CheckoutPage").then((m) => ({ default: m.CheckoutPage })));
const CheckoutSuccessPage = lazy(() => import("./pages/CheckoutSuccessPage").then((m) => ({ default: m.CheckoutSuccessPage })));
const LoginPage = lazy(() => import("./pages/LoginPage").then((m) => ({ default: m.LoginPage })));
const RegisterPage = lazy(() => import("./pages/RegisterPage").then((m) => ({ default: m.RegisterPage })));
const AccountPage = lazy(() => import("./pages/AccountPage").then((m) => ({ default: m.AccountPage })));
const OrderTrackingPage = lazy(() => import("./pages/OrderTrackingPage").then((m) => ({ default: m.OrderTrackingPage })));
const WishlistPage = lazy(() => import("./pages/WishlistPage").then((m) => ({ default: m.WishlistPage })));

function RootLayout() {
  const count = useCart((s) => s.count());
  const saved = useWishlist((s) => s.items.length);
  const authed = useAuth((s) => s.isAuthenticated());

  return (
    <div className="flex min-h-screen flex-col">
      <div className="bg-foreground px-4 py-2 text-center text-[11px] font-semibold uppercase tracking-[0.18em] text-background">
        Free shipping on orders over $75 <span className="mx-2 opacity-50">|</span> Easy returns within 30 days
      </div>

      <header className="sticky top-0 z-30 border-b border-border/70 bg-background/90 backdrop-blur-xl">
        <div className="mx-auto flex max-w-7xl items-center justify-between gap-6 px-5 py-4 sm:px-8">
          <Link to="/" className="group flex items-center gap-2">
            <img src="/brand-mark.svg" alt="" className="h-8 w-8 rounded-lg transition-transform group-hover:scale-105" />
            <span className="text-lg font-bold tracking-[-0.05em]">ATLAS</span>
          </Link>

          <nav className="hidden items-center gap-7 text-sm font-medium md:flex">
            <Link to="/products" className="transition-colors hover:text-primary">New &amp; notable</Link>
            <Link to="/products" search={{ category: "apparel" }} className="transition-colors hover:text-primary">Apparel</Link>
            <Link to="/products" search={{ category: "home" }} className="transition-colors hover:text-primary">Home</Link>
            <Link to="/products" search={{ category: "electronics" }} className="transition-colors hover:text-primary">Tech</Link>
          </nav>

          <nav className="flex items-center gap-1 sm:gap-2">
            <HeaderLink to="/products" label="Search">
              <SearchIcon />
            </HeaderLink>
            <HeaderLink to="/wishlist" label={`Wishlist with ${saved} saved items`}>
              <HeartIcon />
              {saved > 0 && <Count>{saved}</Count>}
            </HeaderLink>
            <HeaderLink to="/cart" label={`Cart with ${count} items`}>
              <BagIcon />
              {count > 0 && <Count>{count}</Count>}
            </HeaderLink>
            <HeaderLink to={authed ? "/account" : "/login"} label={authed ? "Account" : "Sign in"}>
              <UserIcon />
            </HeaderLink>
            <span className="hidden sm:block"><ThemeToggle /></span>
          </nav>
        </div>
      </header>

      <main className="mx-auto w-full max-w-7xl flex-1 px-5 py-8 sm:px-8 sm:py-10"><Outlet /></main>

      <footer className="mt-14 border-t border-border bg-muted/35">
        <div className="mx-auto grid max-w-7xl gap-10 px-5 py-12 sm:px-8 md:grid-cols-[1.4fr_1fr_1fr_1fr]">
          <div>
            <Link to="/" className="inline-flex items-center gap-2 text-lg font-bold tracking-[-0.05em]">
              <img src="/brand-mark.svg" alt="" className="h-7 w-7 rounded-md" />
              ATLAS
            </Link>
            <p className="mt-3 max-w-xs text-sm leading-6 text-muted-foreground">
              Thoughtful finds for every part of your day. Useful, well-made, and easy to love.
            </p>
          </div>
          <FooterColumn title="Shop">
            <Link to="/products">All products</Link>
            <Link to="/products" search={{ category: "apparel" }}>Apparel</Link>
            <Link to="/products" search={{ category: "home" }}>Home</Link>
          </FooterColumn>
          <FooterColumn title="Help">
            <Link to="/account">Your account</Link>
            <Link to="/wishlist">Wishlist</Link>
            <Link to="/cart">Cart</Link>
          </FooterColumn>
          <FooterColumn title="Good to know">
            <span>Secure checkout</span>
            <span>30-day returns</span>
            <span>Live inventory</span>
          </FooterColumn>
        </div>
        <div className="border-t border-border px-5 py-4 text-center text-xs text-muted-foreground">
          Atlas Goods. Built for the things worth keeping.
        </div>
      </footer>
    </div>
  );
}

const rootRoute = createRootRoute({ component: RootLayout });
const p = () => rootRoute;

function page(Component: ComponentType) {
  return function LazyPage() {
    return (
      <Suspense fallback={<RouteFallback />}>
        <Component />
      </Suspense>
    );
  };
}

const routeTree = rootRoute.addChildren([
  createRoute({ getParentRoute: p, path: "/", component: page(LandingPage) }),
  createRoute({
    getParentRoute: p,
    path: "/products",
    component: page(ProductListingPage),
    validateSearch: (search: Record<string, unknown>) => ({
      ...(typeof search.q === "string" ? { q: search.q } : {}),
      ...(typeof search.category === "string" ? { category: search.category } : {}),
    }),
  }),
  createRoute({ getParentRoute: p, path: "/products/$slug", component: page(ProductDetailPage) }),
  createRoute({ getParentRoute: p, path: "/cart", component: page(CartPage) }),
  createRoute({ getParentRoute: p, path: "/checkout", component: page(CheckoutPage) }),
  createRoute({ getParentRoute: p, path: "/checkout/success", component: page(CheckoutSuccessPage) }),
  createRoute({ getParentRoute: p, path: "/login", component: page(LoginPage) }),
  createRoute({ getParentRoute: p, path: "/register", component: page(RegisterPage) }),
  createRoute({ getParentRoute: p, path: "/account", component: page(AccountPage) }),
  createRoute({ getParentRoute: p, path: "/orders/$slug", component: page(OrderTrackingPage) }),
  createRoute({ getParentRoute: p, path: "/wishlist", component: page(WishlistPage) }),
]);

export const router = createRouter({ routeTree, defaultPreload: "intent" });

declare module "@tanstack/react-router" {
  interface Register { router: typeof router }
}

function HeaderLink({
  to,
  label,
  children,
}: {
  to: "/products" | "/wishlist" | "/cart" | "/account" | "/login";
  label: string;
  children: ReactNode;
}) {
  return (
    <Link
      to={to}
      aria-label={label}
      className="relative flex h-9 w-9 items-center justify-center rounded-full transition-colors hover:bg-muted hover:text-primary"
    >
      {children}
    </Link>
  );
}

function Count({ children }: { children: ReactNode }) {
  return (
    <span className="absolute -right-1 -top-1 flex h-4 min-w-4 items-center justify-center rounded-full bg-primary px-1 text-[10px] font-bold text-primary-foreground">
      {children}
    </span>
  );
}

function FooterColumn({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-2 text-sm text-muted-foreground [&_a:hover]:text-foreground">
      <h2 className="mb-1 text-xs font-bold uppercase tracking-[0.18em] text-foreground">{title}</h2>
      {children}
    </div>
  );
}

function RouteFallback() {
  return (
    <div className="grid min-h-[360px] place-items-center">
      <div className="h-9 w-9 animate-spin rounded-full border-2 border-border border-t-primary" />
    </div>
  );
}

function SearchIcon() {
  return <Icon><circle cx="11" cy="11" r="5" /><path d="m15 15 4 4" /></Icon>;
}

function HeartIcon() {
  return <Icon><path d="M20.8 8.5c0 5-8.8 10-8.8 10s-8.8-5-8.8-10a4.5 4.5 0 0 1 8.1-2.7L12 6.7l.7-.9a4.5 4.5 0 0 1 8.1 2.7Z" /></Icon>;
}

function BagIcon() {
  return <Icon><path d="M5 7h14l1 13H4L5 7Z" /><path d="M9 7a3 3 0 0 1 6 0" /></Icon>;
}

function UserIcon() {
  return <Icon><circle cx="12" cy="8" r="3" /><path d="M5.5 20a6.5 6.5 0 0 1 13 0" /></Icon>;
}

function Icon({ children }: { children: ReactNode }) {
  return (
    <svg viewBox="0 0 24 24" className="h-[18px] w-[18px]" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round">
      {children}
    </svg>
  );
}
