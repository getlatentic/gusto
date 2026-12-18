import { below } from "@/lib/base"
import { Failure } from "@/lib/http"

// sendForm sends a form as the browser would, without leaving the page, and gives the address the server sent the person on to
// (its path below the base path, and query), which is where any refusal is said. The page then moves there in the app instead of loading it again.
// files are sent as the form's "file" field, for a form whose files are kept by the page rather than by its input. submitter is
// the button the form was sent with: its name and value are sent too, to its own address when it has one, as a browser does.
export async function sendForm(
  form: HTMLFormElement,
  files: File[] = [],
  submitter: HTMLElement | null = null
): Promise<string> {
  try {
    return await post(form, files, submitter)
  } catch (err) {
    // A control that showed a choice as made can take it back: the server did not keep it.
    form.dispatchEvent(new Event("sendfailed"))
    throw err
  }
}

async function post(
  form: HTMLFormElement,
  files: File[],
  submitter: HTMLElement | null
): Promise<string> {
  const multipart = form.enctype === "multipart/form-data"
  const fields = new FormData(form, submitter)
  // A browser whose FormData does not take the button (Safari before 16.4) leaves it out, and Steer would be sent as Queue.
  const name = submitter?.getAttribute("name")
  if (name && !fields.has(name))
    fields.append(name, submitter?.getAttribute("value") ?? "")
  if (files.length) {
    fields.delete("file")
    for (const file of files) fields.append("file", file)
  }
  const body = multipart
    ? fields
    : new URLSearchParams(fields as unknown as Record<string, string>)
  const own = submitter?.getAttribute("formaction")
  const action = own ? new URL(own, document.baseURI).href : form.action
  const answer = await fetch(action, {
    method: "POST",
    credentials: "same-origin",
    body,
  })
  // A session that ended answers 401. Loading the page again takes the person to sign in, and back to this page after.
  if (answer.status === 401) {
    window.location.reload()
    throw new Failure(401, "signed out")
  }
  if (!answer.ok) {
    throw new Failure(
      answer.status,
      (await answer.text()).trim() ||
        answer.statusText ||
        `The server answered ${answer.status}.`
    )
  }
  const landed = new URL(answer.url)
  return landed.origin === location.origin
    ? below(landed.pathname) + landed.search + landed.hash
    : ""
}
