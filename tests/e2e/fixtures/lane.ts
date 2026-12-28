import { execFileSync, spawn, type ChildProcess } from "node:child_process"
import fs from "node:fs"
import net from "node:net"
import os from "node:os"
import path from "node:path"
import { fileURLToPath } from "node:url"
import { test as base, expect, type Page } from "@playwright/test"

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const DEFAULT_BINARY = path.resolve(__dirname, "../../../bin/lane")

export interface SpawnedAgent {
  process: ChildProcess
  workDir: string
  stop: () => Promise<void>
}

export interface LaneServerFixture {
  baseURL: string
  dataDir: string
  binaryPath: string
  startAgent: (
    token: string,
    opts?: { hostname?: string; serverURL?: string },
  ) => SpawnedAgent
}

async function getFreePort(): Promise<number> {
  return new Promise((resolve, reject) => {
    const srv = net.createServer()
    srv.unref()
    srv.on("error", reject)
    srv.listen(0, "127.0.0.1", () => {
      const addr = srv.address()
      if (!addr || typeof addr === "string") {
        srv.close(() => reject(new Error("failed to allocate loopback port")))
        return
      }
      const { port } = addr
      srv.close((err) => (err ? reject(err) : resolve(port)))
    })
  })
}

async function waitForReady(
  url: string,
  proc: ChildProcess,
  getLogs: () => string,
  timeoutMs = 15_000,
): Promise<void> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    if (proc.exitCode !== null) {
      throw new Error(
        `lane server exited early (code=${proc.exitCode}):\n${getLogs()}`,
      )
    }
    try {
      const res = await fetch(`${url}/readyz`)
      if (res.ok) return
    } catch {
      // Server still booting.
    }
    await new Promise((r) => setTimeout(r, 100))
  }
  throw new Error(
    `lane server did not become ready at ${url} within ${timeoutMs}ms:\n${getLogs()}`,
  )
}

async function stopProcess(proc: ChildProcess): Promise<void> {
  if (proc.exitCode !== null || proc.killed) return
  const exited = new Promise<void>((resolve) => {
    proc.once("exit", () => resolve())
  })
  proc.kill("SIGTERM")
  const timer = setTimeout(() => {
    if (proc.exitCode === null) proc.kill("SIGKILL")
  }, 5_000)
  await exited
  clearTimeout(timer)
}

export const test = base.extend<{ lane: LaneServerFixture }>({
  lane: async ({}, use) => {
    const binaryPath = process.env.LANE_BIN
      ? path.resolve(process.env.LANE_BIN)
      : DEFAULT_BINARY

    if (!fs.existsSync(binaryPath)) {
      throw new Error(
        `Lane binary not found at ${binaryPath}. Run 'make build' first.`,
      )
    }

    const port = await getFreePort()
    const baseURL = `http://127.0.0.1:${port}`
    const dataDir = fs.mkdtempSync(path.join(os.tmpdir(), "lane-e2e-"))
    const dbPath = path.join(dataDir, "lane.db")

    let output = ""
    const proc = spawn(
      binaryPath,
      ["-addr", `127.0.0.1:${port}`, "-db", dbPath, "-env", "dev", "-log-level", "warn"],
      { stdio: ["ignore", "pipe", "pipe"] },
    )
    proc.stdout.on("data", (chunk: Buffer) => {
      output += chunk.toString()
    })
    proc.stderr.on("data", (chunk: Buffer) => {
      output += chunk.toString()
    })

    const agents: SpawnedAgent[] = []
    const startAgent: LaneServerFixture["startAgent"] = (token, opts) => {
      const workDir = fs.mkdtempSync(path.join(dataDir, "agent-work-"))
      const args = ["-agent", "-token", token, "-work-dir", workDir, "-log-level", "warn"]
      if (opts?.hostname) args.push("-hostname", opts.hostname)
      if (opts?.serverURL) args.push("-server", opts.serverURL)

      const agentProc = spawn(binaryPath, args, {
        stdio: ["ignore", "pipe", "pipe"],
      })
      const spawned: SpawnedAgent = {
        process: agentProc,
        workDir,
        stop: () => stopProcess(agentProc),
      }
      agents.push(spawned)
      return spawned
    }

    try {
      await waitForReady(baseURL, proc, () => output)
      await use({ baseURL, dataDir, binaryPath, startAgent })
    } finally {
      await Promise.allSettled(agents.map((a) => a.stop()))
      await stopProcess(proc)
      fs.rmSync(dataDir, { recursive: true, force: true })
    }
  },

  baseURL: async ({ lane }, use) => {
    await use(lane.baseURL)
  },
})

export { expect }

export function hasLocalDockerImage(image: string): boolean {
  try {
    execFileSync("docker", ["image", "inspect", image], { stdio: "ignore" })
    return true
  } catch {
    return false
  }
}

export async function setupOwner(
  page: Page,
  username = "admin",
  password = "super-secret-password-1",
): Promise<void> {
  await page.goto("/")
  await expect(page).toHaveURL(/\/setup$/)
  await page.locator("#setup-username").fill(username)
  await page.locator("#setup-password").fill(password)
  await page.locator("#setup-confirm-password").fill(password)
  await page.getByRole("button", { name: "Create owner account" }).click()
  await expect(page).toHaveURL(/\/projects$/)
}
