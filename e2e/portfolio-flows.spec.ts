import { expect, test } from "@playwright/test";

test("operator can inspect the mid-stack operations consoles", async ({ page }) => {
  await page.goto("/login");
  await page.getByLabel("Email").fill("admin@atlas.dev");
  await page.getByLabel("Password").fill("atlas12345");
  await page.getByRole("button", { name: "Sign in" }).click();

  await expect(page.getByRole("heading", { name: "Command Center" })).toBeVisible();
  await page.getByRole("link", { name: "Inventory" }).click();
  await expect(page.getByRole("heading", { name: "Move inventory between warehouses" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Transfer history" })).toBeVisible();

  await page.getByRole("link", { name: "Returns" }).click();
  await expect(page.getByRole("heading", { name: "Returns" })).toBeVisible();

  await page.getByRole("link", { name: "Audit" }).click();
  await expect(page.getByRole("heading", { name: "Audit history" })).toBeVisible();
});

test("customer account exposes real order history", async ({ page }) => {
  await page.goto("http://localhost:5173/login");
  await page.getByRole("button", { name: "Use Atlas demo login" }).click();
  await page.getByLabel("Email").fill("customer@atlas.dev");
  await page.getByLabel("Password").fill("customer123");
  await page.getByRole("button", { name: "Sign in to demo" }).click();

  await expect(page).toHaveURL("http://localhost:5173/account");
  await expect(page.getByRole("heading", { name: "Order history" })).toBeVisible();
});
