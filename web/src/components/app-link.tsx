import type { ComponentProps } from "react"
import { Link } from "react-router"

import { withBase } from "@/lib/base"
import { useIsAppPage } from "@/router/app-pages"

// AppLink is a link to a page of this server. A page the app draws opens within the app, without reloading; any other page is
// one the server still draws, and the link loads it.
export function AppLink({
  href,
  ...props
}: ComponentProps<"a"> & { href: string }) {
  const isAppPage = useIsAppPage()
  return isAppPage(href) ? (
    <Link to={href} {...props} />
  ) : (
    <a href={withBase(href)} {...props} />
  )
}
