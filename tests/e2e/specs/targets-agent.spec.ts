import { expect, setupOwner, test } from "../fixtures/lane"

test("remote target lifecycle with real lane -agent handshake, rename, token reset, and delete", async ({
  page,
  lane,
}) => {
  await setupOwner(page)

  await page.getByRole("link", { name: "Targets" }).click()
  await expect(page).toHaveURL(/\/targets$/)

  // Create a remote Docker Compose target.
  await page.getByRole("button", { name: "Add target" }).click()
  await expect(
    page.getByRole("heading", { name: "Add remote target" }),
  ).toBeVisible()
  await page.locator("#target-name").fill("edge-e2e-01")
  await page
    .getByRole("button", { name: "Create & generate token" })
    .click()

  // TokenDialog shows the newly generated self-contained token and install command.
  const tokenDialog = page.getByRole("dialog")
  await expect(
    tokenDialog.getByRole("heading", { name: "Connect edge-e2e-01" }),
  ).toBeVisible()
  await expect(tokenDialog).toContainText("LANE_AGENT_TOKEN")

  const tokenText = (
    await tokenDialog.locator("div.font-mono.break-all").textContent()
  )?.trim()
  expect(tokenText).toMatch(/^[A-Za-z0-9_-]{40,}$/)

  await tokenDialog.getByRole("button", { name: "Done" }).click()
  await expect(tokenDialog).toBeHidden()

  // Newly created target starts in waiting state.
  await expect(page.getByRole("heading", { name: "edge-e2e-01" })).toBeVisible()
  await expect(page.getByText("Waiting").first()).toBeVisible()

  // Start a real `lane -agent` process using the exact token from the dialog.
  const agent = lane.startAgent(tokenText!, { hostname: "e2e-node-host" })

  // Targets view auto-polls every 5s; wait for online handshake + node details.
  await expect(page.getByText("e2e-node-host")).toBeVisible({ timeout: 15_000 })
  await expect(page.getByText(agent.workDir)).toBeVisible()
  await expect(page.getByText("Online").first()).toBeVisible()

  // Rename target.
  await page.getByRole("button", { name: "Rename" }).click()
  const renameDialog = page.getByRole("dialog")
  await renameDialog.locator("#rename-target-input").fill("edge-e2e-renamed")
  await renameDialog.getByRole("button", { name: "Save name" }).click()
  await expect(
    page.getByRole("heading", { name: "edge-e2e-renamed" }),
  ).toBeVisible()

  // Retrieve encrypted install command again.
  await page.getByRole("button", { name: "Install cmd" }).click()
  await expect(
    page
      .getByRole("dialog")
      .getByRole("heading", { name: "Install command for edge-e2e-renamed" }),
  ).toBeVisible()
  await page.getByRole("dialog").getByRole("button", { name: "Done" }).click()

  // Reset secret revokes the old token and disconnects the active agent.
  await page.getByRole("button", { name: "Reset secret" }).click()
  const confirmReset = page.getByRole("dialog")
  await expect(
    confirmReset.getByRole("heading", {
      name: "Reset agent secret for edge-e2e-renamed?",
    }),
  ).toBeVisible()
  await confirmReset.getByRole("button", { name: "Reset secret" }).click()

  const newTokenDialog = page.getByRole("dialog")
  await expect(
    newTokenDialog.getByRole("heading", {
      name: "New agent secret for edge-e2e-renamed",
    }),
  ).toBeVisible()
  const rotatedToken = (
    await newTokenDialog.locator("div.font-mono.break-all").textContent()
  )?.trim()
  expect(rotatedToken).toMatch(/^[A-Za-z0-9_-]{40,}$/)
  expect(rotatedToken).not.toBe(tokenText)
  await newTokenDialog.getByRole("button", { name: "Done" }).click()

  // Target drops to Offline after the active session is kicked.
  await expect(page.getByText("Offline").first()).toBeVisible({ timeout: 15_000 })
  await agent.stop()

  // Delete target.
  await page.getByRole("button", { name: "Delete" }).click()
  const deleteDialog = page.getByRole("dialog")
  await deleteDialog.getByRole("button", { name: "Delete target" }).click()
  await expect(
    page.getByRole("heading", { name: "edge-e2e-renamed" }),
  ).toBeHidden()
})
