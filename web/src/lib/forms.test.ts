import { describe, expect, it, vi } from "vitest"

import { sendForm } from "@/lib/forms"

function form(html: string): HTMLFormElement {
  document.body.innerHTML = html
  return document.querySelector("form")!
}

describe("sending a form without leaving the page", () => {
  it("sends its fields and gives where the server sent the person", async () => {
    const answered = vi.fn(async (_: string, init: RequestInit) => {
      expect(String(init.body)).toBe("model=fast&back=%2Fx")
      return Object.defineProperty(new Response("page"), "url", {
        value: `${location.origin}/x?refused=no&refused-seal=s`,
      })
    })
    vi.stubGlobal("fetch", answered)
    const where = await sendForm(
      form(
        '<form method="post" action="/instances/a/model"><input name="model" value="fast"><input name="back" value="/x"></form>'
      )
    )
    expect(where).toBe("/x?refused=no&refused-seal=s")
  })

  it("sends the button it was sent with, to that button's own address", async () => {
    const answered = vi.fn(async (url: string, init: RequestInit) => {
      expect(url).toBe(`${location.origin}/t/queued/7/now`)
      expect(String(init.body)).toBe("said=hi&how=steer")
      return Object.defineProperty(new Response("page"), "url", {
        value: `${location.origin}/t`,
      })
    })
    vi.stubGlobal("fetch", answered)
    const sent = form(
      '<form method="post" action="/t/queued/7"><input name="said" value="hi"><button name="how" value="steer" formaction="/t/queued/7/now">Now</button><button name="how" value="other">Other</button></form>'
    )
    expect(await sendForm(sent, [], sent.querySelector("button"))).toBe("/t")
  })

  it("sends the button where FormData leaves it out, as an older browser's does", async () => {
    const Native = FormData
    vi.stubGlobal(
      "FormData",
      class extends Native {
        constructor(form?: HTMLFormElement) {
          super(form)
        }
      }
    )
    const answered = vi.fn(async (_: string, init: RequestInit) => {
      expect(String(init.body)).toBe("said=hi&now=1")
      return Object.defineProperty(new Response("page"), "url", {
        value: `${location.origin}/t`,
      })
    })
    vi.stubGlobal("fetch", answered)
    const sent = form(
      '<form method="post" action="/t/say"><input name="said" value="hi"><button name="now" value="1">Steer</button></form>'
    )
    await sendForm(sent, [], sent.querySelector("button"))
    expect(answered).toHaveBeenCalledOnce()
    vi.stubGlobal("FormData", Native)
  })

  it("says why the server refused outright", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response("not yours", { status: 403 }))
    )
    await expect(
      sendForm(form('<form method="post" action="/rooms/a/mute"></form>'))
    ).rejects.toThrow("not yours")
  })
})
