import type { Config } from "tailwindcss";

// Shared Tailwind preset: design tokens for both apps. Storefront and admin
// extend this, then layer their own brand accents. Dark mode via class.
const preset: Partial<Config> = {
  darkMode: "class",
  theme: {
    extend: {
      colors: {
        background: "hsl(var(--background))",
        foreground: "hsl(var(--foreground))",
        muted: "hsl(var(--muted))",
        "muted-foreground": "hsl(var(--muted-foreground))",
        border: "hsl(var(--border))",
        primary: "hsl(var(--primary))",
        "primary-foreground": "hsl(var(--primary-foreground))",
        accent: "hsl(var(--accent))",
        destructive: "hsl(var(--destructive))",
        success: "hsl(var(--success))",
        warning: "hsl(var(--warning))",
      },
      borderRadius: { lg: "12px", md: "8px", sm: "6px" },
      fontFamily: { sans: ["Inter var", "system-ui", "sans-serif"] },
    },
  },
};

export default preset;
