import { useNavigate } from "react-router"

import { withBase } from "@/lib/base"
import { useIsAppPage } from "@/router/app-pages"

// useGoTo moves the person to an address of this server: within the app when the app draws that page, so nothing reloads,
// and by loading it when the server draws it.
export function useGoTo(): (address: string) => void {
  const navigate = useNavigate()
  const isAppPage = useIsAppPage()
  return (address) => {
    if (isAppPage(address)) void navigate(address)
    else window.location.assign(withBase(address))
  }
}
