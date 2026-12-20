import { render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { Provider } from "react-redux"
import { MemoryRouter } from "react-router"
import { describe, expect, it } from "vitest"
import type { ReactNode } from "react"

import { AgentAccess } from "@/pages/members/agent-access"
import { agentOf } from "@/pages/members/fixture"
import { makeStore } from "@/store"

const person = (who: string) => ({ Who: who, Name: who, Initials: "X" })

describe("review 86: the access form keeps what was typed", () => {
  // The add form is keyed by the length of the access list, so a person removed (or added by a colleague, seen on the next
  // read) draws the form again and empties the email being typed.
  it("keeps a half-typed email when another person's access list changes", async () => {
    const store = makeStore()
    const wrap = ({ children }: { children: ReactNode }) => (
      <Provider store={store}>
        <MemoryRouter>{children}</MemoryRouter>
      </Provider>
    )
    const two = agentOf({ Access: [person("a@x.io"), person("b@x.io")] })
    const one = agentOf({ Access: [person("a@x.io")] })
    const { rerender } = render(<AgentAccess agent={two} />, { wrapper: wrap })
    const field = () => screen.getByLabelText("Let somebody work with it")
    await userEvent.type(field(), "carol@x.io")
    expect((field() as HTMLInputElement).value).toBe("carol@x.io")
    rerender(<AgentAccess agent={one} />)
    expect((field() as HTMLInputElement).value).toBe("carol@x.io")
  })
})
