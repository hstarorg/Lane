import { createBrowserRouter } from "react-router"
import {
  loginLoader,
  protectedLoader,
  setupLoader,
} from "@/features/auth/loaders"
import { AppLayout } from "@/routes/_layout"
import { RouteErrorBoundary } from "@/routes/error"
import { IndexRoute } from "@/routes/index"
import { LoginRoute } from "@/routes/login"
import { NotFoundRoute } from "@/routes/not-found"
import { ProjectsLayoutRoute } from "@/routes/projects/_layout"
import { ProjectDetailRoute } from "@/routes/projects/detail"
import { ProjectsIndexRoute } from "@/routes/projects/index"
import { SettingsRoute } from "@/routes/settings"
import { SetupRoute } from "@/routes/setup"
import { TargetsRoute } from "@/routes/targets"

export const router = createBrowserRouter([
  {
    path: "/",
    loader: protectedLoader,
    Component: AppLayout,
    ErrorBoundary: RouteErrorBoundary,
    children: [
      {
        index: true,
        Component: IndexRoute,
      },
      {
        path: "projects",
        Component: ProjectsLayoutRoute,
        children: [
          {
            index: true,
            Component: ProjectsIndexRoute,
          },
          {
            path: ":name",
            Component: ProjectDetailRoute,
          },
        ],
      },
      {
        path: "targets",
        Component: TargetsRoute,
      },
      {
        path: "settings",
        Component: SettingsRoute,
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
