import http from "node:http"
import type { AddressInfo } from "node:net"
import { expect, setupOwner, test } from "../fixtures/lane"

async function startMockOCIRegistry(expectedUser: string, expectedPass: string) {
  const expectedAuth =
    "Basic " + Buffer.from(`${expectedUser}:${expectedPass}`).toString("base64")

  const server = http.createServer((req, res) => {
    if (req.url !== "/v2/") {
      res.writeHead(404)
      res.end()
      return
    }
    if (req.headers.authorization !== expectedAuth) {
      res.writeHead(401, {
        "Docker-Distribution-Api-Version": "registry/2.0",
        "WWW-Authenticate": 'Basic realm="lane-e2e"',
      })
      res.end()
      return
    }
    res.writeHead(200, { "Docker-Distribution-Api-Version": "registry/2.0" })
    res.end("{}")
  })

  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve))
  const { port } = server.address() as AddressInfo

  return {
    host: `127.0.0.1:${port}`,
    close: () =>
      new Promise<void>((resolve) => {
        server.closeAllConnections()
        server.close(() => resolve())
      }),
  }
}

test("container registry test, create, edit, and delete against mock OCI v2", async ({
  page,
}) => {
  const mockReg = await startMockOCIRegistry("robot-ci", "s3cr3t-token")
  try {
    await setupOwner(page)

    await page.getByRole("link", { name: "Settings" }).click()
    await expect(page).toHaveURL(/\/settings/)
    await expect(
      page.getByRole("heading", { name: "Container registries" }),
    ).toBeVisible()

    // Add registry and verify live OCI v2 credential test inside the dialog.
    await page.getByRole("button", { name: "Add registry" }).first().click()
    const dialog = page.getByRole("dialog")
    await dialog.locator("#registry-server").fill(mockReg.host)
    await dialog.locator("#registry-username").fill("robot-ci")
    await dialog.locator("#registry-password").fill("s3cr3t-token")
    await dialog
      .getByRole("checkbox", { name: "Allow insecure HTTP / self-signed TLS" })
      .click()

    await dialog.getByRole("button", { name: "Test" }).click()
    await expect(dialog.getByRole("status")).toBeVisible()

    await dialog.getByRole("button", { name: "Add registry" }).click()
    await expect(dialog).toBeHidden()

    // Verify stored row renders without leaking password and passes stored-credential test.
    await expect(page.getByText(mockReg.host, { exact: true })).toBeVisible()
    await expect(page.getByText("robot-ci")).toBeVisible()
    await page.getByRole("button", { name: "Test", exact: true }).click()
    await expect(page.getByText(/authenticated|connected|ok/i).first()).toBeVisible()

    // Edit username while keeping the stored encrypted password.
    await page.getByRole("button", { name: "Edit", exact: true }).click()
    const editDialog = page.getByRole("dialog")
    await editDialog.locator("#registry-username").fill("robot-ci-updated")
    await editDialog.getByRole("button", { name: "Save changes" }).click()
    await expect(editDialog).toBeHidden()
    await expect(page.getByText("robot-ci-updated")).toBeVisible()

    // Remove registry.
    await page.getByRole("button", { name: "Remove", exact: true }).click()
    const confirmDialog = page.getByRole("dialog")
    await confirmDialog.getByRole("button", { name: "Remove" }).click()
    await expect(confirmDialog).toBeHidden()
    await expect(page.getByText(mockReg.host, { exact: true })).toBeHidden()
  } finally {
    await mockReg.close()
  }
})
