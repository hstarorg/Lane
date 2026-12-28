import { expect, setupOwner, test } from "../fixtures/lane"

test("setup owner, multi-session instant kick, and password rotation", async ({
  page,
  browser,
  lane,
}) => {
  const initialPassword = "super-secret-password-1"
  const rotatedPassword = "rotated-secret-password-2"

  // First boot redirects to /setup and creates the sole owner account.
  await setupOwner(page, "admin", initialPassword)

  // /setup is permanently locked after initialization.
  await page.goto("/setup")
  await expect(page).toHaveURL(/\/projects$/)

  // Open a second independent browser context and log in as the same owner.
  const secondCtx = await browser.newContext({ baseURL: lane.baseURL })
  const secondPage = await secondCtx.newPage()
  try {
    await secondPage.goto("/projects")
    await expect(secondPage).toHaveURL(/\/login$/)
    await secondPage.locator("#login-username").fill("admin")
    await secondPage.locator("#login-password").fill(initialPassword)
    await secondPage.getByRole("button", { name: "Sign in" }).click()
    await expect(secondPage).toHaveURL(/\/projects$/)

    // First browser opens Settings -> Active sessions and sees 2 sessions.
    await page.getByRole("link", { name: "Settings" }).click()
    await expect(page).toHaveURL(/\/settings/)
    await page.getByRole("button", { name: "Active sessions" }).click()

    await expect(page.getByText("Current Session")).toBeVisible()
    const revokeButtons = page.getByRole("button", { name: "Revoke", exact: true })
    await expect(revokeButtons).toHaveCount(1)

    // Revoke the second browser's session.
    await revokeButtons.first().click()
    await expect(revokeButtons).toHaveCount(0)

    // Second browser is immediately kicked to /login on next request/navigation.
    await secondPage.reload()
    await expect(secondPage).toHaveURL(/\/login$/)

    // Rotate password from Settings -> Password; current session is signed out.
    await page.getByRole("button", { name: "Password" }).click()
    await page.locator("#current-password").fill(initialPassword)
    await page.locator("#new-password").fill(rotatedPassword)
    await page.locator("#confirm-new-password").fill(rotatedPassword)
    await page.getByRole("button", { name: "Update password" }).click()

    await expect(page).toHaveURL(/\/login$/)

    // Old password fails; new password succeeds.
    await page.locator("#login-username").fill("admin")
    await page.locator("#login-password").fill(initialPassword)
    await page.getByRole("button", { name: "Sign in" }).click()
    await expect(page.getByRole("alert")).toBeVisible()

    await page.locator("#login-password").fill(rotatedPassword)
    await page.getByRole("button", { name: "Sign in" }).click()
    await expect(page).toHaveURL(/\/projects$/)
  } finally {
    await secondCtx.close()
  }
})
