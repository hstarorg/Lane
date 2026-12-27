import { useLoaderData } from "react-router"
import { AuthShell } from "@/features/auth/components/auth-shell"
import { LoginForm } from "@/features/auth/components/login-form"
import type { AuthPageLoaderData } from "@/features/auth/loaders"

export function LoginRoute() {
  const { info } = useLoaderData<AuthPageLoaderData>()
  return (
    <AuthShell mode="login" info={info}>
      <LoginForm />
    </AuthShell>
  )
}
