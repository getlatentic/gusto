import { createContext, useContext, useMemo, type ReactNode } from "react"
import { matchRoutes, type RouteObject } from "react-router"

// An address is an app page when the app's own route table draws it; any other address is a page the server still draws.
export type IsAppPage = (href: string) => boolean

// appPageMatcher reads the route table the router is made from, so the app's pages are named in one place. Only the path of
// an address is matched: its query and fragment do not change which page draws it.
export function appPageMatcher(routes: RouteObject[]): IsAppPage {
  return (href) => {
    const path = pathOf(href)
    return isServerPath(path) && matchRoutes(routes, path) !== null
  }
}

// A server path begins with one slash; two begin an address of another host.
function isServerPath(path: string): boolean {
  return path.startsWith("/") && !path.startsWith("//")
}

function pathOf(href: string): string {
  return href.split(/[?#]/, 1)[0]
}

// Outside a provider no address is the app's, so a link falls back to loading the page: slower, but never a page that is
// not drawn.
const AppPages = createContext<IsAppPage>(() => false)

export function AppPagesProvider({
  routes,
  children,
}: {
  routes: RouteObject[]
  children: ReactNode
}) {
  const isAppPage = useMemo(() => appPageMatcher(routes), [routes])
  return <AppPages value={isAppPage}>{children}</AppPages>
}

export function useIsAppPage(): IsAppPage {
  return useContext(AppPages)
}
