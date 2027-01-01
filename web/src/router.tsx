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
    lazy: { Component: async () => (await import("@/routes/_layout")).AppLayout },
    ErrorBoundary: RouteErrorBoundary,
    children: [
      {
        index: true,
        Component: IndexRoute,
      },
      {
        path: "projects",
        lazy: { Component: async () => (await import("@/routes/projects/_layout")).ProjectsLayoutRoute },
        children: [
          {
            index: true,
            lazy: { Component: async () => (await import("@/routes/projects/index")).ProjectsIndexRoute },
          },
          {
            path: ":name",
            lazy: { Component: async () => (await import("@/routes/projects/detail")).ProjectDetailRoute },
          },
        ],
      },
      {
        path: "targets",
        lazy: { Component: async () => (await import("@/routes/targets")).TargetsRoute },
      },
      {
        path: "settings",
        lazy: { Component: async () => (await import("@/routes/settings")).SettingsRoute },
      },
    ],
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
