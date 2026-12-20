import { useRef, useState, type FormEvent } from "react"
import { useNavigate } from "react-router"

import { sendForm } from "@/lib/forms"
import type { ConversationData } from "@/pages/conversation/types"
import { useRefreshConversation } from "@/pages/conversation/use-refresh-conversation"
import { withBase } from "@/lib/base"

// useRoomForm sends one of the room's forms without leaving the page, then shows what the server said: it moves to where the
// server sent the person (a refusal is said there, with its dialog open), and reads the room, its turns and the side list again.
// A form the server turned away outright (not the person's to send) leaves its reason in failed. send and submit say whether it was sent.
export function useRoomForm(page: ConversationData) {
  const navigate = useNavigate()
  const refresh = useRefreshConversation(page.Path)
  const [failed, setFailed] = useState("")
  const sending = useRef(new WeakSet<HTMLFormElement>())
  // A form that is already on its way is not sent again: pressing its button twice is one request.
  const send = async (form: HTMLFormElement) => {
    if (sending.current.has(form)) return false
    sending.current.add(form)
    let landed: string
    setFailed("")
    try {
      landed = await sendForm(form)
    } catch (err) {
      setFailed(err instanceof Error ? err.message : String(err))
      return false
    } finally {
      sending.current.delete(form)
    }
    // A room change shows in the room, its turns and the side list.
    refresh()
    if (landed)
      navigate(landed, { replace: landed.split("?")[0] === page.Path })
    return true
  }
  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    return send(event.currentTarget)
  }
  // post sends a form made here, for an action that is a menu item rather than a form on the page.
  const post = (action: string, fields: Record<string, string> = {}) => {
    const form = document.createElement("form")
    form.method = "post"
    form.action = withBase(action)
    for (const [name, value] of Object.entries(fields)) {
      const field = document.createElement("input")
      field.name = name
      field.value = value
      form.append(field)
    }
    return send(form)
  }
  return { submit, post, send, failed }
}
