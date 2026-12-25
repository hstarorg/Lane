import { createBrowserRouter } from "react-router"
import {
  loginLoader,
  protectedLoader,
  setupLoader,
} from "@/features/auth/loaders"
import { RouteErrorBoundary } from "@/routes/error"
import { IndexRoute } from "@/routes/index"
import { LoginRoute } from "@/routes/login"
import { NotFoundRoute } from "@/routes/not-found"
import { SetupRoute } from "@/routes/setup"

export const router = createBrowserRouter([
  {
    path: "/",
    loader: protectedLoader,
    Component: IndexRoute,
    ErrorBoundary: RouteErrorBoundary,
  },
  {
    path: "/setup",
    loader: setupLoader,
    Component: SetupRoute,
    ErrorBoundary: RouteErrorBoundary,
  },
  {
    path: "/login",
    loader: loginLoader,
    Component: LoginRoute,
    ErrorBoundary: RouteErrorBoundary,
  },
  {
    path: "*",
    Component: NotFoundRoute,
  },
])
