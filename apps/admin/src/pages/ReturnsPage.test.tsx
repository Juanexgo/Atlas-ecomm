import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { ReturnsPage } from "./ReturnsPage";
import { api } from "../lib/api";

vi.mock("../lib/api", () => ({
  api: {
    returns: vi.fn(), approveReturn: vi.fn(), rejectReturn: vi.fn(), refundReturn: vi.fn(),
  },
  ApiError: class extends Error {},
}));

describe("ReturnsPage", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(api.returns).mockResolvedValue({
      items: [{
        id: "ret-1", order_id: "ord-1", order_number: "ATL-10001", status: "requested",
        reason: "Damaged package", refund_amount: 0, currency: "USD", created_at: "2026-06-02T12:00:00Z",
      }],
      page: { total: 1, page: 1, per_page: 25 },
    });
    vi.mocked(api.approveReturn).mockResolvedValue({});
  });

  it("approves a queued request with minor-unit money conversion", async () => {
    render(
      <QueryClientProvider client={new QueryClient()}>
        <ReturnsPage />
      </QueryClientProvider>,
    );

    fireEvent.click(await screen.findByRole("button", { name: "Review" }));
    fireEvent.change(screen.getByPlaceholderText("0.00"), { target: { value: "24.50" } });
    fireEvent.click(screen.getByRole("button", { name: "Approve" }));

    await waitFor(() => expect(api.approveReturn).toHaveBeenCalledWith("ret-1", 2450, "USD"));
  });
});
