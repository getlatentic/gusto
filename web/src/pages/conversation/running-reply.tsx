import { memo, useEffect, useRef, useState } from "react"
import { CheckIcon, XIcon } from "lucide-react"

import { doingWords, liveItemsShown } from "@/domain/chat-detail"
import { elapsed, type LiveItem } from "@/domain/live-reply"
import { cn } from "@/lib/utils"
import { useArrivals } from "@/motion/use-arrivals"
import { useConversation } from "@/pages/conversation/conversation-context"
import type { ConversationData } from "@/pages/conversation/types"
import { useRunningReply } from "@/pages/conversation/use-live-reply"

// RunningReply is the reply of a conversation that is still being written: what it is doing now, how long it has taken, and
// what it has said and done so far, as it came, as much as the conversation is set to show. inTurn is that it is drawn in its
// turn; since is when it started, in milliseconds, when that is known. The message box stops it.
export function RunningReply({
  page,
  inTurn,
  since,
}: {
  page: ConversationData
  inTurn?: boolean
  since?: number
}) {
  const { detail } = useConversation()
  const reply = useRunningReply(page)
  const all = reply?.items ?? []
  const items = liveItemsShown(all, detail)
  const done = useRef<HTMLElement>(null)
  useArrivals(
    done,
    items.map((_, index) => String(index))
  )
  const latest = all.findLast((item) => item.kind === "step")
  // What the page said when it was drawn holds only until the reply is told: a turn that was waiting may have started since.
  const holding = reply ? reply.holding : page.Holding
  const doing = doingWords(detail, holding, latest?.what)
  return (
    <section
      ref={done}
      aria-label="The reply so far"
      className={cn("grid gap-3", !inTurn && "mt-5 ml-10.5")}
    >
      <p className="m-0 flex items-center gap-3 text-sm font-medium">
        <span
          className="size-3.5 flex-none animate-spin rounded-full border-2 border-input border-t-foreground"
          aria-hidden="true"
        />
        <span role="status">{doing}</span>
        <Elapsed since={since} />
      </p>
      {items.length > 0 && (
        <ol
          aria-label="What it has done so far"
          className="m-0 grid list-none gap-2 p-0 pl-2"
        >
          {reply?.cut && (
            <li className="text-xs text-subtle">
              The start of this turn is left out.
            </li>
          )}
          {items.map((item, index) => (
            <Item
              key={index}
              index={index}
              item={item}
              latest={item === latest}
            />
          ))}
        </ol>
      )}
    </section>
  )
}

// Elapsed is how long the reply has taken, ticking once a second. It keeps its own clock, so the tick draws it alone.
function Elapsed({ since }: { since?: number }) {
  const [started] = useState(() => since ?? Date.now())
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const tick = window.setInterval(() => setNow(Date.now()), 1_000)
    return () => window.clearInterval(tick)
  }, [])
  return (
    <span className="ml-auto font-normal text-subtle tabular-nums">
      {elapsed(Math.max(0, Math.floor((now - started) / 1000)))}
    </span>
  )
}

// Item is one thing the reply said or did. Items already drawn are kept as they are while new ones come.
const Item = memo(function Item({
  index,
  item,
  latest,
}: {
  index: number
  item: LiveItem
  latest: boolean
}) {
  if (item.kind === "said") {
    return (
      <li data-arrive-id={index} className="text-sm whitespace-pre-wrap">
        {item.text}
      </li>
    )
  }
  return (
    <li
      data-arrive-id={index}
      className={cn(
        "flex items-start gap-2 text-xs",
        latest ? "text-foreground" : "text-muted-foreground"
      )}
    >
      {item.failed ? (
        <XIcon
          aria-label="Failed"
          className="mt-0.5 size-3.5 flex-none text-bad"
        />
      ) : (
        <CheckIcon
          aria-hidden="true"
          className={cn("mt-0.5 size-3.5 flex-none", latest && "invisible")}
        />
      )}
      <span className="min-w-0">
        <span className="mr-2 font-semibold">{item.what}</span>
        {item.detail && (
          <span className="font-mono wrap-anywhere">{item.detail}</span>
        )}
      </span>
    </li>
  )
})
