import { useRef, useState, type FormEvent } from "react"
import { useNavigate } from "react-router"

import { isAppPage } from "@/components/app-link"
import { useRefreshAll } from "@/lib/api"
import { sendForm } from "@/lib/forms"
import { useInFlight } from "@/lib/use-in-flight"
import { withBase } from "@/lib/base"

// useWorkForm sends one of the work pages' forms without leaving the page, then goes where the server sent the person, where
// any refusal is said: within the app when the app draws that page, and by loading it when the server does. Every page's data
// is read again, since what changed here shows in the side list and on the other pages too.
export function useWorkForm() {
  const navigate = useNavigate()
  const refreshAll = useRefreshAll()
  const [failed, setFailed] = useState("")
  const flight = useInFlight()
  const sending = useRef(new WeakSet<HTMLFormElement>())
  // send gives where the server sent the person, or nothing when the form was turned away outright.
  const send = async (form: HTMLFormElement): Promise<string> => {
    let landed: string
    setFailed("")
    const end = flight.begin()
    try {
      landed = await sendForm(form)
    } catch (err) {
      setFailed(err instanceof Error ? err.message : String(err))
      return ""
    } finally {
      end()
    }
    refreshAll()
    if (!landed) return ""
    if (isAppPage(landed)) navigate(landed)
    else window.location.assign(withBase(landed))
    return landed
  }
  // A form that is already on its way is not sent again: pressing its button twice is one request.
  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const form = event.currentTarget
    if (sending.current.has(form)) return ""
    sending.current.add(form)
    try {
      return await send(form)
    } finally {
      sending.current.delete(form)
    }
  }
  return { submit, send, failed, sending: flight.busy }
}
