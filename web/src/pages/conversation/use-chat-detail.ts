import { useState } from "react"

import { isChatDetail, type ChatDetail } from "@/domain/chat-detail"

const detailKey = "gusto-chat-detail"

// keptDetail is the detail chosen last on this device; a browser that keeps nothing shows every step.
function keptDetail(): ChatDetail {
  try {
    const kept = localStorage.getItem(detailKey)
    return isChatDetail(kept) ? kept : "all"
  } catch {
    return "all"
  }
}

// useChatDetail is how much of an agent's work this device shows, kept between visits.
export function useChatDetail(): [ChatDetail, (detail: ChatDetail) => void] {
  const [detail, setDetail] = useState(keptDetail)
  const choose = (chosen: ChatDetail) => {
    setDetail(chosen)
    try {
      localStorage.setItem(detailKey, chosen)
    } catch {
      // A browser that keeps nothing forgets the choice when the page closes.
    }
  }
  return [detail, choose]
}
