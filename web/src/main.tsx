import { memo, useEffect, useRef, useState } from "react"
import { createRoot } from "react-dom/client"
import { Alert, AlertDescription, AlertTitle } from "./components/ui/alert"
import { DirectoryNav, MobileDirectory, type Tree, useRescan } from "./directory"
import { mountMermaidDiagrams } from "./mermaidDiagrams"
import { useLivePreview } from "./useLivePreview"
import "./styles.css"

type View = { tree?: Tree } & (
  | { status: "ready"; selectedPath: string; revision: string; documentHTML: string }
  | { status: "unavailable"; selectedPath?: string; revision?: string; message: string }
  | { status: "no-selection"; message: string }
)

function App() {
  const [view, setView] = useState<View | null>(null)
  const selectedPath = view && "selectedPath" in view ? view.selectedPath : undefined
  const revision = view && "revision" in view ? view.revision : undefined
  const live = useLivePreview(selectedPath, revision, view?.status === "ready")
  const rescan = useRescan()
  const directory = view?.tree && { tree: view.tree, selectedPath, rescan }

  useEffect(() => {
    const controller = new AbortController()
    async function load() {
      try {
        const path = window.location.pathname
        const response = await fetch(path === "/" ? "/api/view" : `/api/view${path}`, {
          signal: controller.signal,
        })
        if (!response.ok) throw new Error(`HTTP ${response.status}`)
        const currentView: View = await response.json()
        setView(currentView)
      } catch {
        if (controller.signal.aborted) return
        setView({
          status: "unavailable",
          message: "Reload the page or check that viewmd is still running.",
        })
      }
    }
    void load()
    return () => controller.abort()
  }, [])

  useEffect(() => {
    document.title = selectedPath ? `${selectedPath} · viewmd` : "viewmd"
  }, [selectedPath])

  return (
    <>
      <header className="border-b bg-card text-card-foreground">
        <div className={`flex flex-wrap items-center gap-x-4 gap-y-1 px-4 py-3 sm:px-8${directory ? "" : " mx-auto max-w-4xl"}`}>
          <span className="font-semibold">viewmd</span>
          {directory && <MobileDirectory {...directory} />}
          {selectedPath && (
            <span className="min-w-0 wrap-anywhere text-sm text-muted-foreground">{selectedPath}</span>
          )}
          {revision && (
            <div role="status" className="text-sm text-muted-foreground empty:absolute">
              {live === "disconnected" && "Live updates disconnected; retrying…"}
              {live === "degraded" && "Live updates degraded; retrying…"}
            </div>
          )}
        </div>
      </header>
      <div className={directory ? "lg:grid lg:grid-cols-[17rem_minmax(0,1fr)]" : undefined}>
        {directory && (
          <aside className="hidden border-r bg-card p-4 lg:sticky lg:top-0 lg:block lg:h-dvh lg:self-start lg:overflow-y-auto">
            <DirectoryNav {...directory} />
          </aside>
        )}
        <main className="mx-auto w-full max-w-4xl px-4 py-6 sm:px-8 sm:py-10">
          <Reader view={view} />
        </main>
      </div>
    </>
  )
}

function Reader({ view }: { view: View | null }) {
  if (view === null) {
    return <p role="status" className="text-muted-foreground">Loading preview…</p>
  }
  if (view.status === "ready") {
    return <Article name={view.selectedPath} html={view.documentHTML} />
  }
  if (view.status === "no-selection") {
    return <p className="text-muted-foreground">{view.message}</p>
  }
  return (
    <Alert variant="destructive">
      <AlertTitle>Preview unavailable</AlertTitle>
      <AlertDescription>{view.message}</AlertDescription>
    </Alert>
  )
}

// Watch status changes must not replace the reader's DOM or its diagrams.
const Article = memo(function Article({ name, html }: { name: string; html: string }) {
  const ref = useRef<HTMLElement>(null)
  useEffect(() => mountMermaidDiagrams(ref.current!), [html])
  // Only inject sanitized renderer output from the same-origin view endpoint.
  return <article ref={ref} className="markdown" aria-label={name} dangerouslySetInnerHTML={{ __html: html }} />
})

createRoot(document.getElementById("root")!).render(<App />)
