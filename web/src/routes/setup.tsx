import { useLoaderData } from "react-router"
import { AuthShell } from "@/features/auth/components/auth-shell"
import { SetupForm } from "@/features/auth/components/setup-form"
import type { AuthPageLoaderData } from "@/features/auth/loaders"

export function SetupRoute() {
  const { info } = useLoaderData<AuthPageLoaderData>()
  return (
    <AuthShell mode="setup" info={info}>
      <SetupForm />
    </AuthShell>
  )
}
