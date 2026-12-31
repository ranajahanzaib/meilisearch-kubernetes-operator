import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
test("inventory navigation and namespace filtering", async ({ page }) => {
  await page.goto("/");
  await expect(page.getByText("product-search", { exact: true })).toBeVisible();
  await page.getByLabel("Namespace filter").fill("ecommerce");
  await expect(page.getByText("customer-portal", { exact: true })).toHaveCount(
    0,
  );
  await page.getByText("product-search", { exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Cluster configuration" }),
  ).toBeVisible();
});
test("overview accessibility and responsive layout", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/");
  await expect(page.getByText("product-search", { exact: true })).toBeVisible();
  const results = await new AxeBuilder({ page }).analyze();
  expect(results.violations).toEqual([]);
});
test("restore review validates before submission", async ({ page }) => {
  const calls: boolean[] = [];
  await page.route("**/api/backups*", async (route) => {
    await route.fulfill({
      json: {
        items: [
          {
            metadata: { name: "backup-one", namespace: "ecommerce" },
            spec: { clusterName: "product-search" },
            status: { phase: "Verified", version: "v1.60.2" },
          },
        ],
      },
    });
  });
  await page.route("**/api/restores", async (route) => {
    if (route.request().method() === "POST") {
      calls.push(route.request().postDataJSON().dryRun);
      await route.fulfill({ json: {} });
    } else await route.fulfill({ json: { items: [] } });
  });
  await page.goto("/restores");
  await page.getByRole("button", { name: "Request restore" }).click();
  await page.getByLabel("Verified backup").selectOption("ecommerce/backup-one");
  await page.getByLabel("New cluster name").fill("recovered");
  await page.getByLabel("Master Secret name").fill("recovered-master");
  await page.getByRole("button", { name: "Validate", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Review request" }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Confirm restore" }).click();
  expect(calls).toEqual([true, false]);
});
test("backup dialog supports keyboard dismissal and authorized request", async ({
  page,
}) => {
  const requests: unknown[] = [];
  await page.route("**/api/backups*", async (route) => {
    if (route.request().method() === "POST") {
      requests.push(route.request().postDataJSON());
      await route.fulfill({ status: 201, json: {} });
    } else await route.fulfill({ json: { items: [] } });
  });
  await page.goto("/backups");
  await page.getByRole("button", { name: "Request backup" }).click();
  await expect(
    page.getByRole("dialog", { name: "Request a backup" }),
  ).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await page.getByRole("button", { name: "Request backup" }).click();
  await page
    .getByRole("dialog", { name: "Request a backup" })
    .getByLabel("Search cluster")
    .selectOption("ecommerce/product-search");
  await page.getByRole("button", { name: "Confirm backup" }).click();
  await expect
    .poll(() => requests)
    .toEqual([{ namespace: "ecommerce", cluster: "product-search" }]);
});
test("upgrade preflight requests do not authorize workload changes", async ({
  page,
}) => {
  const requests: unknown[] = [];
  await page.route("**/api/upgrades*", async (route) => {
    if (route.request().method() === "POST") {
      requests.push(route.request().postDataJSON());
      await route.fulfill({ status: 201, json: {} });
    } else await route.fulfill({ json: { items: [] } });
  });
  await page.goto("/upgrades");
  await page.getByRole("button", { name: "Request preflight" }).click();
  await page
    .getByLabel("Source cluster")
    .selectOption("ecommerce/product-search");
  await page.getByLabel("Target version").fill("v1.60.3");
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "Request preflight" })
    .click();
  await expect
    .poll(() => requests)
    .toEqual([
      {
        namespace: "ecommerce",
        spec: { clusterName: "product-search", targetVersion: "v1.60.3" },
      },
    ]);
});
