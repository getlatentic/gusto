import { fireEvent, screen, waitFor } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

import { TokensPage } from "@/pages/admin/tokens"
import { renderPage } from "@/test/render"

describe("review 80", () => {
  it("makes one token when the form is sent twice before the answer", async () => {
    renderPage("/admin/tokens", "/admin/tokens", <TokensPage />, {
      "/admin/tokens": {
        Tokens: [],
        Offered: [{ Scope: "submit", Words: "send tasks" }],
        Refused: "",
      },
    })
    const read = vi.mocked(fetch).getMockImplementation()!
    let made = 0
    let open!: () => void
    const gate = new Promise<void>((resolve) => (open = resolve))
    vi.mocked(fetch).mockImplementation(async (path, init) => {
      if (init?.method !== "POST") return read(path, init)
      const mine = ++made
      await gate
      return mine === 1
        ? new Response(JSON.stringify({ Made: "n", Secret: "gusto_secret" }), {
            status: 200,
          })
        : new Response("a token called n is already in use", { status: 400 })
    })
    fireEvent.change(await screen.findByLabelText("Name"), {
      target: { value: "n" },
    })
    const form = screen
      .getByRole("button", { name: "Make token" })
      .closest("form")!
    fireEvent.submit(form)
    fireEvent.submit(form)
    open()
    await waitFor(() => expect(screen.queryByText("gusto_secret")).toBeTruthy())
    expect(made).toBe(1)
  })
})
