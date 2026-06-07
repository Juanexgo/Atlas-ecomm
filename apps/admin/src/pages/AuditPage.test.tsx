import { render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { AuditPage } from "./AuditPage";
import { api } from "../lib/api";

vi.mock("../lib/api", () => ({
  api: { audit: vi.fn() },
}));

describe("AuditPage", () => {
  beforeEach(() => vi.clearAllMocks());

  it("renders append-only operational history", async () => {
    vi.mocked(api.audit).mockResolvedValue({
      items: [{
        id: "evt-1", action: "inventory.adjusted", entity_type: "sku", entity_id: "sku-1",
        actor_email: "admin@atlas.dev", metadata: { qty_delta: 4 }, created_at: "2026-06-02T12:00:00Z",
      }],
    });

    render(
      <QueryClientProvider client={new QueryClient()}>
        <AuditPage />
      </QueryClientProvider>,
    );

    expect(await screen.findByText("inventory.adjusted")).toBeTruthy();
    expect(screen.getByText("admin@atlas.dev")).toBeTruthy();
    expect(screen.getByText('{"qty_delta":4}')).toBeTruthy();
  });
});
