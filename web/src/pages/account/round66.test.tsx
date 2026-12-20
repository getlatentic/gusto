import { fireEvent, screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { describe, expect, it, vi } from "vitest"

import type { Connection } from "@/domain/connections"
import { ConnectionsPage } from "@/pages/account/connections-page"
import type { ConnectionsData } from "@/pages/account/types"
import { renderPage } from "@/test/render"

const app = (ID: string, Name: string): Connection => ({
  ID,
  Name,
  What: `${Name} things`,
  Offered: true,
  Connected: true,
  SignInAgain: false,
  ForAgents: false,
  Since: 1,
})

const data: ConnectionsData = {
  Person: true,
  Connectors: [app("linear", "Linear"), app("asana", "Asana")],
  Refused: "",
  Done: "",
  Home: null,
  HomeReset: false,
}

describe("review 66: two forms sent at once", () => {
  // The hook keeps one true/false for "sending", so the first answer to arrive says nothing is being sent while the second
  // request is still on its way, and the buttons it was keeping from a second press are free again.
  it("keeps the buttons held until the last of the requests is answered", async () => {
    renderPage("/connections", "/connections", <ConnectionsPage />, {
      "/connections": data,
    })
    const rows = await screen.findAllByTestId("connection")
    const real = globalThis.fetch
    const answers: (() => void)[] = []
    vi.stubGlobal(
      "fetch",
      vi.fn(async (path: string, init?: RequestInit) => {
        if (init?.method !== "POST") return real(path, init)
        await new Promise<void>((resolve) => answers.push(resolve))
        return new Response("", { status: 200 })
      })
    )
    for (const row of rows) {
      fireEvent.click(within(row).getByRole("combobox"))
      await userEvent.click(await screen.findByRole("option", { name: "On" }))
    }
    await waitFor(() => expect(answers).toHaveLength(2))
    const disconnect = screen.getAllByRole("button", { name: "Disconnect" })
    expect(
      disconnect.every((button) => (button as HTMLButtonElement).disabled)
    ).toBe(true)
    answers[0]()
    await new Promise((resolve) => setTimeout(resolve, 50))
    expect(
      disconnect.every((button) => (button as HTMLButtonElement).disabled)
    ).toBe(true)
    answers[1]()
  })
})
