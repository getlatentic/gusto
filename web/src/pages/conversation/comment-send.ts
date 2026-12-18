import { useCallback, useEffect, useRef, useState } from "react"

import { useRefreshAll } from "@/lib/api"
import { sendForm } from "@/lib/forms"
import { useAppDispatch } from "@/store"
import { commentNotes } from "@/store/comment-notes"

// refusalIn is why the server refused a message, which it says in the address it sends the person on to.
export function refusalIn(landed: string): string {
  const query = new URLSearchParams(landed.split("#")[0].split("?")[1] ?? "")
  // A note on a message that was queued is not a refusal of it.
  return query.has("queued") ? "" : (query.get("refused") ?? "")
}

// afterSent is the draft once the words sent have landed: what the person typed after them while they were sending.
export function afterSent(draft: string, sent: string): string {
  return draft.startsWith(sent) ? draft.slice(sent.length).trimStart() : draft
}

export interface CommentSend {
  sending: boolean
  // landed counts the comments the server took, so a view can act on each.
  landed: number
  refused: string
  send: (form: HTMLFormElement) => void
  clear: () => void
}

// useCommentSend sends one comment at a time, whichever box it was written in, and says how the last one went. It is held above
// the boxes and views, so a send that ends after its box was put away still clears what it sent from the draft, or says why it
// was not sent: on the conversation, when the view holding it was closed or is hidden.
export function useCommentSend(
  draft: string,
  setDraft: (words: string) => void,
  // onSent is given where the server sent the person, and what is left of the draft: what they typed while it was sending.
  onSent: (landed: string, left: string) => void,
  // place is the conversation the changes are of, and whether their view is the one shown.
  place: { conversation: string; shown: boolean }
): CommentSend {
  const [sending, setSending] = useState(false)
  const [landed, setLanded] = useState(0)
  const [refused, setRefused] = useState("")
  const latest = useRef(draft)
  useEffect(() => {
    latest.current = draft
  }, [draft])
  const busy = useRef(false)
  // drawn says the box's view is still on the page; a refusal that lands after it was put away is told where onSent takes it.
  const drawn = useRef(true)
  useEffect(() => {
    drawn.current = true
    return () => {
      drawn.current = false
    }
  }, [])
  const shown = useRef(place.shown)
  useEffect(() => {
    shown.current = place.shown
  }, [place.shown])
  const dispatch = useAppDispatch()
  // notSent says why a comment was not sent: in its view, and on the conversation with its words when the view is not seen.
  const notSent = (why: string, words: string) => {
    setRefused(why)
    if (!drawn.current || !shown.current)
      dispatch(
        commentNotes.actions.told({
          conversation: place.conversation,
          why,
          words,
        })
      )
  }
  const refresh = useRefreshAll()
  const clear = useCallback(() => setRefused(""), [])
  const send = async (form: HTMLFormElement) => {
    const words = latest.current
    if (busy.current || !words.trim()) return
    busy.current = true
    setSending(true)
    setRefused("")
    try {
      const where = await sendForm(form)
      refresh()
      const why = refusalIn(where)
      if (why) {
        notSent(`That comment was not sent: ${why}`, words)
        return
      }
      const left = afterSent(latest.current, words)
      setDraft(left)
      setLanded((count) => count + 1)
      onSent(where, left)
    } catch (err) {
      notSent(
        `That comment was not sent. ${err instanceof Error ? err.message : "Try again."}`,
        words
      )
    } finally {
      busy.current = false
      setSending(false)
    }
  }
  return {
    sending,
    landed,
    refused,
    send: (form) => void send(form),
    clear,
  }
}
