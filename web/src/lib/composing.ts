import type { KeyboardEvent } from "react"

// composing is whether a key press belongs to an input method choosing its words: the Enter that picks a candidate is not an
// Enter for the page. Safari ends a composition with a key press that says it is no longer composing and has the key code 229.
export const composing = (event: KeyboardEvent): boolean =>
  event.nativeEvent.isComposing || event.keyCode === 229
