import { act, fireEvent, screen } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { RequestsPage } from "@/pages/admin/requests"
import {
  answered,
  failed,
  following,
  requests,
  Stream,
} from "@/pages/admin/requests-fixtures"
import { renderPage } from "@/test/render"

function openLog(data: Record<string, unknown>, at = "/admin/requests") {
  Stream.opened = []
  vi.stubGlobal("EventSource", Stream)
  return renderPage(at, "/admin/requests", <RequestsPage />, data)
}

function hidden(is: boolean) {
  Object.defineProperty(document, "visibilityState", {
    configurable: true,
    get: () => (is ? "hidden" : "visible"),
  })
  document.dispatchEvent(new Event("visibilitychange"))
}

describe("the request log, live", () => {
  afterEach(() => hidden(false))

  it("reads its page again when the server says calls were written", async () => {
    const { asked } = openLog({ "/admin/requests": requests([answered]) })
    await screen.findAllByTestId("request-row")
    const stream = following()[0]
    expect(stream.url).toBe("/api/usage/live")
    act(() => stream.say("ready"))
    const read = asked.length
    act(() => stream.write())
    await vi.waitFor(() => expect(asked.length).toBeGreaterThan(read))
  })

  it("catches up on what was written while Live was off, once it is on again", async () => {
    const data: Record<string, unknown> = {
      "/admin/requests": requests([answered]),
    }
    openLog(data)
    await screen.findAllByTestId("request-row")
    act(() => following()[0].say("ready"))
    fireEvent.click(screen.getByRole("switch", { name: "Live" }))
    await vi.waitFor(() => expect(following()).toHaveLength(0))
    data["/admin/requests"] = requests([failed, answered])
    fireEvent.click(screen.getByRole("switch", { name: "Live" }))
    await vi.waitFor(() => expect(following()).toHaveLength(1))
    act(() => following()[0].say("ready"))
    await vi.waitFor(() =>
      expect(screen.getAllByTestId("request-row")).toHaveLength(2)
    )
  })

  it("lets go of the stream while the page is out of view, and catches up when it is back", async () => {
    const data: Record<string, unknown> = {
      "/admin/requests": requests([answered]),
    }
    openLog(data)
    await screen.findAllByTestId("request-row")
    act(() => following()[0].say("ready"))
    act(() => hidden(true))
    await vi.waitFor(() => expect(following()).toHaveLength(0))
    data["/admin/requests"] = requests([failed, answered])
    act(() => hidden(false))
    await vi.waitFor(() => expect(following()).toHaveLength(1))
    act(() => following()[0].say("ready"))
    await vi.waitFor(() =>
      expect(screen.getAllByTestId("request-row")).toHaveLength(2)
    )
  })

  it("turns Live off when the server turns the stream away", async () => {
    openLog({ "/admin/requests": requests([answered]) })
    await screen.findAllByTestId("request-row")
    act(() => following()[0].refuse())
    await vi.waitFor(() =>
      expect(
        screen
          .getByRole("switch", { name: "Live" })
          .getAttribute("aria-checked")
      ).toBe("false")
    )
  })

  it("leaves a later page as it is while calls come in, and offers no Live there", async () => {
    openLog(
      { "/admin/requests?after=abc": requests([answered]) },
      "/admin/requests?after=abc"
    )
    await screen.findAllByTestId("request-row")
    expect(following()).toHaveLength(0)
    expect(screen.queryByRole("switch", { name: "Live" })).toBeNull()
  })

  it("stops following new calls when Live is switched off", async () => {
    openLog({ "/admin/requests": requests([answered]) })
    await screen.findAllByTestId("request-row")
    expect(following()).toHaveLength(1)
    fireEvent.click(screen.getByRole("switch", { name: "Live" }))
    await vi.waitFor(() => expect(following()).toHaveLength(0))
  })
})
