import { expect, test } from "@playwright/test";

test("Help is available before Stem connection and returns to onboarding", async ({ page }) => {
  const stemRequests: string[] = [];
  page.on("request", (request) => {
    const path = new URL(request.url()).pathname;
    if (path === "/health" || path.startsWith("/v1/") || path === "/ws") stemRequests.push(path);
  });

  await page.goto("/");
  await expect(page.getByRole("heading", { name: /Welcome to the OpenTendril Command Center/ })).toBeVisible();
  await page.getByRole("button", { name: "Open Help" }).click();
  await expect(page.getByTestId("documentation-library")).toBeVisible();
  await expect(page.getByTestId("documentation-build-identity")).toContainText("OpenTendril");
  await expect(page.getByTestId("documentation-build-identity")).toContainText("development build");

  const readme = page.getByTestId("documentation-content");
  await expect(readme.locator("h2#installing")).toBeVisible();
  await expect(readme.getByRole("heading", { name: "read install.sh, then:", exact: true })).toHaveCount(0);
  const tableOfContents = page.getByRole("complementary", { name: "On this page" });
  await tableOfContents.getByRole("button", { name: /Architecture/ }).click();
  await expect(readme.locator("h2#architecture")).toBeVisible();

  const topics = page.getByRole("navigation", { name: "Documentation topics" });
  await topics.getByRole("button", { name: "Using Greenhouse", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Retained workspaces", exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Fruit disposition and archival", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Fruit disposition and archival", exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Return to previous view" }).click();

  await expect(page.getByRole("heading", { name: /Welcome to the OpenTendril Command Center/ })).toBeVisible();
  expect(stemRequests).toEqual([]);
});

test("bundled Markdown cannot execute HTML, unsafe URLs, or remote resources", async ({ page }) => {
  const externalRequests: string[] = [];
  page.on("request", (request) => {
    if (new URL(request.url()).origin === "https://example.invalid") externalRequests.push(request.url());
  });
  await page.route("**/documentation-manifest.json", async (route) => {
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        schemaVersion: 1,
        version: "test",
        revision: "a".repeat(40),
        development: false,
        identity: "OpenTendril test · source aaaaaaaaaaaa",
        documents: [
          {
            id: "about",
            title: "About OpenTendril",
            path: "README.md",
            markdown: [
              "# Help safety test",
              "",
              "## Safe `heading`",
              "",
              "```bash",
              "# This code comment is not a heading",
              "```",
              "",
              "<script>window.__helpUnsafe = true</script>",
              "",
              "[Unsafe link](javascript:window.__helpUnsafe = true)",
              "",
              "[Entity-escaped unsafe](java&#x73;cript:window.__helpUnsafe = true)",
              "",
              "![Remote image](https://example.invalid/pixel.png)",
              "",
              "[Bundled section](docs/GREENHOUSE.md#safe-section)",
              "",
              "[Repository source](ui/README.md)",
              "",
              "[Untrusted network link](//example.invalid/private.md)",
              "",
              "[Repository traversal](../../../../private.md)",
            ].join("\n"),
          },
          {
            id: "greenhouse",
            title: "Using Greenhouse",
            path: "docs/GREENHOUSE.md",
            markdown: "# Using Greenhouse\n\n## Safe section\n\nThis section is bundled.",
          },
        ],
        topics: [],
      }),
    });
  });

  await page.goto("/");
  await page.getByRole("button", { name: "Open Help" }).click();
  await expect(page.getByText("Help safety test", { exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Safe heading", exact: true })).toHaveAttribute("id", "safe-heading");
  await expect(page.getByRole("heading", { name: /code comment is not a heading/ })).toHaveCount(0);
  expect(await page.evaluate(() => (window as Window & { __helpUnsafe?: boolean }).__helpUnsafe)).toBeUndefined();
  await expect(page.locator("img")).toHaveCount(0);
  await expect(page.getByRole("link", { name: "Unsafe link" })).toHaveCount(0);
  await expect(page.getByRole("link", { name: "Entity-escaped unsafe" })).toHaveCount(0);
  await expect(page.getByRole("link", { name: "Untrusted network link" })).toHaveCount(0);
  await expect(page.getByRole("link", { name: "Repository traversal" })).toHaveCount(0);
  await expect(page.getByRole("link", { name: "Repository source" })).toHaveAttribute(
    "href",
    `https://github.com/opentendril/opentendril/blob/${"a".repeat(40)}/ui/README.md`,
  );

  await page.getByRole("link", { name: "Bundled section" }).click();
  await expect(page.getByRole("heading", { name: "Safe section", exact: true })).toBeVisible();
  expect(externalRequests).toEqual([]);
});
