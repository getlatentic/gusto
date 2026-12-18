import { act, fireEvent, render, screen } from "@testing-library/react"
import { Link, Outlet } from "react-router"
import { describe, expect, it, vi } from "vitest"

import { ChangesPage } from "@/pages/conversation/changes-page"
import type { ChangesData } from "@/pages/conversation/types"
import { PatchFile } from "@/pages/work/patch-file"
import { renderRoutes } from "@/test/render"

const hrefA = "/instances/p1/threads/1/changes/t1"
const hrefB = "/instances/p1/threads/1/changes/t2"

const changes = (turn: string): ChangesData => ({
  Turn: turn,
  Said: "add a greeting",
  Conversation: "/instances/p1/threads/1",
  Room: false,
  Agent: "Ada",
  Unasked: "",
  Done: true,
  Split: false,
  Own: false,
  LeftOut: [],
  LeftOutCount: 0,
  AlsoBrought: [],
  AlsoBroughtCount: 0,
  Unstaged: [],
  UnstagedCount: 0,
  UnstagedAll: false,
  Files: 1,
  Patch: {
    Cut: false,
    Name: "diff.patch",
    Raw: `/jobs/${turn}/files/diff.patch`,
    Whole: "1 KB",
    Shown: "1 KB",
    Empty: false,
    Files: [
      {
        Name: "hello.go",
        Meta: null,
        Binary: false,
        Deleted: false,
        Added: 1,
        Removed: 0,
        Hunks: [
          {
            Header: "@@ -1 +1,2 @@",
            Lines: [
              { Kind: "context", Old: 1, New: 1, Text: "package main" },
              { Kind: "added", Old: 0, New: 2, Text: "var s = 1" },
            ],
          },
        ],
      },
    ],
  },
})

describe("the changes page edges", () => {
  // A comment sent from one turn's changes that lands after the person moved to another turn's changes leaves them where they are.
  it("a comment landing after the person moved to another turn's changes does not take them to the conversation", async () => {
    renderRoutes(
      hrefA,
      () => ({
        path: "/",
        element: (
          <>
            <Link to={hrefB}>Other turn</Link>
            <Outlet />
          </>
        ),
        children: [
          {
            path: "/instances/:id/threads/:thread/changes/:turn",
            element: <ChangesPage />,
          },
          {
            path: "/instances/:id/threads/:thread",
            element: <p>the conversation</p>,
          },
        ],
      }),
      { [hrefA]: changes("t1"), [hrefB]: changes("t2") }
    )
    fireEvent.click(
      await screen.findByRole("button", {
        name: "Comment on hello.go added line 2",
      })
    )
    const before = globalThis.fetch
    let answer: (response: Response) => void = () => {}
    vi.stubGlobal(
      "fetch",
      vi.fn((path: string, init?: RequestInit) => {
        if (init?.method !== "POST") return before(path, init)
        return new Promise<Response>((resolve) => (answer = resolve))
      })
    )
    fireEvent.change(screen.getByRole("textbox"), {
      target: { value: "why 1?" },
    })
    fireEvent.click(screen.getByRole("button", { name: "Send to Ada" }))
    fireEvent.click(screen.getByRole("link", { name: "Other turn" }))
    await screen.findByRole("button", {
      name: "Comment on hello.go added line 2",
    })
    await act(async () => {
      const landed = new Response("", { status: 200 })
      Object.defineProperty(landed, "url", {
        value: new URL("/instances/p1/threads/1#t3", location.origin).href,
      })
      answer(landed)
      await new Promise((resolve) => setTimeout(resolve, 50))
    })
    expect(screen.queryByText("the conversation")).toBeNull()
  }, 15000)

  it("a file's repeated header lines are drawn without duplicate React keys", () => {
    const errors = vi.spyOn(console, "error").mockImplementation(() => {})
    render(
      <PatchFile
        open
        file={{
          Name: "a.txt",
          Meta: ["index 1..2", "index 1..2"],
          Binary: false,
          Deleted: false,
          Added: 0,
          Removed: 0,
          Hunks: [],
        }}
      />
    )
    const keyWarnings = errors.mock.calls.filter((call) =>
      String(call[0]).includes("same key")
    )
    errors.mockRestore()
    expect(keyWarnings).toHaveLength(0)
  })

  // The conversation links to the changes of a reply whose patch is missing when the record left paths out; the page names them.
  it("the page of a turn with no patch still says which paths were not recorded", async () => {
    const page = {
      ...changes("t1"),
      Patch: null,
      UnstagedCount: 2,
      Unstaged: ["a.bin", "b.bin"],
    }
    renderRoutes(
      hrefA,
      () => ({
        path: "/instances/:id/threads/:thread/changes/:turn",
        element: <ChangesPage />,
      }),
      { [hrefA]: page }
    )
    await screen.findByText("Nothing was recorded.")
    expect(screen.queryByText(/a\.bin/)).not.toBeNull()
  })
})
