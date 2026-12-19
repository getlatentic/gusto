import { fireEvent, render, screen } from "@testing-library/react"
import { describe, expect, it } from "vitest"

import { cloudPage } from "@/cloud/fixture"
import { DemoFormPage } from "@/cloud/pages/demo-form-page"

// A demo is a computer started on the host's money: a second press of Start while the first is on its way must do nothing, as
// OnceForm does for an invitation, or the visitor lands on "That address has a demo running" for the demo they just made.
describe("starting a demo", () => {
  it("sends the form once when its button is pressed twice", () => {
    render(<DemoFormPage page={cloudPage("demo", {})} />)
    const form = screen.getByTestId("start-demo").closest("form")!
    const sent: boolean[] = []
    form.addEventListener("submit", (event) =>
      sent.push(!event.defaultPrevented)
    )
    fireEvent.submit(form)
    const second = new Event("submit", { cancelable: true, bubbles: true })
    form.dispatchEvent(second)
    expect(second.defaultPrevented).toBe(true)
  })
})
