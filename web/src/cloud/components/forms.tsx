import { useId, useState, type ComponentProps, type ReactNode } from "react"

import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Textarea } from "@/components/ui/textarea"
import { cn } from "@/lib/utils"

// Field is one labelled box of a form.
export function Field({
  label,
  className,
  ...input
}: { label: ReactNode } & ComponentProps<typeof Input>) {
  const id = useId()
  return (
    <div className="grid gap-1.5">
      <Label htmlFor={id} className="text-muted-foreground">
        {label}
      </Label>
      <Input id={id} className={cn("h-11", className)} {...input} />
    </div>
  )
}

// TextField is one labelled box of a form that takes a few lines.
export function TextField({
  label,
  className,
  ...input
}: { label: ReactNode } & ComponentProps<typeof Textarea>) {
  const id = useId()
  return (
    <div className="grid gap-1.5">
      <Label htmlFor={id} className="text-muted-foreground">
        {label}
      </Label>
      <Textarea id={id} className={cn("min-h-28", className)} {...input} />
    </div>
  )
}

// Submit is a form's one way to send it, as wide as the form.
export function Submit({ className, ...props }: ComponentProps<typeof Button>) {
  return <Button className={cn("h-11", className)} type="submit" {...props} />
}

// OnceForm is a form that does something once, such as joining by an invitation: a press while it is on its way does nothing,
// and its button says it is working.
export function OnceForm({
  button,
  busy,
  testId = "confirm",
  children,
  ...form
}: {
  button: string
  busy: string
  testId?: string
  children?: ReactNode
} & ComponentProps<"form">) {
  const [sent, setSent] = useState(false)
  return (
    <form
      className="grid gap-3"
      method="post"
      {...form}
      onSubmit={(event) => {
        if (sent) event.preventDefault()
        else setSent(true)
      }}
    >
      {children}
      <Submit aria-disabled={sent || undefined} data-testid={testId}>
        {sent ? busy : button}
      </Submit>
    </form>
  )
}
