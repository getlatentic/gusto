import { Button } from "@/components/ui/button"
import { useAppDispatch, useAppSelector } from "@/store"
import { commentNotes } from "@/store/comment-notes"

// CommentNote tells what became of a comment that ended while its changes were closed or hidden, until the person puts it away.
export function CommentNote({ conversation }: { conversation: string }) {
  const words = useAppSelector((state) => state.commentNotes[conversation])
  const dispatch = useAppDispatch()
  if (!words) return null
  return (
    <p role="alert" className="m-0 mb-2 text-sm text-bad">
      {words}{" "}
      <Button
        type="button"
        variant="link"
        size="sm"
        className="h-auto p-0 text-sm"
        onClick={() => dispatch(commentNotes.actions.dismissed(conversation))}
      >
        Dismiss
      </Button>
    </p>
  )
}
