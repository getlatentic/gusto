import { render, screen } from "@testing-library/react"
import { describe, expect, it } from "vitest"

import { cloudPage } from "@/cloud/fixture"
import { PrivacyPage, TermsPage } from "@/cloud/pages/legal-pages"

describe("the privacy notice", () => {
  it("names what the front door collects and who handles it, and speaks of gusto cloud", () => {
    const { container } = render(
      <PrivacyPage page={cloudPage("privacy", { DemoLeft: "30 minutes" })} />
    )
    const text = container.textContent ?? ""
    for (const want of [
      "name, work email address and company",
      "Cloudflare",
      "Amazon Web Services",
      "DeepSeek",
      "Google",
      "It is removed when its time is up",
      "one cookie",
      "Do not put confidential",
      "Nigeria Data Protection Act 2023",
      "Nigeria Data Protection Commission",
      "run by Latentic",
    ]) {
      expect(text, want).toContain(want)
    }
    expect(text.toLowerCase()).not.toContain("haas")
    expect(text).not.toMatch(/latentic agent cloud/i)
  })
})

describe("the terms", () => {
  it("say how long a live workspace lasts, what may not be put into it, and the law", () => {
    const { container } = render(
      <TermsPage page={cloudPage("terms", { DemoLeft: "30 minutes" })} />
    )
    const text = container.textContent ?? ""
    expect(text).toContain("for 30 minutes")
    expect(text).toContain(
      "Do not put confidential, personal or regulated information"
    )
    expect(text).toContain("laws of the Federal Republic of Nigeria")
    expect(text).toContain("These terms are from Latentic")
  })

  it("link to the privacy notice and are reached from the footer of every site page", () => {
    render(<TermsPage page={cloudPage("terms", { DemoLeft: "30 minutes" })} />)
    const links = screen
      .getAllByRole("link")
      .map((link) => link.getAttribute("href"))
    expect(links).toContain("/privacy")
    expect(links).toContain("/terms")
  })
})
