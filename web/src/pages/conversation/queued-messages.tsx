import { useEffect, useRef, useState, type FormEvent } from "react"
import { useLocation, useNavigate } from "react-router"
import { CornerDownRightIcon, PencilIcon, XIcon } from "lucide-react"

import { sendOnEnter } from "@/components/chat/composer"
import { Button } from "@/components/ui/button"
import { useRefreshAll } from "@/lib/api"
import { withBase } from "@/lib/base"
import { sendForm } from "@/lib/forms"
import type { ConversationData, QueuedView } from "@/pages/conversation/types"
import { useHolding } from "@/pages/conversation/use-live-reply"
import { SeenReply } from "@/pages/conversation/seen-reply"
import { composing } from "@/lib/composing"

// QueuedMessages is what waits, in order, for the reply being written to end. Each can be changed, sent now (which stops the
// reply, as Steer does), or taken back.
export function QueuedMessages({ page }: { page: ConversationData }) {
  const queued = page.Queued ?? []
  useFocusMessageBox(queued.length === 0)
  if (queued.length === 0) return null
  return <QueuedList page={page} queued={queued} />
}

function QueuedList({
  page,
  queued,
}: {
  page: ConversationData
  queued: QueuedView[]
}) {
  // Sending one now stops the reply only while one is being written; a turn that waits for the agent is not stopped.
  const stops = useHolding(page) === ""
  const list = useRef<HTMLOListElement>(null)
  useKeepFocus(list, queued)
  return (
    <ol
      ref={list}
      aria-label="Messages waiting for the reply to end"
      data-testid="queued"
      className="m-0 mx-auto mb-2 grid w-full max-w-208 list-none gap-1.5 p-0"
    >
      {queued.map((message) => (
        <QueuedMessage
          key={message.ID}
          page={page}
          message={message}
          stops={stops}
        />
      ))}
    </ol>
  )
}

// useFocusMessageBox gives focus to the message box when the list of waiting messages empties while focus was in it, since the
// list is gone and nothing else holds focus. Focus that was elsewhere stays there.
function useFocusMessageBox(empty: boolean) {
  const inside = useRef(false)
  useEffect(() => {
    const list = () =>
      document.activeElement?.closest?.("[data-testid='queued']") != null
    const into = () => {
      inside.current = list()
    }
    const out = (event: FocusEvent) => {
      const to = event.relatedTarget as Element | null
      if (!to?.closest?.("[data-testid='queued']")) inside.current = false
    }
    document.addEventListener("focusin", into)
    document.addEventListener("focusout", out)
    return () => {
      document.removeEventListener("focusin", into)
      document.removeEventListener("focusout", out)
    }
  }, [])
  useEffect(() => {
    if (!empty || !inside.current) return
    inside.current = false
    const lost =
      !document.activeElement || document.activeElement === document.body
    if (lost)
      document
        .querySelector<HTMLElement>("[data-testid='message-box']")
        ?.focus()
  }, [empty])
}

// useKeepFocus puts focus back where it was when the row it was in leaves the list (taken back, or sent): on the row that took its
// place, or on the last one. It follows which row holds focus, and lets go of it when focus goes anywhere else, so focus the person
// moved elsewhere is not pulled back.
function useKeepFocus(
  list: React.RefObject<HTMLOListElement | null>,
  queued: QueuedView[]
) {
  const focused = useRef<string | null>(null)
  const was = useRef<string[]>([])
  useEffect(() => {
    const node = list.current
    if (!node) return
    const rowOf = (target: EventTarget | null) =>
      (target as HTMLElement | null)
        ?.closest?.("[data-queued]")
        ?.getAttribute("data-queued") ?? null
    const into = (event: FocusEvent) => {
      focused.current = rowOf(event.target)
    }
    const out = (event: FocusEvent) => {
      if (!node.contains(event.relatedTarget as Node | null))
        focused.current = null
    }
    node.addEventListener("focusin", into)
    node.addEventListener("focusout", out)
    return () => {
      node.removeEventListener("focusin", into)
      node.removeEventListener("focusout", out)
    }
  }, [list])
  useEffect(() => {
    const ids = queued.map((message) => message.ID)
    const held = focused.current
    const lost =
      !document.activeElement || document.activeElement === document.body
    if (held && !ids.includes(held) && lost) {
      const rows = list.current?.querySelectorAll("li") ?? []
      const at = Math.min(was.current.indexOf(held), rows.length - 1)
      rows[at]?.querySelector<HTMLElement>("button")?.focus()
    }
    was.current = ids
  }, [queued, list])
}

function QueuedMessage({
  page,
  message,
  stops,
}: {
  page: ConversationData
  message: QueuedView
  stops: boolean
}) {
  const [editing, setEditing] = useState(false)
  const [text, setText] = useState(message.Said)
  const [busy, setBusy] = useState(false)
  const [failed, setFailed] = useState("")
  const navigate = useNavigate()
  const { search } = useLocation()
  const refresh = useRefreshAll()
  const path = `${page.Path}/queued/${encodeURIComponent(message.ID)}`
  // Closing the field takes away what had focus, so focus goes back to the button that opened it.
  const row = useRef<HTMLLIElement>(null)
  const wasEditing = useRef(false)
  useEffect(() => {
    if (wasEditing.current && !editing)
      row.current
        ?.querySelector<HTMLButtonElement>('[aria-label="Change"]')
        ?.focus()
    wasEditing.current = editing
  }, [editing])
  const cancel = () => {
    setText(message.Said)
    setEditing(false)
  }
  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (busy) return
    setBusy(true)
    setFailed("")
    try {
      const landed = await sendForm(
        event.currentTarget,
        [],
        (event.nativeEvent as SubmitEvent).submitter
      )
      setEditing(false)
      // A note comes back as the page with it in its address, which the page shows; landing without one drops an earlier note.
      refresh()
      if (landed.includes("?") || search !== "") navigate(landed)
    } catch (err) {
      // Most often the message has started or was taken back elsewhere; the page as it is now says which.
      setFailed(
        `That was not done: ${err instanceof Error ? err.message : "the connection dropped"}.`
      )
      refresh()
    } finally {
      setBusy(false)
    }
  }
  return (
    <li
      ref={row}
      data-queued={message.ID}
      className="rounded-md border bg-sunken py-1.5 pr-1.5 pl-3 text-sm"
    >
      <form
        method="post"
        action={withBase(path)}
        onSubmit={submit}
        className="m-0 flex items-start gap-2"
      >
        <SeenReply page={page} />
        <span className="mt-1 flex-none text-xs text-muted-foreground">
          Queued
        </span>
        {editing ? (
          <textarea
            name="said"
            aria-label="Change the queued message"
            value={text}
            autoFocus
            required
            rows={1}
            onChange={(event) => setText(event.currentTarget.value)}
            onKeyDown={(event) => {
              if (composing(event)) return
              if (event.key === "Escape") cancel()
              else sendOnEnter(event)
            }}
            className="block [field-sizing:content] max-h-40 min-h-6 min-w-0 flex-1 resize-none rounded-sm border border-input bg-surface px-2 py-0.5 leading-6 outline-none"
          />
        ) : (
          <p className="m-0 line-clamp-3 min-w-0 flex-1 py-0.5 leading-6 whitespace-pre-wrap">
            {message.Said}
          </p>
        )}
        <span className="flex flex-none items-center gap-0.5">
          {editing ? (
            <>
              <Button type="button" variant="ghost" size="xs" onClick={cancel}>
                Cancel
              </Button>
              <Button type="submit" size="xs" disabled={busy || !text.trim()}>
                Save
              </Button>
            </>
          ) : (
            <Actions
              path={path}
              busy={busy}
              stops={stops}
              onEdit={
                message.Mine
                  ? () => {
                      setText(message.Said)
                      setEditing(true)
                    }
                  : undefined
              }
            />
          )}
        </span>
      </form>
      {failed && (
        <p role="alert" className="m-0 mt-1 text-xs text-bad">
          {failed}
        </p>
      )}
    </li>
  )
}

// Actions are what can be done to a message while it waits: change it, send it now, or take it back.
function Actions({
  path,
  busy,
  stops,
  onEdit,
}: {
  path: string
  busy: boolean
  stops: boolean
  // onEdit is given for a message the person looking sent, since only they may change its words.
  onEdit?: () => void
}) {
  return (
    <>
      {onEdit && (
        <Button
          type="button"
          variant="ghost"
          size="icon-xs"
          aria-label="Change"
          title="Change"
          onClick={onEdit}
        >
          <PencilIcon />
        </Button>
      )}
      <Button
        type="submit"
        variant="ghost"
        size="icon-xs"
        formAction={withBase(`${path}/now`)}
        disabled={busy}
        aria-label={stops ? "Send now, stopping the reply" : "Send now, first"}
        title={
          stops
            ? "Send now, stopping the reply"
            : "Send now, first: nothing is replying here yet"
        }
      >
        <CornerDownRightIcon />
      </Button>
      <Button
        type="submit"
        variant="ghost"
        size="icon-xs"
        formAction={withBase(`${path}/remove`)}
        disabled={busy}
        aria-label="Remove"
        title="Remove"
      >
        <XIcon />
      </Button>
    </>
  )
}
