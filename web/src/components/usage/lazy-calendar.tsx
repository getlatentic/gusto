import { lazy, Suspense, type ComponentProps } from "react"

import type { Calendar as CalendarType } from "@/components/ui/calendar"

// loadCalendar fetches the calendar and the date library under it, which only a date picker that is open needs. The browser
// keeps the module once fetched, so calling it again costs nothing.
const loadCalendar = () => import("@/components/ui/calendar")

const Calendar = lazy(() =>
  loadCalendar().then((module) => ({ default: module.Calendar }))
)

// preloadCalendar starts fetching the calendar before it is asked for, such as when a pointer comes to the button that opens
// it, so it is usually there by the time the picker opens.
export function preloadCalendar() {
  void loadCalendar()
}

// LazyCalendar is the calendar, fetched the first time it is drawn. Until it comes, an empty space of its size holds its place,
// so the picker around it does not jump.
export function LazyCalendar(props: ComponentProps<typeof CalendarType>) {
  return (
    <Suspense fallback={<CalendarPlaceholder months={props.numberOfMonths} />}>
      <Calendar {...props} />
    </Suspense>
  )
}

// A month of the calendar is seven 2rem days across, and a caption, a row of weekday names and up to six weeks down, with
// 0.75rem around it all; months sit side by side from md up and one above the other below it.
function CalendarPlaceholder({ months = 1 }: { months?: number }) {
  return (
    <div
      aria-busy="true"
      aria-label="Loading calendar"
      className="flex flex-col gap-4 p-3 md:flex-row"
    >
      {Array.from({ length: months }, (_, index) => (
        <div key={index} className="h-[18rem] w-56" />
      ))}
    </div>
  )
}
