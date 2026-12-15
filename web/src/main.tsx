import { useEffect, useState } from "react"
import { createRoot } from "react-dom/client"
import { Alert, AlertDescription, AlertTitle } from "./components/ui/alert"
import "./styles.css"

type View =
  | { status: "ready"; selectedPath: string; documentHTML: string }
  | { status: "unavailable"; selectedPath?: string; message: string }
  | { status: "no-selection"; message: string }

function App() {
  const [view, setView] = useState<View | null>(null)
  const selectedPath = view && "selectedPath" in view ? view.selectedPath : undefined

  useEffect(() => {
    const controller = new AbortController()
    async function load() {
      try {
        const response = await fetch("/api/view", { signal: controller.signal })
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
        <div className="mx-auto flex max-w-4xl flex-wrap items-baseline gap-x-4 gap-y-1 px-4 py-3 sm:px-8">
          <span className="font-semibold">viewmd</span>
          {selectedPath && (
            <span className="min-w-0 wrap-anywhere text-sm text-muted-foreground">{selectedPath}</span>
          )}
        </div>
      </header>
      <main className="mx-auto max-w-4xl px-4 py-6 sm:px-8 sm:py-10">
        {view === null ? (
          <p role="status" className="text-muted-foreground">Loading preview…</p>
        ) : view.status === "ready" ? (
          // Only inject renderer output from the same-origin view endpoint.
          <article className="markdown" aria-label={view.selectedPath}
            dangerouslySetInnerHTML={{ __html: view.documentHTML }} />
        ) : view.status === "no-selection" ? (
          <p className="text-muted-foreground">{view.message}</p>
        ) : (
          <Alert variant="destructive">
            <AlertTitle>Preview unavailable</AlertTitle>
            <AlertDescription>{view.message}</AlertDescription>
          </Alert>
        )}
      </main>
    </>
  )
}

createRoot(document.getElementById("root")!).render(<App />)
