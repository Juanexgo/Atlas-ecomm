import { useEffect } from "react";
import { motion } from "framer-motion";
import { Link } from "@tanstack/react-router";
import { Button, Card } from "@atlas/ui";
import { useCart } from "../store/cart";

export function CheckoutSuccessPage() {
  const clear = useCart((s) => s.clear);

  useEffect(() => {
    clear();
  }, [clear]);

  return (
    <motion.div
      initial={{ opacity: 0, y: 12 }}
      animate={{ opacity: 1, y: 0 }}
      className="mx-auto max-w-xl py-16"
    >
      <Card className="space-y-6 text-center">
        <div className="mx-auto flex h-14 w-14 items-center justify-center rounded-full bg-success/15 text-2xl text-success">
          ✓
        </div>
        <div className="space-y-2">
          <h1 className="text-3xl font-semibold tracking-tight">Payment received</h1>
          <p className="text-muted-foreground">
            Your order is being confirmed. You can track it from your account as soon
            as the secure payment notification finishes processing.
          </p>
        </div>
        <div className="flex flex-col justify-center gap-3 sm:flex-row">
          <Link to="/account">
            <Button>Go to your account</Button>
          </Link>
          <Link to="/products">
            <Button variant="secondary">Keep shopping</Button>
          </Link>
        </div>
      </Card>
    </motion.div>
  );
}
