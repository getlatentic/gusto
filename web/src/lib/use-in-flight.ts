import { useRef, useState } from "react"

// useInFlight counts the requests a form hook has out, so that what is held while one is sent stays held until the last of them
// is answered, not until the first.
export function useInFlight(): { busy: boolean; begin: () => () => void } {
  const [count, setCount] = useState(0)
  const open = useRef(0)
  const begin = () => {
    open.current += 1
    setCount(open.current)
    let ended = false
    return () => {
      if (ended) return
      ended = true
      open.current -= 1
      setCount(open.current)
    }
  }
  return { busy: count > 0, begin }
}
