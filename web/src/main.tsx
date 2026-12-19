import { StrictMode } from "react"
import { createRoot } from "react-dom/client"
import { Provider } from "react-redux"
import { createBrowserRouter } from "react-router"
import { RouterProvider } from "react-router/dom"

import "./index.css"

import { TooltipProvider } from "@/components/ui/tooltip"
import { basePath } from "@/lib/base"
import { AppPagesProvider } from "@/router/app-pages"
import { appRoutes } from "@/router/app-routes"
import { makeStore } from "@/store"

const store = makeStore()
const routes = appRoutes(store)
const router = createBrowserRouter(routes, {
  basename: basePath() || undefined,
})

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <Provider store={store}>
      <TooltipProvider>
        <AppPagesProvider routes={routes}>
          <RouterProvider router={router} />
        </AppPagesProvider>
      </TooltipProvider>
    </Provider>
  </StrictMode>
)
