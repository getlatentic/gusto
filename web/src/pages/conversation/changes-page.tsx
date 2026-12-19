import { useEffect, useRef } from "react"
import { useLocation, useNavigate } from "react-router"

import { PageBar, PageBody } from "@/components/page"
import { conversationOf, TurnChanges } from "@/pages/conversation/turn-changes"

// ChangesPage is one turn's changes as a page of its own, for a window too narrow to show them beside the conversation. A
// comment sent from it goes back to the conversation, where the message now is.
export function ChangesPage() {
  const address = useLocation().pathname
  const navigate = useNavigate()
  const conversation = conversationOf(address)
  // shown is the turn's changes the page shows now, or null once it is left: a comment that lands after the person went to
  // another turn's changes, or elsewhere, does not take them back.
  const shown = useRef<string | null>(address)
  useEffect(() => {
    shown.current = address
    return () => {
      shown.current = null
    }
  }, [address])
  return (
    <>
      <PageBar
        title="Changes"
        crumbs={[{ label: "Conversation", href: conversation }]}
      />
      <PageBody className="max-w-5xl">
        <TurnChanges
          // Each turn's changes are a page of their own: nothing written about one carries to the next.
          key={address}
          href={address}
          // Words typed while the comment was sending stay here to be sent, rather than lost with the page.
          onSent={(landed, left) => {
            if (shown.current === address && !left.trim())
              navigate(landed || conversation)
          }}
        />
      </PageBody>
    </>
  )
}
