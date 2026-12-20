import { fireEvent, render, screen } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

import { cloudPage } from "@/cloud/fixture"
import { SignInPage } from "@/cloud/pages/sign-in-page"
import { SignUpPage } from "@/cloud/pages/sign-up-page"
import { OrgPage } from "@/cloud/pages/org/org-page"
import { InviteDialog } from "@/pages/members/invite-dialog"

// A form that mails, or opens a billing checkout, must do it once: a second submit while the first is on its way is refused,
// as OnceForm does for an invitation.
function secondIsRefused(form: HTMLFormElement) {
  vi.spyOn(console, "error").mockImplementation(() => {})
  fireEvent.submit(form)
  const second = new Event("submit", { cancelable: true, bubbles: true })
  form.dispatchEvent(second)
  return second.defaultPrevented
}

const acme = {
  Slug: "acme-com",
  Name: "Acme",
  Admin: "ada@acme.com",
  Demo: false,
}
const orgView = (set = {}) =>
  cloudPage("org", {
    Org: acme,
    Address: "acme-com.cloud.test",
    Person: { Email: "ada@acme.com", Trial: true },
    IsAdmin: true,
    Admins: 1,
    CanInvite: true,
    Computers: 0,
    Members: [{ Email: "ada@acme.com", Role: "admin", Computer: "" }],
    Teams: [],
    ...set,
  })

describe("review 83: forms that spend a rate-limited resource send once", () => {
  it("sign-in mails one code for two presses", () => {
    render(<SignInPage page={cloudPage("signin", { Sent: false })} />)
    expect(
      secondIsRefused(screen.getByTestId("send-code").closest("form")!)
    ).toBe(true)
  })
  it("the sign-in code is posted once for two presses", () => {
    render(
      <SignInPage page={cloudPage("signin", { Sent: true, Email: "a@b.co" })} />
    )
    expect(
      secondIsRefused(screen.getByTestId("sign-in").closest("form")!)
    ).toBe(true)
  })
  it("welcome back mails one code for two presses", () => {
    render(
      <SignUpPage
        page={cloudPage("signup", { Taken: true, Email: "a@b.co" })}
      />
    )
    expect(
      secondIsRefused(screen.getByTestId("send-code").closest("form")!)
    ).toBe(true)
  })
  it("sign-up makes one organization for two presses", () => {
    render(
      <SignUpPage page={cloudPage("signup", { Taken: false, More: false })} />
    )
    expect(
      secondIsRefused(screen.getByTestId("sign-up").closest("form")!)
    ).toBe(true)
  })
  it("the verification link is mailed once for two presses", () => {
    render(<OrgPage page={orgView()} />)
    expect(
      secondIsRefused(screen.getByTestId("send-link-again").closest("form")!)
    ).toBe(true)
  })
  it("a billing checkout is opened once for two presses", () => {
    render(
      <OrgPage
        page={orgView({
          Billing: {
            Admin: true,
            Active: false,
            Words: "Free trial",
            Provider: "",
            Seats: 0,
            People: 1,
            Offers: [{ Provider: "stripe", Words: "Subscribe" }],
            Manage: false,
            Cancel: false,
            Proposals: null,
          },
        })}
      />
    )
    expect(
      secondIsRefused(screen.getByTestId("subscribe").closest("form")!)
    ).toBe(true)
  })
  it("an invitation is mailed once for two presses", () => {
    render(
      <InviteDialog
        invite={
          { Action: "/org/invite", Team: "w1", Back: "/members" } as never
        }
        open
        onClose={() => {}}
      />
    )
    expect(
      secondIsRefused(screen.getByTestId("invite-form") as HTMLFormElement)
    ).toBe(true)
  })
})
