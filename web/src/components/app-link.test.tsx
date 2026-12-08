import { fireEvent, render, screen } from "@testing-library/react"
import { createMemoryRouter, type RouteObject } from "react-router"
import { RouterProvider } from "react-router/dom"
import { afterEach, describe, expect, it } from "vitest"

import { AppLink } from "@/components/app-link"
import { AppPagesProvider } from "@/router/app-pages"

const routes: RouteObject[] = [
  {
    path: "/chat",
    element: <AppLink href="/jobs/t1?tab=log">Task</AppLink>,
  },
  { path: "/jobs/:id", element: <p>The task page</p> },
]

function drawAt(at: string, provided = true) {
  const router = createMemoryRouter(routes, { initialEntries: [at] })
  const app = <RouterProvider router={router} />
  render(
    provided ? <AppPagesProvider routes={routes}>{app}</AppPagesProvider> : app
  )
  return router
}

afterEach(() => {
  document.head.querySelector('meta[name="gusto-base"]')?.remove()
})

function serveUnder(base: string) {
  const meta = document.createElement("meta")
  meta.name = "gusto-base"
  meta.content = base
  document.head.append(meta)
}

describe("AppLink", () => {
  it("opens a page the app draws within the app, without loading it", () => {
    const router = drawAt("/chat")
    fireEvent.click(screen.getByRole("link", { name: "Task" }))
    expect(screen.getByText("The task page")).toBeTruthy()
    expect(router.state.location.pathname).toBe("/jobs/t1")
    expect(router.state.location.search).toBe("?tab=log")
  })

  it("loads a page the server draws, under the base path", () => {
    serveUnder("/workspace/acme")
    const router = createMemoryRouter(
      [
        {
          path: "/",
          element: <AppLink href="/jobs/t1/bundle">Bundle</AppLink>,
        },
      ],
      { initialEntries: ["/"] }
    )
    render(
      <AppPagesProvider routes={routes}>
        <RouterProvider router={router} />
      </AppPagesProvider>
    )
    expect(
      screen.getByRole("link", { name: "Bundle" }).getAttribute("href")
    ).toBe("/workspace/acme/jobs/t1/bundle")
  })

  it("loads every page when no route table is given, rather than open one the app may not draw", () => {
    drawAt("/chat", false)
    const link = screen.getByRole("link", { name: "Task" })
    expect(link.getAttribute("href")).toBe("/jobs/t1?tab=log")
    expect(screen.queryByText("The task page")).toBeNull()
  })
})
