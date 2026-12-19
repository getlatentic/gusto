import { useSyncExternalStore } from "react"

import { isChatDetail, type ChatDetail } from "@/domain/chat-detail"

// keyOf is where a person's choice is kept in the browser, so two people who share one keep their own.
const keyOf = (person: string) => `gusto-chat-detail:${person}`

// unkept holds a choice a browser would not keep, for as long as the page is open.
const unkept = new Map<string, ChatDetail>()

// chosen says a choice was made in this tab; another tab hears of it from the browser's storage event.
const chosen = new EventTarget()

function subscribe(changed: () => void): () => void {
  window.addEventListener("storage", changed)
  chosen.addEventListener("change", changed)
  return () => {
    window.removeEventListener("storage", changed)
    chosen.removeEventListener("change", changed)
  }
}

function keptDetail(key: string): ChatDetail {
  try {
    const kept = localStorage.getItem(key)
    if (isChatDetail(kept)) return kept
  } catch {
    // A browser that keeps nothing has only what this page was told.
  }
  return unkept.get(key) ?? "all"
}

// useChatDetail is how much of an agent's work person shows, kept between visits and the same in each of their open tabs.
export function useChatDetail(
  person: string
): [ChatDetail, (detail: ChatDetail) => void] {
  const key = keyOf(person)
  const detail = useSyncExternalStore(subscribe, () => keptDetail(key))
  const choose = (picked: ChatDetail) => {
    try {
      localStorage.setItem(key, picked)
    } catch {
      unkept.set(key, picked)
    }
    chosen.dispatchEvent(new Event("change"))
  }
  return [detail, choose]
}
