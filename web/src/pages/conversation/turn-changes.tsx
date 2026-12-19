import { memo, useCallback, useEffect, useRef, useState } from "react"
import type { FormEvent, ReactNode } from "react"

import { Loading } from "@/components/controls"
import { Button } from "@/components/ui/button"
import { dataOf, useData } from "@/lib/api"
import { withBase } from "@/lib/base"
import { useCommentSend } from "@/pages/conversation/comment-send"
import type { CommentSend } from "@/pages/conversation/comment-send"
import { Summary } from "@/pages/conversation/changes-summary"
import type { ChangesData } from "@/pages/conversation/types"
import { CutNote } from "@/pages/work/cut-note"
import { lineWords, PatchFile } from "@/pages/work/patch-file"
import type { LineComments } from "@/pages/work/patch-file"
import type { DiffFile, DiffLine } from "@/pages/work/types"
import { composing } from "@/lib/composing"

// isChangesHref is whether an address beside a conversation is a turn's changes rather than a file.
export const isChangesHref = (href: string) => href.includes("/changes/")

// openedAll is how many files are drawn open; a turn that changed more is listed folded, to open one at a time.
const openedAll = 8

// TurnChanges is what one turn changed, file by file, with a box on each line to tell the agent about it. A comment is sent
// to the conversation as a message; onSent is given where the server sent the person, which carries a note when it refused.
// The draft is what the person has written, kept when they close the box, open another line's, or switch views, until it is
// sent. The draft and the send are held here, above both views, so a parent that keeps this drawn while it shows something else
// keeps them too.
export function TurnChanges({
  href,
  onSent,
  shown = true,
}: {
  href: string
  onSent: (landed: string, left: string) => void
  // shown says the view is the one in front, not kept drawn behind another.
  shown?: boolean
}) {
  const [whole, setWhole] = useState<boolean | null>(null)
  const [draft, setDraft] = useState("")
  const sender = useCommentSend(draft, setDraft, onSent, {
    conversation: conversationOf(href),
    shown,
  })
  const path = `/app/api${href}${whole ? "?whole=1" : ""}`
  const loaded = useData<ChangesData>(path)
  // A page that can no longer be read for want of a right to it is not kept on show.
  const page = dataOf(loaded)
  if (!page && loaded.state === "failed" && whole !== null)
    return (
      <ViewFailed
        whole={whole}
        message={loaded.message}
        onWhole={() => setWhole(!whole)}
        sender={sender}
      />
    )
  if (!page) return <Loading loaded={loaded}>{() => null}</Loading>
  return (
    <Changes
      key={page.Own ? "own" : "whole"}
      page={page}
      sender={sender}
      draft={draft}
      onDraft={setDraft}
      focusToggle={whole !== null}
      // The view asked for is the other of the one drawn, which stays drawn while that loads.
      onWhole={() => setWhole(page.Own)}
    />
  )
}

// ViewFailed says the view switched to could not be read, with the way back to the other, and how a comment sending ended.
function ViewFailed({
  whole,
  message,
  onWhole,
  sender,
}: {
  whole: boolean
  message: string
  onWhole: () => void
  sender: CommentSend
}) {
  const [landedBefore] = useState(sender.landed)
  return (
    <div className="grid gap-3" data-testid="turn-changes">
      <p
        role="status"
        className="m-0 text-sm text-muted-foreground empty:sr-only"
      >
        {sender.landed > landedBefore && "The comment was sent."}
      </p>
      {sender.refused && (
        <p role="alert" className="m-0 text-sm text-bad">
          {sender.refused}
        </p>
      )}
      <p role="alert" className="m-0 text-sm text-bad">
        {whole ? "Everything that changed" : "This reply's own changes"} could
        not be read: {message}
      </p>
      <Button
        type="button"
        variant="link"
        size="sm"
        className="h-auto w-fit p-0 text-xs"
        // It replaces the switch that was pressed, so focus moves to it rather than to the page.
        autoFocus
        onClick={onWhole}
      >
        {whole
          ? "Show only this reply's changes"
          : "Show everything that changed"}
      </Button>
    </div>
  )
}

// conversationOf is the conversation a turn's changes address is under.
export function conversationOf(href: string): string {
  return href.split("/changes/")[0]
}

interface Target {
  file: number
  name: string
  line: DiffLine
  key: string
}

function Changes({
  page,
  sender,
  onWhole,
  draft,
  onDraft,
  focusToggle,
}: {
  page: ChangesData
  sender: CommentSend
  onWhole: () => void
  draft: string
  onDraft: (words: string) => void
  focusToggle: boolean
}) {
  const [opened, setTarget] = useState<Target | null>(null)
  // The box stays under the file it quotes: when the patch is read again and that file stands elsewhere, the box goes with it, and
  // when it is gone there is no box.
  const placed = opened
    ? (page.Patch?.Files ?? []).findIndex((each) => each.Name === opened.name)
    : -1
  const target = opened && placed >= 0 ? { ...opened, file: placed } : null
  // seen is how many landed comments this view has acted on: when one more lands, the open box closes if nothing is left of
  // what was in it. dismissed is how many were landed when the person last opened a box, which puts away "Sent".
  const [seen, setSeen] = useState(sender.landed)
  const [dismissed, setDismissed] = useState(sender.landed)
  // sentFrom is the line whose box sent the comment on its way; only that box is closed when it lands, not one opened since.
  const [sentFrom, setSentFrom] = useState<Target | null>(null)
  if (sender.landed !== seen) {
    setSeen(sender.landed)
    if (
      draft.trim() === "" &&
      target?.file === sentFrom?.file &&
      target?.key === sentFrom?.key
    )
      setTarget(null)
  }
  const sent = sender.landed > dismissed
  const status = useRef<HTMLParagraphElement>(null)
  const view = useRef<HTMLDivElement>(null)
  const list = useRef<HTMLUListElement>(null)
  const [returnTo, setReturnTo] = useState<Target | null>(null)
  useEffect(() => {
    // "Sent" takes the focus only when nothing else has it, as when the box that had it closed; the person typing on, in a box
    // still open or beside the changes, keeps it.
    const active = document.activeElement
    const free = !active || active === document.body
    const box = active instanceof HTMLTextAreaElement
    if (sent && (free || (view.current?.contains(active) && !box))) {
      status.current?.focus()
    }
  }, [sent, seen])
  useEffect(() => {
    if (!returnTo) return
    const file = list.current?.children.item(returnTo.file)
    const button = [...(file?.querySelectorAll("[data-comment]") ?? [])].find(
      (each) => each.getAttribute("data-comment") === returnTo.key
    )
    if (button instanceof HTMLElement) button.focus()
  }, [returnTo])
  const files = page.Patch?.Files ?? []
  const { landed, clear } = sender
  // The line's button opens its box, or closes it when it is the one open.
  const onComment = useCallback(
    (to: Target) => {
      setDismissed(landed)
      clear()
      setTarget((open) =>
        open?.file === to.file && open.key === to.key ? null : to
      )
    },
    [landed, clear]
  )
  const box = target && (
    <CommentBox
      page={page}
      target={target}
      words={draft}
      onWords={onDraft}
      onCancel={() => {
        setReturnTo(target)
        setTarget(null)
      }}
      sender={{
        ...sender,
        send: (form) => {
          setSentFrom(target)
          sender.send(form)
        },
      }}
    />
  )
  return (
    <div ref={view} className="grid gap-3" data-testid="turn-changes">
      <Summary
        page={page}
        listed={files.length}
        onWhole={onWhole}
        focusToggle={focusToggle}
      />
      {/* The region is always there, so a screen reader announces the words when they are put in it. */}
      <p
        ref={status}
        tabIndex={-1}
        role="status"
        className="m-0 text-sm text-muted-foreground outline-none empty:sr-only"
      >
        {sent && `Sent to ${page.Agent}.`}
      </p>
      {sender.refused && (
        <p role="alert" className="m-0 text-sm text-bad">
          {sender.refused}
        </p>
      )}
      <ul ref={list} className="m-0 grid list-none divide-y p-0">
        {files.map((file, at) => (
          <li key={at} className="py-2">
            <ChangedFile
              file={file}
              at={at}
              open={files.length <= openedAll}
              commenting={!page.Unasked}
              openLine={target?.file === at ? target.key : ""}
              box={target?.file === at ? box : null}
              onComment={onComment}
            />
          </li>
        ))}
      </ul>
      {page.Patch && <CutNote cut={page.Patch} />}
    </div>
  )
}

// ChangedFile is one file of the changes. It is drawn again only when its own props change: typing in a comment box redraws
// the file the box is in, not every file of the turn.
const ChangedFile = memo(function ChangedFile({
  file,
  at,
  open,
  commenting,
  openLine,
  box,
  onComment,
}: {
  file: DiffFile
  at: number
  open: boolean
  commenting: boolean
  openLine: string
  box: ReactNode
  onComment: (to: Target) => void
}) {
  const onLine = useCallback(
    (line: DiffLine, key: string) =>
      onComment({ file: at, name: file.Name, line, key }),
    [onComment, at, file.Name]
  )
  const comments: LineComments | undefined = commenting
    ? { file: file.Name, open: openLine, box, onComment: onLine }
    : undefined
  return <PatchFile file={file} open={open} comments={comments} />
})

// CommentBox is what the person says about a line, sent to the agent as a message quoting the file and the line.
function CommentBox({
  page,
  target,
  words,
  onWords,
  onCancel,
  sender,
}: {
  page: ChangesData
  target: Target
  words: string
  onWords: (words: string) => void
  onCancel: () => void
  sender: CommentSend
}) {
  const send = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    sender.send(event.currentTarget)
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
          if (event.key === "Escape" && !composing(event)) onCancel()
        }}
        className="w-full resize-y rounded-md border border-input bg-background px-3 py-2 text-sm"
      />
      <div className="flex gap-2">
        <Button
          type="submit"
          size="sm"
          disabled={sender.sending || !words.trim()}
        >
          Send to {page.Agent}
        </Button>
        <Button type="button" size="sm" variant="ghost" onClick={onCancel}>
          Cancel
        </Button>
      </div>
    </form>
  )
}
