import { act, render, renderHook, screen } from "@testing-library/react"
import { Provider } from "react-redux"
import { createMemoryRouter, type RouteObject } from "react-router"
import { RouterProvider } from "react-router/dom"
import { afterEach, describe, expect, it, vi } from "vitest"

import { TooltipProvider } from "@/components/ui/tooltip"
import { api } from "@/store/api"
import { makeStore, type AppStore } from "@/store"
import { compact } from "@/lib/format"
import { agentPageOf, membersOf } from "@/pages/members/fixture"
import { membersRoute } from "@/pages/members/members-routes"

afterEach(() => vi.unstubAllGlobals())

function server(data: Record<string, unknown>) {
  const state = { down: 0 }
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string) => {
      if (state.down)
        return new Response("upstream busy", { status: state.down })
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

describe("review 55: a members page kept after a failed read says so", () => {
  // Files, file, panel file and task pages say the page may be out of date; the members list and the agent beside it keep what
  // they held and say nothing.
  it("says the members list and the open agent may be out of date", async () => {
    const at = "/members/agents/a1?tab=skills"
    const down = server({ "/members": membersOf(), [at]: agentPageOf() })
    const store = draw(at, membersRoute)
    await screen.findByTestId("skills-form")
    down.down = 503
    await act(async () => {
      store.dispatch(api.util.invalidateTags(["Page"]))
    })
    await new Promise((r) => setTimeout(r, 300))
    expect(screen.queryByTestId("skills-form")).not.toBeNull()
    expect(screen.queryByText(/did not load/i)).not.toBeNull()
  })
})

describe("review 55: tokens at a glance", () => {
  it("writes 9,999 tokens as 10k, as 10,000 is", () => {
    expect(compact(9_999)).toBe("10k")
  })
})

describe("review 55: a session that ended while a form was sent", () => {
  // A read that finds the session ended loads the page again, which takes the person to sign in and back. A form sent after the
  // session ended gets the same 401, and only says "sign in first" with no way to it.
  it("loads the page again, as a read does, when a sent form is answered 401", async () => {
    const reload = vi.fn()
    vi.stubGlobal("location", { ...window.location, reload })
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response("sign in first", { status: 401 }))
    )
    document.body.innerHTML =
      '<form method="post" action="/instances/a/threads"><input name="said" value="hi"></form>'
    const { sendForm } = await import("@/lib/forms")
    await sendForm(document.querySelector("form")!).catch(() => {})
    expect(reload).toHaveBeenCalled()
  })
})

describe("review 55: copying the command that verifies a run", () => {
  // A page served over plain http (a server on a local network) has no navigator.clipboard. The other two copy buttons ask with
  // ?. and do nothing; this one throws from its click handler.
  it("does not throw when the browser has no clipboard", async () => {
    const { TaskProof } = await import("@/pages/work/task-proof")
    const { taskOf } = await import("@/pages/work/fixture")
    const { default: userEvent } = await import("@testing-library/user-event")
    const page = taskOf({ Admin: true })
    expect(page.Proof).toBeTruthy()
    Object.defineProperty(navigator, "clipboard", {
      value: undefined,
      configurable: true,
    })
    render(<TaskProof page={page} />)
    const errors: unknown[] = []
    const catcher = (event: ErrorEvent) => {
      errors.push(event.error)
      event.preventDefault()
    }
    window.addEventListener("error", catcher)
    await userEvent.click(
      screen.getByRole("button", { name: "Verify this run" })
    )
    await userEvent.click(await screen.findByRole("button", { name: "Copy" }))
    window.removeEventListener("error", catcher)
    expect(errors).toEqual([])
  })
})

describe("review 55: following a running task whose stream the server closes", () => {
  // An EventSource that is answered 401 (the session ended) or 404 is closed for good and never reconnects. The page of a running
  // task does not poll, so it is left on "Running now: waiting..." with a Stop button, and nothing reads the page again to find out.
  it("reads the page again when the stream is closed for good", async () => {
    const { useWatch } = await import("@/pages/work/use-watch")
    const sources: {
      onerror: (() => void) | null
      readyState: number
      listeners: Record<string, (() => void)[]>
    }[] = []
    vi.stubGlobal(
      "EventSource",
      class {
        static CLOSED = 2
        onerror: (() => void) | null = null
        onmessage = () => {}
        readyState = 0
        constructor() {
          sources.push(this)
        }
        listeners: Record<string, (() => void)[]> = {}
        addEventListener(kind: string, listener: () => void) {
          ;(this.listeners[kind] ??= []).push(listener)
        }
        close() {}
      }
    )
    const ended = vi.fn()
    renderHook(() => useWatch("t1", true, ended))
    act(() => {
      sources[0].readyState = 2
      sources[0].onerror?.()
      sources[0].listeners.error?.forEach((listener) => listener())
    })
    expect(ended).toHaveBeenCalled()
  })
})
