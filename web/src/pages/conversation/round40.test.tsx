import { fireEvent, render, screen } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { FileEditor } from "@/pages/files/file-editor"

afterEach(() => vi.unstubAllGlobals())

describe("review 40", () => {
  it("saves the text of a file with the line ends it had (a file of CRLF lines)", async () => {
    let sent = ""
    vi.stubGlobal(
      "fetch",
      vi.fn(async (_url: string, init: RequestInit) => {
        sent = String(init.body)
        return new Response("{}", { status: 200 })
      })
    )
    render(
      <FileEditor
        name="a.txt"
        save="/instances/p/file?path=a.txt"
        opened={{ text: "one\r\ntwo\r\n", seen: "h" }}
        onSaved={() => {}}
        onCancel={() => {}}
      />
    )
    fireEvent.submit(screen.getByTestId("file-edit"))
    await vi.waitFor(() => expect(sent).not.toBe(""))
    expect(new URLSearchParams(sent).get("text")).toBe("one\r\ntwo\r\n")
  })
})

import { bytes } from "@/lib/format"
import { sizeWords } from "@/domain/live-room"

describe("review 40: sizes", () => {
  it("does not call a file just under a megabyte 1024 KB", () => {
    expect(bytes(1_048_575)).not.toBe("1024 KB")
    expect(sizeWords(1_048_575)).not.toBe("1024 KB")
  })
})
