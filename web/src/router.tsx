import { createBrowserRouter } from "react-router"
import { IndexRoute } from "@/routes/index"
import { NotFoundRoute } from "@/routes/not-found"

export const router = createBrowserRouter([
  {
    path: "/",
    Component: IndexRoute,
  },
  {
    path: "*",
    Component: NotFoundRoute,
  },
])
