import { useEffect, useLayoutEffect, useState } from "react"

type WatchStatus = "connecting" | "watching" | "degraded" | "disconnected"
type ScrollPosition = { url: string; x: number; y: number }
const scrollKey = "viewmd:reload-scroll"

function takeScrollPosition(): ScrollPosition | undefined {
  try {
    const saved = sessionStorage.getItem(scrollKey)
    if (saved === null) return
    sessionStorage.removeItem(scrollKey)
    const position: ScrollPosition = JSON.parse(saved)
    if (position.url === window.location.href) return position
  } catch {
    // Storage may be unavailable or contain an invalid entry.
  }
}

function saveScrollPosition(position: ScrollPosition | undefined) {
  if (!position) return
  try {
    sessionStorage.setItem(scrollKey, JSON.stringify(position))
  } catch {
    // Live refresh does not depend on storage.
  }
}

function scrollToFragmentIfNeeded() {
  const { hash } = window.location
  if (!hash || window.scrollY !== 0) return
  try {
    const id = decodeURIComponent(hash.slice(1))
    document.getElementById(id)?.scrollIntoView()
  } catch {
    // Ignore malformed fragment encodings.
  }
}

export function useLivePreview(path: string | undefined, revision: string | undefined, ready: boolean) {
  const [status, setStatus] = useState<WatchStatus>("connecting")
  const [savedScroll] = useState(takeScrollPosition)

  // The article arrives asynchronously, after the browser normally restores
  // scroll or seeks the fragment. Restore only after it is in the DOM.
  useLayoutEffect(() => {
    if (!ready) return
    if (savedScroll) {
      window.scrollTo(savedScroll.x, savedScroll.y)
    } else {
      scrollToFragmentIfNeeded()
    }
  }, [ready, savedScroll])

  useEffect(() => {
    if (!path || !revision) return
    const encoded = path.split("/").map(encodeURIComponent).join("/")
    const url = `/api/events/doc/${encoded}?revision=${encodeURIComponent(revision)}`
    let events: EventSource | undefined
    function reload() {
      events?.close()
      // Keep the previous reading position through a temporarily unavailable
      // page, which is too short to represent that scroll offset itself.
      const position = ready ? { url: window.location.href, x: window.scrollX, y: window.scrollY } : savedScroll
      saveScrollPosition(position)
      window.location.reload()
    }
    function connect() {
      const source = new EventSource(url)
      events = source
      source.addEventListener("revision", (event: MessageEvent<string>) => {
        if (event.data !== revision) reload()
      })
      source.addEventListener("watch", (event: MessageEvent<string>) => {
        setStatus(event.data === "degraded" ? "degraded" : "watching")
      })
      source.onerror = () => setStatus("disconnected")
    }
    function disconnect() {
      events?.close()
      events = undefined
    }
    function resume(event: PageTransitionEvent) {
      if (event.persisted && !events) connect()
    }
    connect()
    // Don't hold the watch if the browser puts this page in its history cache.
    window.addEventListener("pagehide", disconnect)
    window.addEventListener("pageshow", resume)
    return () => {
      disconnect()
      window.removeEventListener("pagehide", disconnect)
      window.removeEventListener("pageshow", resume)
    }
  }, [path, revision, ready, savedScroll])

  return status
}
