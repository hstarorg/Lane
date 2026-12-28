import { expect, setupOwner, test } from "../fixtures/lane"

test("switches language live, syncs html lang, persists across reload, and guards invalid storage", async ({
  page,
  browser,
  lane,
}) => {
  await setupOwner(page, "admin", "super-secret-password-1")

  // Default browser locale (en-US) resolves to English and syncs <html lang="en">.
  await expect(page.locator("html")).toHaveAttribute("lang", "en")
  await expect(page.getByRole("heading", { name: "Overview" })).toBeVisible()

  // Switch to Simplified Chinese via header language menu.
  await page.getByRole("button", { name: "Switch language" }).click()
  await page.getByRole("menuitem", { name: "简体中文" }).click()

  await expect(page.locator("html")).toHaveAttribute("lang", "zh-CN")
  await expect(page.getByRole("heading", { name: "概览" })).toBeVisible()
  await expect(page.getByRole("link", { name: "节点" })).toBeVisible()

  // Persists in localStorage and restores synchronously after reload.
  const stored = await page.evaluate(() =>
    window.localStorage.getItem("lane.language"),
  )
  expect(stored).toBe("zh-CN")

  await page.reload()
  await expect(page.locator("html")).toHaveAttribute("lang", "zh-CN")
  await expect(page.getByRole("heading", { name: "概览" })).toBeVisible()

  // Polluted / invalid localStorage value safely falls back to browser locale (en).
  await page.evaluate(() =>
    window.localStorage.setItem("lane.language", "invalid-xx-999"),
  )
  await page.reload()
  await expect(page.locator("html")).toHaveAttribute("lang", "en")
  await expect(page.getByRole("heading", { name: "Overview" })).toBeVisible()

  // Browser primary subtag fallback (zh-TW -> zh-CN) works on unauthenticated /login.
  const zhCtx = await browser.newContext({
    baseURL: lane.baseURL,
    locale: "zh-TW",
  })
  try {
    const zhPage = await zhCtx.newPage()
    await zhPage.goto("/login")
    await expect(zhPage.locator("html")).toHaveAttribute("lang", "zh-CN")
    await expect(
      zhPage.getByRole("heading", { name: "登录 Lane" }),
    ).toBeVisible()
  } finally {
    await zhCtx.close()
  }
})
