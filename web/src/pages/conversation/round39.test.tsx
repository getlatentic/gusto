import { fireEvent, screen } from "@testing-library/react"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { ConversationPage } from "@/pages/conversation/conversation-page"
import { conversationOf, turnOf } from "@/pages/conversation/fixture"
import { PanelFile } from "@/pages/files/panel-file"
import { pageOf } from "@/pages/files/fixture"
import { renderPage } from "@/test/render"

beforeEach(() => {
  vi.stubGlobal(
    "EventSource",
    class {
      addEventListener() {}
      close() {}
    }
  )
  vi.stubGlobal("matchMedia", (query: string) => ({
    matches: true,
    media: query,
    addEventListener() {},
    removeEventListener() {},
  }))
})

describe("review 39: modified clicks belong to the browser", () => {
  it("leaves a ctrl-click on a notice's Open it to the browser", async () => {
    const page = conversationOf((page) => {
      page.Turns = [
        turnOf("n1", {
          Kind: "notice",
          Said: "Ada changed plan.md.",
          File: "plan.md",
        }),
      ]
    })
    renderPage(
      page.Path,
      "/instances/:id/threads/:thread",
      <ConversationPage />,
      {
        [page.Path]: page,
        [`${page.Path}/turns`]: {
          Turns: page.Turns,
          Version: page.Version,
          Settings: page.Settings.Mark,
        },
      }
    )
    const link = await screen.findByRole("link", { name: "Open it" })
    expect(fireEvent.click(link, { ctrlKey: true })).toBe(true)
  })

  it("leaves a ctrl-click on View source to the browser", async () => {
    const href =
      "/instances/p1/file?path=a.html&from=%2Finstances%2Fp1%2Fthreads%2F1"
    renderPage(
      "/instances/p1/threads/1",
      "/instances/:id/threads/:thread",
      <PanelFile href={href} />,
      {
        [href]: pageOf(
          { Kind: "html", Name: "a.html" },
          { Source: "/instances/p1/file?path=a.html&source=1" }
        ),
      }
    )
    const link = await screen.findByRole("link", { name: "View source" })
    expect(fireEvent.click(link, { ctrlKey: true })).toBe(true)
  })
})
