import { redirect, type LoaderFunctionArgs } from "react-router"
import { getAuthStatus, getSystemInfo, type AuthUser, type SystemInfo } from "./api"

export interface AuthPageLoaderData {
  info: SystemInfo | null
}

export interface ProtectedLoaderData {
  user: AuthUser
  info: SystemInfo | null
}

async function fetchInfoSafe(signal?: AbortSignal): Promise<SystemInfo | null> {
  try {
    return await getSystemInfo(signal)
  } catch {
    return null
  }
}

export async function setupLoader({ request }: LoaderFunctionArgs): Promise<AuthPageLoaderData | Response> {
  const [status, info] = await Promise.all([
    getAuthStatus(request.signal),
    fetchInfoSafe(request.signal),
  ])
  if (status.initialized) {
    return redirect(status.authenticated ? "/" : "/login")
  }
  return { info }
}

export async function loginLoader({ request }: LoaderFunctionArgs): Promise<AuthPageLoaderData | Response> {
  const [status, info] = await Promise.all([
    getAuthStatus(request.signal),
    fetchInfoSafe(request.signal),
  ])
  if (!status.initialized) {
    return redirect("/setup")
  }
  if (status.authenticated) {
    return redirect("/")
  }
  return { info }
}

export async function protectedLoader({ request }: LoaderFunctionArgs): Promise<ProtectedLoaderData | Response> {
  const [status, info] = await Promise.all([
    getAuthStatus(request.signal),
    fetchInfoSafe(request.signal),
  ])
  if (!status.initialized) {
    return redirect("/setup")
  }
  if (!status.authenticated || !status.user) {
    return redirect("/login")
  }
  return { user: status.user, info }
}
