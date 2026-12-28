import { execFileSync } from "node:child_process"
import {
  expect,
  hasLocalDockerImage,
  setupOwner,
  test,
} from "../fixtures/lane"

test("create, edit, save, rename, and delete Compose and Kubernetes projects", async ({
  page,
}) => {
  await setupOwner(page)

  // Create a Docker Compose project (works with or without a local target).
  await page.getByRole("button", { name: "New project" }).first().click()
  const dialog = page.getByRole("dialog")
  await expect(dialog.getByRole("heading", { name: "New project" })).toBeVisible()
  await dialog.locator("#project-display-name").fill("Demo Compose App")
  await dialog.getByRole("button", { name: "Create project" }).click()

  await expect(page).toHaveURL(/\/projects\/prj-[a-z0-9]{8}$/)
  const composeURL = page.url()

  // Inactive project opens in Edit mode with starter compose.yaml and .env editor.
  await expect(page.locator(".cm-content")).toContainText("services:")
  const envEditor = page.getByLabel("Environment variables (.env)")
  await envEditor.fill("APP_ENV=staging\nPORT=8080")
  await page.getByRole("button", { name: "Save", exact: true }).click()
  await expect(page.getByRole("status")).toContainText(/saved/i)

  // Reload to verify persistence.
  await page.reload()
  await expect(page.getByLabel("Environment variables (.env)")).toHaveValue(
    /APP_ENV=staging/,
  )

  // Update project metadata in Project settings.
  await page.getByRole("button", { name: "Project settings" }).click()
  const settingsDialog = page.getByRole("dialog")
  await settingsDialog
    .locator("#settings-display-name")
    .fill("Renamed Compose App")
  await settingsDialog.getByRole("button", { name: "Save details" }).click()
  await expect(settingsDialog).toBeHidden()
  await expect(
    page.getByRole("heading", { name: "Renamed Compose App" }),
  ).toBeVisible()

  // Create a Kubernetes project with custom namespace and verify Secrets mask/reveal.
  await page.getByRole("button", { name: "New project" }).first().click()
  const k8sDialog = page.getByRole("dialog")
  await k8sDialog.locator("#project-display-name").fill("Demo K8s Service")
  await k8sDialog.getByRole("button", { name: /Kubernetes/ }).click()
  await k8sDialog.locator("#project-namespace").fill("e2e-ns")
  await k8sDialog.getByRole("button", { name: "Create project" }).click()

  await expect(page).not.toHaveURL(composeURL)
  await expect(page).toHaveURL(/\/projects\/prj-[a-z0-9]{8}$/)
  await expect(page.locator(".cm-content")).toContainText("kind: Deployment")

  // Add an encrypted secret in Kubernetes Secrets form and save.
  const secretsSection = page.locator("section", { hasText: "Secrets" })
  await secretsSection.getByRole("button", { name: "Add" }).click()
  await secretsSection.getByLabel("Secret key").fill("API_TOKEN")
  await secretsSection
    .getByLabel("Secret value for API_TOKEN")
    .fill("k8s-secret-999")
  await page.getByRole("button", { name: "Save", exact: true }).click()
  await expect(page.getByRole("status")).toContainText(/saved/i)

  // Reload and verify secret is masked by default, then revealed on demand.
  await page.reload()
  await expect(secretsSection.getByText("API_TOKEN")).toBeVisible()
  await expect(secretsSection.getByText("••••••••")).toBeVisible()
  await secretsSection
    .getByRole("button", { name: "Reveal secret API_TOKEN" })
    .click()
  await expect(
    secretsSection.getByLabel("Secret value for API_TOKEN"),
  ).toHaveValue("k8s-secret-999")

  // Delete inactive K8s project from Project settings.
  await page.getByRole("button", { name: "Project settings" }).click()
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "Delete project" })
    .click()
  await expect(page).toHaveURL(/\/projects$/)
})

test("full Docker Compose deploy, live 5-step stream, stop, start, down, and delete", async ({
  page,
}) => {
  test.skip(
    !hasLocalDockerImage("alpine:3.25"),
    "requires local Docker daemon with cached alpine:3.25 image",
  )

  await setupOwner(page)

  // Add a second Compose target so we can verify target-switching semantics while running.
  await page.getByRole("link", { name: "Targets" }).click()
  await page.getByRole("button", { name: "Add target" }).click()
  await page.locator("#target-name").fill("switch-target-node")
  await page.getByRole("button", { name: "Create & generate token" }).click()
  await page.getByRole("dialog").getByRole("button", { name: "Done" }).click()
  await page.getByRole("link", { name: "Projects" }).click()

  // Create project targeting the auto-probed local-docker node.
  await page.getByRole("button", { name: "New project" }).first().click()
  const dialog = page.getByRole("dialog")
  await dialog.locator("#project-display-name").fill("Live Alpine Deploy")
  await dialog.locator("#project-target").click()
  await page.getByRole("option", { name: /local-docker/ }).click()
  await dialog.getByRole("button", { name: "Create project" }).click()
  await expect(page).toHaveURL(/\/projects\/prj-[a-z0-9]{8}$/)

  // Replace starter compose.yaml with an offline-safe alpine:3.25 service.
  const yaml = [
    "services:",
    "  app:",
    "    image: alpine:3.25",
    "    pull_policy: never",
    '    command: ["sh", "-c", "echo lane-e2e-live-log && sleep 300"]',
    "",
  ].join("\n")

  const cm = page.locator(".cm-content")
  await cm.click()
  await page.keyboard.press("ControlOrMeta+a")
  await page.keyboard.insertText(yaml)
  await page.getByLabel("Environment variables (.env)").fill("APP_VER=1")

  // Save & Deploy (v1) triggers the 5-step release pipeline and opens the live progress dialog.
  await page.getByRole("button", { name: "Save & Deploy" }).click()
  const historyDialog = page.getByRole("dialog")
  await expect(
    historyDialog.getByRole("heading", { name: "Deployments & history" }),
  ).toBeVisible()

  // Wait for release to reach succeeded state via live SSE stream.
  await expect(historyDialog.getByText("Succeeded").first()).toBeVisible({
    timeout: 30_000,
  })
  await page.keyboard.press("Escape")
  await expect(historyDialog).toBeHidden()

  // Workspace exits edit mode, shows Running status and streams container logs.
  await expect(page.getByText("Running").first()).toBeVisible({ timeout: 15_000 })
  await expect(page.getByText("lane-e2e-live-log")).toBeVisible({
    timeout: 15_000,
  })

  // Deploy v2 (APP_VER=2) and restore v1 snapshot from History back into the editor.
  await page.getByRole("button", { name: "Edit", exact: true }).click()
  await page.getByLabel("Environment variables (.env)").fill("APP_VER=2")
  await page.getByRole("button", { name: "Save & Deploy" }).click()
  await expect(
    historyDialog.getByText("Deployment history (2)"),
  ).toBeVisible({ timeout: 15_000 })
  await expect(
    historyDialog.locator("ul li").filter({ hasText: "Succeeded" }),
  ).toHaveCount(2, {
    timeout: 30_000,
  })
  // Select the earlier v1 entry (second item in reverse-chronological history list) and restore.
  await historyDialog.locator("ul li button").nth(1).click()
  await historyDialog.getByRole("button", { name: "Restore to editor" }).click()
  await expect(historyDialog).toBeHidden()
  await expect(page.getByLabel("Environment variables (.env)")).toHaveValue(
    /APP_VER=1/,
  )
  await page.getByRole("button", { name: "Discard" }).click()
  await page.getByRole("button", { name: "Close editor" }).click()

  // Switch delivery target while running: banner clarifies running workloads stay untouched.
  await page.getByRole("button", { name: "Edit", exact: true }).click()
  await page.locator("#workspace-target").click()
  await page.getByRole("option", { name: /switch-target-node/ }).click()
  await expect(
    page.getByText(/Target change applies on next deploy/i),
  ).toBeVisible()
  await page.getByRole("button", { name: "Discard" }).click()
  await page.getByRole("button", { name: "Close editor" }).click()

  // Runtime lifecycle: Stop -> Start -> Down -> Delete project.
  await page.getByRole("button", { name: "Stop" }).click()
  await expect(page.getByText("Stopped").first()).toBeVisible({ timeout: 15_000 })

  await page.getByRole("button", { name: "Start" }).click()
  await expect(page.getByText("Running").first()).toBeVisible({ timeout: 15_000 })

  await page.getByRole("button", { name: "Down" }).click()
  await page.getByRole("dialog").getByRole("button", { name: "Run Down" }).click()
  await expect(page.getByText("Inactive").first()).toBeVisible({ timeout: 15_000 })

  // Delete inactive project.
  await page.getByRole("button", { name: "Project settings" }).click()
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "Delete project" })
    .click()
  await expect(page).toHaveURL(/\/projects$/)
})

test("cancel in-flight Compose release from Deployments dialog", async ({
  page,
}) => {
  test.skip(
    !hasLocalDockerImage("alpine:3.25"),
    "requires local Docker daemon with cached alpine:3.25 image",
  )

  await setupOwner(page)

  await page.getByRole("button", { name: "New project" }).first().click()
  const dialog = page.getByRole("dialog")
  await dialog.locator("#project-display-name").fill("Cancelable Deploy")
  await dialog.getByRole("button", { name: "Create project" }).click()
  await expect(page).toHaveURL(/\/projects\/prj-[a-z0-9]{8}$/)
  const projectName = new URL(page.url()).pathname.split("/").pop()!

  try {
    // A healthcheck with a 30s start_period keeps the container in "starting" during verify.
    const yaml = [
      "services:",
      "  slow:",
      "    image: alpine:3.25",
      "    pull_policy: never",
      '    command: ["sh", "-c", "sleep 300"]',
      "    healthcheck:",
      '      test: ["CMD", "false"]',
      "      interval: 2s",
      "      start_period: 30s",
      "",
    ].join("\n")

    await page.locator(".cm-content").click()
    await page.keyboard.press("ControlOrMeta+a")
    await page.keyboard.insertText(yaml)
    await page.getByRole("button", { name: "Save & Deploy" }).click()

    const historyDialog = page.getByRole("dialog")
    const cancelBtn = historyDialog.getByRole("button", { name: "Cancel" })
    await expect(cancelBtn).toBeVisible({ timeout: 15_000 })
    await cancelBtn.click()
    await expect(historyDialog.getByText("Canceled").first()).toBeVisible({
      timeout: 15_000,
    })
  } finally {
    // Remove the container started during apply before verify was canceled.
    try {
      execFileSync("docker", ["compose", "-p", projectName, "down", "--remove-orphans"], {
        stdio: "ignore",
      })
    } catch {
      // Ignore if compose project was already cleaned up.
    }
  }
})
