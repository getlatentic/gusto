import { useEffect, useEffectEvent, useRef, useState } from "react"

import { heard } from "@/domain/work"
import { withBase } from "@/lib/base"

// Watched is what a running task has said so far, and how it ended once it has.
export interface Watched {
  said: string
  ended: string
}

// useWatch follows a running task's words from the server's stream as it says them, and says how it ended. The stream is a
// subscription, opened while the task is live and closed when it ends or the page goes; onEnded is told when it ends. The page
// that uses it is drawn afresh for each task, so what it heard is always this task's.
// mostReopens is how many times a stream the server closed is opened again, and reopenAfter how long it waits first.
const mostReopens = 5
const reopenAfter = 2_000

export function useWatch(
  id: string,
  live: boolean,
  onEnded: () => void
): Watched {
  const [watched, setWatched] = useState<Watched>({ said: "", ended: "" })
  const ended = useEffectEvent(onEnded)
  // reopened counts the times in a row a stream the server closed was opened again while the task was still live.
  const [round, setRound] = useState(0)
  const reopened = useRef(0)
  useEffect(() => {
    if (!live) return
    const stream = new EventSource(withBase(`/watch/${encodeURIComponent(id)}`))
    // A stream starts the task's words from their beginning, each time it connects, so the first line it gives starts what is shown.
    let first = true
    stream.onopen = () => {
      first = true
    }
    stream.onmessage = (event: MessageEvent<string>) => {
      // A stream that is giving words is a good one: the next time it drops is counted afresh.
      reopened.current = 0
      const from = first
      first = false
      setWatched((was) => ({
        ...was,
        said: heard(from ? "" : was.said, event.data),
      }))
    }
    // A stream the server closed for good (a session that ended, a task that is gone) never says it ended: the page is read again,
    // and a task the page still says is live is followed again, a few times.
    let retry: number | undefined
    stream.onerror = () => {
      if (stream.readyState !== EventSource.CLOSED) return
      stream.close()
      ended()
      if (reopened.current < mostReopens) {
        reopened.current += 1
        retry = window.setTimeout(() => setRound((now) => now + 1), reopenAfter)
      }
    }
    stream.addEventListener("ended", (event) => {
      stream.close()
      setWatched((was) => ({
        ...was,
        ended: (event as MessageEvent<string>).data,
      }))
      ended()
    })
    return () => {
      stream.close()
      window.clearTimeout(retry)
    }
  }, [id, live, round])
  return watched
}
