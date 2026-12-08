import { act, fireEvent, render, screen } from "@testing-library/react"
import { createMemoryRouter, type RouteObject } from "react-router"
import { RouterProvider } from "react-router/dom"
import { afterEach, describe, expect, it, vi } from "vitest"

import { AppPagesProvider } from "@/router/app-pages"
import { useGoTo } from "@/router/use-go-to"

// Here offers a button for each address, so a test moves the way a page does: from an event, after the page is drawn.
function Here() {
  const goTo = useGoTo()
  return ["/jobs/t1?tab=log", "/instances/atlas-1/files?from=x"].map((at) => (
    <button key={at} onClick={() => goTo(at)}>
      {at}
    </button>
  ))
}

const routes: RouteObject[] = [
  { path: "/chat", element: <Here /> },
  { path: "/jobs/:id", element: <Here /> },
]

function drawAtChat() {
  const router = createMemoryRouter(routes, { initialEntries: ["/chat"] })
  render(
    <AppPagesProvider routes={routes}>
      <RouterProvider router={router} />
    </AppPagesProvider>
  )
  return router
}

function stubLocation() {
  const assign = vi.fn()
  vi.stubGlobal("location", { ...window.location, assign })
  return assign
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe("useGoTo", () => {
  it("moves within the app to a page it draws", async () => {
    const assign = stubLocation()
    const router = drawAtChat()
    await act(async () => fireEvent.click(screen.getByText("/jobs/t1?tab=log")))
    expect(router.state.location.pathname).toBe("/jobs/t1")
    expect(router.state.location.search).toBe("?tab=log")
    expect(assign).not.toHaveBeenCalled()
  })

  it("loads a page the server draws", async () => {
    const assign = stubLocation()
    const router = drawAtChat()
    await act(async () =>
      fireEvent.click(screen.getByText("/instances/atlas-1/files?from=x"))
    )
    expect(assign).toHaveBeenCalledWith("/instances/atlas-1/files?from=x")
    expect(router.state.location.pathname).toBe("/chat")
  })
})
