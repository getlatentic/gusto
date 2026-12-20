import { act, render, screen } from "@testing-library/react"
import { Provider } from "react-redux"
import { createMemoryRouter, type RouteObject } from "react-router"
import { RouterProvider } from "react-router/dom"
import { afterEach, describe, expect, it, vi } from "vitest"

import { TooltipProvider } from "@/components/ui/tooltip"
import { api } from "@/store/api"
import { makeStore, type AppStore } from "@/store"
import { agentPageOf, membersOf } from "@/pages/members/fixture"
import { membersRoute } from "@/pages/members/members-routes"

afterEach(() => vi.unstubAllGlobals())

function server(data: Record<string, unknown>, answer: () => Response) {
  const state = { down: false }
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string) => {
      if (state.down) return answer()
      const key = path.replace(/^\/app\/api/, "")
      return new Response(JSON.stringify(data[key]), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      })
    })
  )
  return state
}

function draw(at: string, route: (store: AppStore) => RouteObject) {
  const store = makeStore()
  const router = createMemoryRouter([route(store)], { initialEntries: [at] })
  render(
    <Provider store={store}>
      <TooltipProvider>
        <RouterProvider router={router} />
      </TooltipProvider>
    </Provider>
  )
  return store
}

describe("review 56: a failed re-read whose answer has no words", () => {
  // Over HTTP/2 a response has no status text, and a gateway may answer 502 or 503 with no body: the error's message is "". The
  // note that the page may be out of date is drawn only when that message is not empty, so the page is kept and says nothing.
  it("still says the page may be out of date when the failure had no words", async () => {
    const at = "/members/agents/a1?tab=skills"
    const down = server(
      { "/members": membersOf(), [at]: agentPageOf() },
      () => new Response(null, { status: 503 })
    )
    const store = draw(at, membersRoute)
    await screen.findByTestId("skills-form")
    down.down = true
    await act(async () => {
      store.dispatch(api.util.invalidateTags(["Page"]))
    })
    await new Promise((r) => setTimeout(r, 300))
    expect(screen.queryByTestId("skills-form")).not.toBeNull()
    expect(screen.queryByText(/did not load/i)).not.toBeNull()
  })
})

describe("review 56: a sent form refused with no words", () => {
  // A form refused by a gateway with no body (and, over HTTP/2, no status text) leaves failed as "", which FormFailed draws as
  // nothing: the person presses the button and is told nothing.
  it("gives a reason when the form was refused with an empty answer", async () => {
    const { renderHook, act: actHook } = await import("@testing-library/react")
    const { MemoryRouter } = await import("react-router")
    const { useWorkForm } = await import("@/pages/work/use-work-form")
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(null, { status: 502 }))
    )
    const store = makeStore()
    const { result } = renderHook(() => useWorkForm(), {
      wrapper: ({ children }) => (
        <Provider store={store}>
          <MemoryRouter>{children}</MemoryRouter>
        </Provider>
      ),
    })
    document.body.innerHTML =
      '<form method="post" action="/jobs/a/stop"></form>'
    await actHook(async () => {
      await result.current.send(document.querySelector("form")!)
    })
    expect(result.current.failed).not.toBe("")
  })
})

describe("review 56: a stream the server closed while the task is still live", () => {
  // An EventSource whose reconnect is answered 502 or 503 (a proxy during a restart) is closed for good. The page is read again, but
  // a task that is still running leaves `live` true, so the effect does not run again: the page says "Running now" and nothing it
  // says after that arrives.
  it("follows the task again when the stream closed and the page still says it is live", async () => {
    const { renderHook, waitFor } = await import("@testing-library/react")
    const { useWatch } = await import("@/pages/work/use-watch")
    const sources: { onerror: (() => void) | null; readyState: number }[] = []
    vi.stubGlobal(
      "EventSource",
      class {
        static CLOSED = 2
        onerror: (() => void) | null = null
        onmessage = () => {}
        onopen = () => {}
        readyState = 0
        constructor() {
          sources.push(this)
        }
        addEventListener() {}
        close() {}
      }
    )
    const ended = vi.fn()
    renderHook(() => useWatch("t1", true, ended))
    act(() => {
      sources[0].readyState = 2
      sources[0].onerror?.()
    })
    expect(ended).toHaveBeenCalledTimes(1)
    await waitFor(() => expect(sources.length).toBeGreaterThan(1), {
      timeout: 6000,
    })
  }, 10000)
})

describe("review 56: the keeping tab counts days", () => {
  // The policy and the sweep write "1 days" and "1 days ago"; the other counts on the page go through plural.
  it("says 1 day, not 1 days", async () => {
    const { KeepingTab } = await import("@/pages/admin/records/keeping-tab")
    render(
      <KeepingTab
        keeping={{
          Used: "1 MB",
          WorkingFolders: "2",
          Jobs: 1,
          Policy: [{ State: "finished", WorkingFolder: 1, Record: 1 }],
          Removes: true,
          HeldTasks: null,
          HeldPeople: null,
          Upcoming: [
            {
              job: "j1",
              brief: "b",
              kind: "folder",
              state: "finished",
              days: 1,
              bytes: 10,
            },
          ],
          UpcomingFreed: "10 bytes",
        }}
      />
    )
    expect(document.body.textContent).not.toMatch(/(^|\D)1 days/)
  })
})
