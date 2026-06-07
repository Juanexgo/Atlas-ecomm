import { useState, type FormEvent } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { motion } from "framer-motion";
import { Button, Card, Skeleton } from "@atlas/ui";
import { formatMoney } from "@atlas/utils";
import { api } from "../lib/api";
import { ProductImage } from "../components/ProductImage";

const fade = (delay = 0) => ({
  initial: { opacity: 0, y: 18 },
  animate: { opacity: 1, y: 0 },
  transition: { delay, duration: 0.55, ease: [0.22, 1, 0.36, 1] as const },
});

const CATEGORIES = [
  {
    label: "Everyday wear",
    category: "apparel",
    image: "https://images.unsplash.com/photo-1523381210434-271e8be1f52b?auto=format&fit=crop&w=900&q=85",
    className: "sm:col-span-2 sm:row-span-2",
  },
  {
    label: "Home refresh",
    category: "home",
    image: "https://images.unsplash.com/photo-1618220179428-22790b461013?auto=format&fit=crop&w=700&q=85",
    className: "",
  },
  {
    label: "Smart essentials",
    category: "electronics",
    image: "https://images.unsplash.com/photo-1523275335684-37898b6baf30?auto=format&fit=crop&w=700&q=85",
    className: "",
  },
];

const SERVICES = [
  { number: "01", title: "Curated to last", body: "Useful pieces selected for quality, comfort, and everyday life." },
  { number: "02", title: "Easy from cart to door", body: "Secure checkout, live inventory, and clear order tracking." },
  { number: "03", title: "Returns without friction", body: "Changed your mind? Send it back within 30 days." },
];

export function LandingPage() {
  const [email, setEmail] = useState("");
  const [joined, setJoined] = useState(false);
  const { data, isLoading } = useQuery({
    queryKey: ["products", { page: 1, featured: true }],
    queryFn: () => api.products({ page: 1 }),
  });
  const featured = data?.items.slice(0, 4) ?? [];

  function joinNewsletter(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setJoined(true);
  }

  return (
    <div className="space-y-24 pb-4">
      <section className="relative isolate min-h-[620px] overflow-hidden bg-[#111827] text-white">
        <motion.div
          initial={{ opacity: 0, scale: 1.03 }}
          animate={{ opacity: 1, scale: 1 }}
          transition={{ duration: 0.8, ease: [0.22, 1, 0.36, 1] }}
          className="absolute inset-0"
        >
          <img
            src="https://images.unsplash.com/photo-1515886657613-9f3515b0c78f?auto=format&fit=crop&w=1800&q=90"
            alt="Editorial model wearing elevated everyday essentials"
            className="h-full w-full object-cover"
          />
          <div className="absolute inset-0 bg-gradient-to-r from-black/78 via-black/42 to-black/10" />
          <div className="absolute inset-x-0 bottom-0 h-32 bg-gradient-to-t from-[#111827] to-transparent" />
        </motion.div>
        <div className="relative flex min-h-[620px] flex-col justify-center px-7 py-16 sm:px-12 lg:px-16">
          <motion.p {...fade()} className="mb-5 text-xs font-bold uppercase tracking-[0.22em] text-white/70">
            Things worth bringing home
          </motion.p>
          <motion.h1 {...fade(0.05)} className="max-w-2xl text-5xl font-semibold leading-none sm:text-7xl">
            The good stuff, all in one place.
          </motion.h1>
          <motion.p {...fade(0.1)} className="mt-6 max-w-lg text-base leading-7 text-white/76 sm:text-lg">
            Clothing, home finds, useful tech, and the little things that make every day feel better.
          </motion.p>
          <motion.div {...fade(0.15)} className="mt-8 flex flex-wrap gap-3">
            <Link to="/products"><Button size="lg" className="rounded-full px-7">Shop all products</Button></Link>
            <Link to="/products" search={{ category: "apparel" }}>
              <Button size="lg" variant="secondary" className="rounded-full bg-white px-7 text-[#111827] hover:bg-white/90">Explore apparel</Button>
            </Link>
          </motion.div>
          <motion.div {...fade(0.2)} className="mt-12 grid max-w-2xl grid-cols-1 gap-3 text-xs font-semibold uppercase tracking-[0.14em] text-white/70 sm:grid-cols-3">
            <span className="border-t border-white/30 pt-3">30-day returns</span>
            <span className="border-t border-white/30 pt-3">Secure checkout</span>
            <span className="border-t border-white/30 pt-3">Live stock</span>
          </motion.div>
        </div>
      </section>

      <section className="space-y-7">
        <SectionHeading eyebrow="Browse by mood" title="Start somewhere good." action="See everything" />
        <div className="grid auto-rows-[230px] gap-4 sm:grid-cols-2">
          {CATEGORIES.map((category, index) => (
            <motion.div key={category.label} {...fade(index * 0.05)} className={category.className}>
              <Link
                to="/products"
                search={{ category: category.category }}
                className="group relative block h-full overflow-hidden rounded-3xl bg-muted"
              >
                <img src={category.image} alt="" className="h-full w-full object-cover transition-transform duration-500 group-hover:scale-105" />
                <div className="absolute inset-0 bg-gradient-to-t from-black/60 via-black/5 to-transparent" />
                <div className="absolute inset-x-0 bottom-0 flex items-center justify-between p-6 text-white">
                  <h3 className="text-2xl font-semibold tracking-[-0.04em]">{category.label}</h3>
                  <span className="flex h-10 w-10 items-center justify-center rounded-full border border-white/50 bg-white/10 text-lg transition group-hover:bg-white group-hover:text-foreground">
                    &rarr;
                  </span>
                </div>
              </Link>
            </motion.div>
          ))}
        </div>
      </section>

      <section className="space-y-7">
        <SectionHeading eyebrow="Fresh on the shelf" title="New and notable." action="Shop the collection" />
        {isLoading ? (
          <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
            {Array.from({ length: 4 }).map((_, i) => <Skeleton key={i} className="h-80 rounded-2xl" />)}
          </div>
        ) : featured.length > 0 ? (
          <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
            {featured.map((product) => {
              const sku = product.variants[0]?.skus[0];
              return (
                <Link key={product.id} to="/products/$slug" params={{ slug: product.slug }} className="group">
                  <div className="aspect-[4/5] overflow-hidden rounded-2xl bg-muted">
                    <ProductImage src={product.images[0]} alt={product.title} className="h-full w-full object-cover transition-transform duration-500 group-hover:scale-105" />
                  </div>
                  <div className="mt-3 space-y-1">
                    <h3 className="text-sm font-semibold">{product.title}</h3>
                    {sku && <p className="text-sm text-muted-foreground">{formatMoney(sku.price)}</p>}
                  </div>
                </Link>
              );
            })}
          </div>
        ) : (
          <Card className="flex flex-col items-center gap-4 rounded-2xl py-12 text-center">
            <p className="text-muted-foreground">The latest products are waiting in the full catalog.</p>
            <Link to="/products"><Button className="rounded-full">Browse the catalog</Button></Link>
          </Card>
        )}
      </section>

      <section className="rounded-[2rem] bg-[#183c36] px-7 py-12 text-white sm:px-12">
        <p className="text-xs font-bold uppercase tracking-[0.2em] text-[#bbd9cf]">Why Atlas</p>
        <div className="mt-4 grid gap-8 md:grid-cols-3">
          {SERVICES.map((service) => (
            <div key={service.number} className="border-t border-white/25 pt-5">
              <p className="text-xs font-bold tracking-[0.15em] text-[#bbd9cf]">{service.number}</p>
              <h3 className="mt-4 text-xl font-semibold tracking-[-0.04em]">{service.title}</h3>
              <p className="mt-2 text-sm leading-6 text-[#bbd9cf]">{service.body}</p>
            </div>
          ))}
        </div>
      </section>

      <section className="grid overflow-hidden rounded-[2rem] bg-[#f2ad6f] text-[#302116] md:grid-cols-[1fr_.8fr]">
        <div className="px-7 py-12 sm:px-12">
          <p className="text-xs font-bold uppercase tracking-[0.2em] opacity-70">Welcome to the list</p>
          <h2 className="mt-4 max-w-xl text-4xl font-semibold leading-none tracking-[-0.06em] sm:text-5xl">
            A little better in your inbox.
          </h2>
          <p className="mt-4 max-w-lg leading-7 opacity-75">New arrivals, useful edits, and occasional offers. No inbox overload.</p>
          {joined ? (
            <p className="mt-7 inline-flex rounded-full bg-white/75 px-5 py-3 text-sm font-semibold">
              You are on the list. Nice to have you here.
            </p>
          ) : (
            <form onSubmit={joinNewsletter} className="mt-7 flex max-w-md gap-2 rounded-full bg-white/75 p-1.5">
              <input
                type="email"
                required
                aria-label="Email address"
                placeholder="Email address"
                value={email}
                onChange={(event) => setEmail(event.target.value)}
                className="min-w-0 flex-1 bg-transparent px-4 text-sm outline-none placeholder:text-[#6e5a48]"
              />
              <Button type="submit" className="rounded-full bg-[#302116] px-5 text-white hover:opacity-90">Join us</Button>
            </form>
          )}
        </div>
        <img
          src="https://images.unsplash.com/photo-1495474472287-4d71bcdd2085?auto=format&fit=crop&w=800&q=85"
          alt="Coffee and a notebook on a table"
          className="hidden h-full w-full object-cover md:block"
        />
      </section>
    </div>
  );
}

function SectionHeading({ eyebrow, title, action }: { eyebrow: string; title: string; action: string }) {
  return (
    <div className="flex items-end justify-between gap-4">
      <div>
        <p className="text-xs font-bold uppercase tracking-[0.2em] text-muted-foreground">{eyebrow}</p>
        <h2 className="mt-2 text-3xl font-semibold tracking-[-0.06em] sm:text-4xl">{title}</h2>
      </div>
      <Link to="/products" className="hidden text-sm font-semibold underline-offset-4 hover:underline sm:block">
        {action} &rarr;
      </Link>
    </div>
  );
}
