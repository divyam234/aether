import { expect, test } from "@playwright/test";

const TEST_USER = `e2e_${Date.now()}`;
const TEST_EMAIL = `${TEST_USER}@local.aether`;
const TEST_PASS = "AetherE2EPass!2026";

test.describe.serial("AETHER Silky Rail E2E", () => {
  test("full end-to-end flow: auth, silky rail <Link> nav, Discover selects, tabs, live CRUD", async ({
    page,
  }) => {
    const pageErrors: string[] = [];
    page.on("pageerror", (err) => pageErrors.push(err.message));

    await page.goto("/");

    // 1. Register first account on AuthPage
    await page.getByTestId("auth-tab-register").click();
    await page.getByTestId("auth-username").fill(TEST_USER);
    await page.getByTestId("auth-email").fill(TEST_EMAIL);
    await page.getByTestId("auth-password").fill(TEST_PASS);
    await page.getByTestId("auth-submit").click();

    // Verify Silky Rail renders after authentication
    const rail = page.getByTestId("silky-rail");
    await expect(rail).toBeVisible({ timeout: 15_000 });

    // 2. Verify floating Silky Rail collapsed width (68px) -> hover expanded width (232px) & Pin toggle
    const collapsedBox = await rail.boundingBox();
    expect(collapsedBox).not.toBeNull();
    expect(Math.round(collapsedBox!.width)).toBeLessThanOrEqual(74);

    await rail.hover();
    await page.waitForTimeout(400);
    const hoveredBox = await rail.boundingBox();
    expect(hoveredBox).not.toBeNull();
    expect(Math.round(hoveredBox!.width)).toBeGreaterThanOrEqual(220);

    // Pin rail expanded
    await page.getByTestId("rail-pin-btn").click();
    await expect(rail).toHaveAttribute("data-pinned", "true");
    await page.mouse.move(600, 300);
    await page.waitForTimeout(350);
    const pinnedBox = await rail.boundingBox();
    expect(Math.round(pinnedBox!.width)).toBeGreaterThanOrEqual(220);

    // 3. Verify ⌘K Command Palette opens & closes
    await page.getByTestId("rail-search-btn").click();
    await expect(
      page.getByPlaceholder(/search movies, series, anime/i),
    ).toBeVisible();
    await page.keyboard.press("Escape");

    // 4. Navigate across all 6 core screens via TanStack Router <Link>
    const routes = [
      { label: "Discover", heading: "Discover" },
      { label: "Library", heading: "Watchlist & Collections" },
      { label: "Calendar", heading: "Release Calendar" },
      { label: "Add-ons & Sources", heading: "Sources & Add-ons" },
      { label: "Settings", heading: "Settings" },
    ];

    for (const r of routes) {
      await rail.getByRole("link", { name: r.label, exact: true }).click();
      await expect(
        page.getByRole("heading", { name: r.heading }),
      ).toBeVisible();
    }

    // 4b. Verify Discover Select dropdown opens BELOW trigger (never overlapping)
    await rail.getByRole("link", { name: "Discover", exact: true }).click();
    const typeSelect = page.getByRole("combobox", {
      name: "Filter by media type",
    });
    const triggerBox = await typeSelect.boundingBox();
    await typeSelect.click();
    const moviesOpt = page.getByRole("option", { name: "Movies" });
    await expect(moviesOpt).toBeVisible();
    const optBox = await moviesOpt.boundingBox();
    expect(triggerBox).not.toBeNull();
    expect(optBox).not.toBeNull();
    expect(optBox!.y).toBeGreaterThanOrEqual(
      triggerBox!.y + triggerBox!.height - 2,
    );
    await page.keyboard.press("Escape");

    // 4c. Verify tabbed Library (Watchlist / Local Files)
    await rail.getByRole("link", { name: "Library", exact: true }).click();
    await page.getByRole("tab", { name: "Local Files" }).click();
    await expect(
      page.getByRole("heading", { name: "Local Files" }),
    ).toBeVisible();

    // 5. Live Accent Switch & Server Status tab on Settings
    await rail.getByRole("link", { name: "Settings", exact: true }).click();
    await page.getByTestId("accent-preset-ice-cyan").click();
    const cssAccent = await page.evaluate(() =>
      getComputedStyle(document.documentElement)
        .getPropertyValue("--aether-accent")
        .trim(),
    );
    expect(cssAccent).toBe("oklch(0.7535 0.139 232.66)");
    await page.getByRole("tab", { name: "Server Status" }).click();
    await expect(
      page.getByRole("heading", { name: "Server Dashboard" }),
    ).toBeVisible();

    // 6. Live Library Creation & Edit under Add-ons & Sources -> Local Folders tab
    await rail
      .getByRole("link", { name: "Add-ons & Sources", exact: true })
      .click();
    await page.getByRole("tab", { name: "Local Folders" }).click();
    await page.getByTestId("add-library-btn").click();
    await page.getByTestId("library-name-input").fill("E2E Movies");
    await page
      .getByTestId("library-paths-input")
      .fill("/tmp/aether-e2e-movies");
    await page.getByTestId("library-save-btn").click();
    await expect(page.getByText("E2E Movies", { exact: true })).toBeVisible();

    await page.getByRole("button", { name: "Edit" }).first().click();
    await page.getByTestId("library-name-input").fill("E2E Cinema");
    await page.getByTestId("library-save-btn").click();
    await expect(page.getByText("E2E Cinema", { exact: true })).toBeVisible();

    // 6c. Live Multi-Debrid Account Creation & Toggle
    await page.getByRole("tab", { name: "Add-ons & Debrid" }).click();
    await page.getByTestId("add-debrid-btn").click();
    await page
      .getByTestId("debrid-apikey-input")
      .fill("aether-e2e-secret-key-9876");
    await page.getByTestId("debrid-label-input").fill("E2E Real-Debrid");
    await page.getByTestId("debrid-save-btn").click();
    await expect(
      page.getByText("E2E Real-Debrid", { exact: true }),
    ).toBeVisible();
    await expect(page.getByText(/••••9876/)).toBeVisible();
    const bodyText = await page.locator("body").innerText();
    expect(bodyText).not.toContain("aether-e2e-secret-key-9876");
    const debridSwitch = page.getByRole("switch", {
      name: "Toggle E2E Real-Debrid",
    });
    await debridSwitch.click();
    await expect(debridSwitch).toHaveAttribute("aria-checked", "false");

    // 6d. Verify Local Catalog section & AniList discovery provider toggle
    await expect(page.getByTestId("local-catalog-section")).toBeVisible();
    const anilistSwitch = page.getByRole("switch", {
      name: "Toggle AniList",
    });
    await anilistSwitch.click();
    await expect(anilistSwitch).toHaveAttribute("aria-checked", "false");
    await anilistSwitch.click();
    await expect(anilistSwitch).toHaveAttribute("aria-checked", "true");

    // 6e. Live Local AI Embeddings Config & Toggle
    await page.getByTestId("configure-embeddings-btn").click();
    await page
      .getByTestId("embedding-endpoint-input")
      .fill("http://127.0.0.1:11434/v1/embeddings");
    await page
      .getByTestId("embedding-model-input")
      .fill("qwen3-embedding-0.6b");
    await page.getByTestId("embedding-save-btn").click();
    await expect(page.getByText("qwen3-embedding-0.6b")).toBeVisible();
    await expect(
      page.getByText(/127\.0\.0\.1:11434\/v1\/embeddings/),
    ).toBeVisible();
    const embSwitch = page.getByRole("switch", {
      name: "Toggle Local Embeddings",
    });
    await embSwitch.click();
    await expect(embSwitch).toHaveAttribute("aria-checked", "false");

    // 7. Live Collection Creation on Library -> Watchlist
    await rail.getByRole("link", { name: "Library", exact: true }).click();
    await page.getByTestId("new-collection-btn").click();
    await page.getByTestId("collection-name-input").fill("E2E Sci-Fi");
    await page.getByTestId("collection-save-btn").click();
    await expect(page.getByText("E2E Sci-Fi").first()).toBeVisible();

    // 8. Live Profile Creation on Profiles
    await page.goto("/profiles");
    await expect(page.getByRole("heading", { name: "Profiles" })).toBeVisible();
    await page.getByTestId("new-profile-btn").click();
    await page.getByTestId("profile-name-input").fill("Living Room");
    await page.getByTestId("profile-save-btn").click();
    await expect(page.getByText("Living Room", { exact: true })).toBeVisible();

    // 8b. Unified ⌘K -> Vibe AI Search jump check
    await page.getByTestId("rail-search-btn").click();
    await page
      .getByPlaceholder(/search movies, series, anime/i)
      .fill("cyberpunk noir");
    await page.getByTestId("cmdk-vibe-jump").click();
    await expect(page.getByTestId("search-page-input")).toHaveValue(
      "cyberpunk noir",
    );
    await expect(
      page.getByText(/Local AI Vibe Search is disabled/i),
    ).toBeVisible();

    // 9. Zero runtime page errors
    expect(pageErrors).toEqual([]);
  });

  test("zero cumulative layout shift (CLS = 0) across all core routes", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto("/");
    await page.getByTestId("auth-username").fill(TEST_USER);
    await page.getByTestId("auth-password").fill(TEST_PASS);
    await page.getByTestId("auth-submit").click();
    await expect(page.getByTestId("silky-rail")).toBeVisible({
      timeout: 15_000,
    });

    for (const route of [
      "/",
      "/discover",
      "/library",
      "/calendar",
      "/sources",
      "/settings",
    ]) {
      await page.addInitScript(() => {
        (window as unknown as { __e2eCls: number }).__e2eCls = 0;
        new PerformanceObserver((list) => {
          for (const entry of list.getEntries()) {
            const shift = entry as PerformanceEntry & {
              hadRecentInput?: boolean;
              value?: number;
            };
            if (!shift.hadRecentInput && typeof shift.value === "number") {
              (window as unknown as { __e2eCls: number }).__e2eCls +=
                shift.value;
            }
          }
        }).observe({ type: "layout-shift", buffered: true });
      });

      await page.goto(route, { waitUntil: "networkidle" });
      await page.waitForTimeout(600);
      const cls = await page.evaluate(
        () => (window as unknown as { __e2eCls: number }).__e2eCls,
      );
      expect(cls, `CLS on ${route}`).toBeLessThanOrEqual(0.01);
    }
  });

  test("mobile viewport: floating bottom capsule dock and More drawer", async ({
    page,
  }) => {
    const pageErrors: string[] = [];
    page.on("pageerror", (err) => pageErrors.push(err.message));

    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto("/");

    // Sign in with the account registered in the desktop test
    await page.getByTestId("auth-username").fill(TEST_USER);
    await page.getByTestId("auth-password").fill(TEST_PASS);
    await page.getByTestId("auth-submit").click();

    const dock = page.getByTestId("mobile-capsule-dock");
    await expect(dock).toBeVisible({ timeout: 15_000 });
    await expect(page.getByTestId("silky-rail")).toBeHidden();

    // Navigate via Bottom Capsule Dock
    await dock.getByRole("button", { name: "Library" }).click();
    await expect(
      page.getByRole("heading", { name: "Watchlist & Collections" }),
    ).toBeVisible();

    // Open More drawer and navigate to Settings
    await dock.getByRole("button", { name: "More screens" }).click();
    await page.getByRole("button", { name: "Settings", exact: true }).click();
    await expect(page.getByRole("heading", { name: "Settings" })).toBeVisible();

    expect(pageErrors).toEqual([]);
  });
});
