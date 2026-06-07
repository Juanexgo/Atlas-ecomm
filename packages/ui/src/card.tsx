import type { HTMLAttributes } from "react";
import { cn } from "@atlas/utils";

export function Card({ className, ...rest }: HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      className={cn(
        "rounded-lg border border-border bg-background p-5 shadow-sm",
        className,
      )}
      {...rest}
    />
  );
}
