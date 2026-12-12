import { useEffect, useRef, useState } from "react"
import type { FormEvent } from "react"

import { Loading } from "@/components/controls"
import { Button } from "@/components/ui/button"
import { dataOf, useData, useRefreshAll } from "@/lib/api"
import { withBase } from "@/lib/base"
import { sendForm } from "@/lib/forms"
import { Summary } from "@/pages/conversation/changes-summary"
import type { ChangesData } from "@/pages/conversation/types"
import { CutNote } from "@/pages/work/cut-note"
import { lineWords, PatchFile } from "@/pages/work/patch-file"
import type { LineComments } from "@/pages/work/patch-file"
import type { DiffLine } from "@/pages/work/types"

// isChangesHref is whether an address beside a conversation is a turn's changes rather than a file.
export const isChangesHref = (href: string) => href.includes("/changes/")

// openedAll is how many files are drawn open; a turn that changed more is listed folded, to open one at a time.
const openedAll = 8

// TurnChanges is what one turn changed, file by file, with a box on each line to tell the agent about it. A comment is sent
// to the conversation as a message; onSent is given where the server sent the person, which carries a note when it refused.
// The draft is what the person has written, kept when they close the box, open another line's, or switch views, until it is
// sent; a parent that shows other things in its place keeps it, through draft and onDraft, so it outlives this.
export function TurnChanges({
  href,
  onSent,
  draft: keptDraft,
  onDraft,
}: {
  href: string
  onSent: (landed: string) => void
  draft?: string
  onDraft?: (words: string) => void
}) {
  const [whole, setWhole] = useState<boolean | null>(null)
  const [ownDraft, setOwnDraft] = useState("")
  const draft = keptDraft ?? ownDraft
  const setDraft = onDraft ?? setOwnDraft
  const loaded = useData<ChangesData>(
    `/app/api${href}${whole ? "?whole=1" : ""}`
  )
  const page = dataOf(loaded)
  if (!page) return <Loading loaded={loaded}>{() => null}</Loading>
  return (
    <Changes
      key={page.Own ? "own" : "whole"}
      page={page}
      onSent={onSent}
      draft={draft}
      onDraft={setDraft}
      focusToggle={whole !== null}
      onWhole={() => setWhole((was) => !was)}
    />
  )
}

interface Target {
  file: number
  name: string
  line: DiffLine
  key: string
}

// refusalIn is why the server refused a message, which it says in the address it sends the person on to.
export function refusalIn(landed: string): string {
  const query = landed.split("#")[0].split("?")[1] ?? ""
  return new URLSearchParams(query).get("refused") ?? ""
}

function Changes({
  page,
  onSent,
  onWhole,
  draft,
  onDraft,
  focusToggle,
}: {
  page: ChangesData
  onSent: (landed: string) => void
  onWhole: () => void
  draft: string
  onDraft: (words: string) => void
  focusToggle: boolean
}) {
  const [target, setTarget] = useState<Target | null>(null)
  // openNow is the box open now, for a send that ends after its box was put away or another opened.
  const openNow = useRef<Target | null>(null)
  useEffect(() => {
    openNow.current = target
  }, [target])
  const [sent, setSent] = useState(false)
  // refused is why the last comment was not sent. It is kept here, not in the box, so it is said even when the box was put away
  // while the comment was sending.
  const [refused, setRefused] = useState("")
  const status = useRef<HTMLParagraphElement>(null)
  const list = useRef<HTMLUListElement>(null)
  const [returnTo, setReturnTo] = useState<Target | null>(null)
  useEffect(() => {
    if (sent) status.current?.focus()
  }, [sent])
  useEffect(() => {
    if (!returnTo) return
    const file = list.current?.children.item(returnTo.file)
    const button = [...(file?.querySelectorAll("[data-comment]") ?? [])].find(
      (each) => each.getAttribute("data-comment") === returnTo.key
    )
    if (button instanceof HTMLElement) button.focus()
  }, [returnTo])
  const files = page.Patch?.Files ?? []
  const comments = (at: number, name: string): LineComments | undefined =>
    page.Unasked
      ? undefined
      : {
          file: name,
          open: target?.file === at ? target.key : "",
          onComment: (line, key) => {
            setSent(false)
            setRefused("")
            setTarget({ file: at, name, line, key })
          },
          box: target && (
            <CommentBox
              page={page}
              target={target}
              words={draft}
              onWords={onDraft}
              onCancel={() => {
                setReturnTo(target)
                setTarget(null)
              }}
              onSending={() => {
                setSent(false)
                setRefused("")
              }}
              onRefused={setRefused}
              onSent={(landed) => {
                const open = openNow.current
                if (open?.file === target.file && open.key === target.key) {
                  onDraft("")
                  setTarget(null)
                }
                setSent(true)
                onSent(landed)
              }}
            />
          ),
        }
  return (
    <div className="grid gap-3" data-testid="turn-changes">
      <Summary
        page={page}
        listed={files.length}
        onWhole={onWhole}
        focusToggle={focusToggle}
      />
      {sent && (
        <p
          ref={status}
          tabIndex={-1}
          role="status"
          className="m-0 text-sm text-muted-foreground outline-none"
        >
          Sent to {page.Agent}.
        </p>
      )}
      {refused && (
        <p role="alert" className="m-0 text-sm text-bad">
          {refused}
        </p>
      )}
      <ul ref={list} className="m-0 grid list-none divide-y p-0">
        {files.map((file, at) => (
          <li key={at} className="py-2">
            <PatchFile
              file={file}
              open={files.length <= openedAll}
              comments={comments(at, file.Name)}
            />
          </li>
        ))}
      </ul>
      {page.Patch && <CutNote cut={page.Patch} />}
    </div>
  )
}

// CommentBox is what the person says about a line, sent to the agent as a message quoting the file and the line.
function CommentBox({
  page,
  target,
  words,
  onWords,
  onCancel,
  onSending,
  onRefused,
  onSent,
}: {
  page: ChangesData
  target: Target
  words: string
  onWords: (words: string) => void
  onCancel: () => void
  onSending: () => void
  onRefused: (why: string) => void
  onSent: (landed: string) => void
}) {
  const [sending, setSending] = useState(false)
  const refresh = useRefreshAll()
  const send = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (sending || !words.trim()) return
    setSending(true)
    onSending()
    try {
      const landed = await sendForm(event.currentTarget)
      refresh()
      const refused = refusalIn(landed)
      if (refused) onRefused(`That was not sent: ${refused}`)
      else onSent(landed)
    } catch (err) {
      onRefused(
        `That was not sent. ${err instanceof Error ? err.message : "Try again."}`
      )
    } finally {
      setSending(false)
    }
  }
  return (
    <form
      method="post"
      action={withBase(`${page.Conversation}/changes/${page.Turn}/comment`)}
      onSubmit={send}
      className="grid gap-2"
    >
      <input type="hidden" name="file" value={target.name} />
      <input type="hidden" name="quote" value={target.line.Text} />
      <input
        type="hidden"
        name="line"
        value={
          target.line.Kind === "removed" ? target.line.Old : target.line.New
        }
      />
      <input
        type="hidden"
        name="side"
        value={target.line.Kind === "removed" ? "old" : "new"}
      />
      <textarea
        name="said"
        aria-label={`Tell ${page.Agent} about ${target.name} ${lineWords(target.line)}`}
        placeholder={`Tell ${page.Agent} about this line`}
        autoFocus
        rows={3}
        value={words}
        onChange={(event) => onWords(event.target.value)}
        onKeyDown={(event) => {
          if (event.key === "Escape") onCancel()
        }}
        className="w-full resize-y rounded-md border border-input bg-background px-3 py-2 text-sm"
      />
      <div className="flex gap-2">
        <Button type="submit" size="sm" disabled={sending || !words.trim()}>
          Send to {page.Agent}
        </Button>
        <Button type="button" size="sm" variant="ghost" onClick={onCancel}>
          Cancel
        </Button>
      </div>
    </form>
  )
}
