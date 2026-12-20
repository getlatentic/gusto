import { fireEvent, render, screen } from "@testing-library/react"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { cloudPage } from "@/cloud/fixture"
import { Contact } from "@/cloud/pages/landing/contact"

beforeEach(() => {
  Element.prototype.scrollIntoView = vi.fn()
  // jsdom does not navigate; a submit that is let through only logs that.
  vi.spyOn(console, "error").mockImplementation(() => {})
})

describe("review 82: the note to the team", () => {
  it("is sent once when its Send button is pressed twice", () => {
    render(
      <Contact
        page={cloudPage("landing", {
          Book: "",
          TurnstileSite: "",
          Contact: { Error: "", Email: "", Company: "", Note: "", Sent: false },
        })}
      />
    )
    const form = screen.getByTestId("contact-form")
    const first = fireEvent.submit(form)
    const second = fireEvent.submit(form)
    expect(first).toBe(true)
    // The server keeps a note for each post and counts each against the three a visitor may send in a day.
    expect(second).toBe(false)
  })
})
