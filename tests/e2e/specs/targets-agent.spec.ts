import {
  expect,
  hasLocalDockerImage,
  setupOwner,
  test,
} from "../fixtures/lane"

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

test("deploy Docker Compose through remote lane -agent and enforce target delete guard", async ({
  page,
  lane,
}) => {
  test.skip(
    !hasLocalDockerImage("alpine:3.25"),
    "requires local Docker daemon with cached alpine:3.25 image",
  )

  await setupOwner(page)

  // Create remote target and connect real `lane -agent`.
  await page.getByRole("link", { name: "Targets" }).click()
  await page.getByRole("button", { name: "Add target" }).click()
  await page.locator("#target-name").fill("remote-deploy-node")
  await page.getByRole("button", { name: "Create & generate token" }).click()
  const tokenDialog = page.getByRole("dialog")
  const token = (
    await tokenDialog.locator("div.font-mono.break-all").textContent()
  )?.trim()
  await tokenDialog.getByRole("button", { name: "Done" }).click()

  lane.startAgent(token!, { hostname: "remote-deploy-host" })
  await expect(page.getByText("remote-deploy-host")).toBeVisible({
    timeout: 15_000,
  })
  await expect(page.getByText("Online").first()).toBeVisible()

  // Create project assigned to remote-deploy-node.
  await page.getByRole("link", { name: "Projects" }).click()
  await page.getByRole("button", { name: "New project" }).first().click()
  const dialog = page.getByRole("dialog")
  await dialog.locator("#project-display-name").fill("Remote Agent App")
  await dialog.locator("#project-target").click()
  await page.getByRole("option", { name: /remote-deploy-node/ }).click()
  await dialog.getByRole("button", { name: "Create project" }).click()
  await expect(page).toHaveURL(/\/projects\/prj-[a-z0-9]{8}$/)

  // Verify target cannot be deleted while a project is assigned to it.
  await page.getByRole("link", { name: "Targets" }).click()
  await page.getByRole("button", { name: /remote-deploy-node/ }).click()
  await expect(page.getByRole("link", { name: "Remote Agent App" })).toBeVisible()
  await expect(page.getByRole("button", { name: "Delete" })).toBeDisabled()

  // Navigate to the project from Assigned projects and deploy via the remote agent tunnel.
  await page.getByRole("link", { name: "Remote Agent App" }).click()
  const yaml = [
    "services:",
    "  app:",
    "    image: alpine:3.25",
    "    pull_policy: never",
    '    command: ["sh", "-c", "echo lane-remote-agent-log && sleep 300"]',
    "",
  ].join("\n")
  await page.locator(".cm-content").click()
  await page.keyboard.press("ControlOrMeta+a")
  await page.keyboard.insertText(yaml)

  await page.getByRole("button", { name: "Save & Deploy" }).click()
  const historyDialog = page.getByRole("dialog")
  await expect(historyDialog.getByText("Succeeded").first()).toBeVisible({
    timeout: 30_000,
  })
  await page.keyboard.press("Escape")
  await expect(historyDialog).toBeHidden()

  // Confirm live container log streamed over the HTTP long-poll agent tunnel.
  await expect(page.getByText("Running").first()).toBeVisible({ timeout: 15_000 })
  await expect(page.getByText("lane-remote-agent-log")).toBeVisible({
    timeout: 15_000,
  })

  // Saving a different next destination must leave the active agent protected.
  await page.getByRole("button", { name: "Edit", exact: true }).click()
  await page.locator("#workspace-target").click()
  await page.getByRole("option", { name: /local-docker/ }).click()
  await page.getByRole("button", { name: "Save", exact: true }).click()
  await expect(page.getByRole("status")).toContainText(/saved/i)
  await page.getByRole("link", { name: "Targets" }).click()
  await page.getByRole("button", { name: /remote-deploy-node/ }).click()
  await expect(page.getByRole("button", { name: "Delete" })).toBeDisabled()
  await page.getByRole("link", { name: "Remote Agent App" }).click()

  // Take down and delete project so the remote target becomes deletable again.
  await page.getByRole("button", { name: "Down" }).click()
  await page.getByRole("dialog").getByRole("button", { name: "Run Down" }).click()
  await expect(page.getByText("Inactive").first()).toBeVisible({ timeout: 15_000 })

  await page.getByRole("button", { name: "Project settings" }).click()
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "Delete project" })
    .click()
  await expect(page).toHaveURL(/\/projects$/)

  await page.getByRole("link", { name: "Targets" }).click()
  await page.getByRole("button", { name: /remote-deploy-node/ }).click()
  await expect(page.getByRole("button", { name: "Delete" })).toBeEnabled()
  await page.getByRole("button", { name: "Delete" }).click()
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "Delete target" })
    .click()
  await expect(
    page.getByRole("heading", { name: "remote-deploy-node" }),
  ).toBeHidden()
})
