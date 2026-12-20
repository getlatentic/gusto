import { useState, type ComponentProps } from "react"

// SendOnceForm is a form that posts to the server once: a press while the first is on its way does nothing, so a form that mails or
// opens a checkout does not do it twice.
export function SendOnceForm({ onSubmit, ...form }: ComponentProps<"form">) {
  const [sent, setSent] = useState(false)
  return (
    <form
      method="post"
      {...form}
      onSubmit={(event) => {
        onSubmit?.(event)
        if (sent) event.preventDefault()
        else setSent(true)
      }}
    />
  )
}
