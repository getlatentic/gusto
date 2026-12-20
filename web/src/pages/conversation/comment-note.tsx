import { Button } from "@/components/ui/button"
import { useAppDispatch, useAppSelector } from "@/store"
import { commentNotes, type CommentNoteData } from "@/store/comment-notes"

const none: CommentNoteData[] = []

// CommentNote tells each comment that was not sent while its changes were closed or hidden, with its words, so they can be sent
// again, until the person puts it away.
export function CommentNote({ conversation }: { conversation: string }) {
  const notes = useAppSelector(
    (state) => state.commentNotes.by[conversation] ?? none
  )
  const dispatch = useAppDispatch()
  if (notes.length === 0) return null
  return (
    <ul className="m-0 mb-2 grid list-none gap-2 p-0">
      {notes.map((note) => (
        <li key={note.id} role="alert" className="text-sm text-bad">
          {note.why}
          {note.words && (
            <blockquote className="m-0 mt-1 border-l-2 pl-2 whitespace-pre-wrap text-foreground">
              {note.words}
            </blockquote>
          )}
          <Button
            type="button"
            variant="link"
            size="sm"
            className="h-auto p-0 text-sm"
            onClick={() =>
              dispatch(
                commentNotes.actions.dismissed({ conversation, id: note.id })
              )
            }
          >
            Dismiss
          </Button>
        </li>
      ))}
    </ul>
  )
}
