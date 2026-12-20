export function mountMermaidDiagrams(article: HTMLElement) {
  const unmount = Array.from(article.querySelectorAll("pre > code.language-mermaid"), mountDiagram)
  return () => unmount.forEach((cleanup) => cleanup())
}

function mountDiagram(code: Element) {
  const pre = code.parentElement!
  const source = code.textContent ?? ""
  const frame = document.createElement("iframe")
  frame.title = "Mermaid diagram"
  frame.className = "mermaid-diagram"
  frame.sandbox.add("allow-scripts")
  frame.src = "/diagram"

  const error = document.createElement("p")
  error.className = "mermaid-error"
  error.setAttribute("role", "status")

  function fail(message: string) {
    stop()
    frame.remove()
    pre.hidden = false
    error.textContent = message
    pre.after(error)
  }
  function load() {
    // An opaque sandbox has no usable target origin. The receiving frame
    // checks our origin and window; we only accept replies from this frame.
    frame.contentWindow?.postMessage({ source }, "*")
  }
  function receive(event: MessageEvent) {
    if (event.source !== frame.contentWindow || event.origin !== "null") return
    const result = event.data
    if (typeof result?.error === "string") {
      fail(result.error)
    } else if (Number.isFinite(result?.height) && result.height > 0) {
      window.clearTimeout(timeout)
      frame.height = String(Math.min(2000, result.height))
      frame.classList.add("mermaid-ready")
      pre.hidden = true
    }
  }
  function stop() {
    window.clearTimeout(timeout)
    frame.removeEventListener("load", load)
    window.removeEventListener("message", receive)
  }

  const timeout = window.setTimeout(() => fail("Mermaid rendering did not finish."), 10_000)
  frame.addEventListener("load", load, { once: true })
  window.addEventListener("message", receive)
  pre.after(frame)
  return () => {
    stop()
    frame.remove()
    error.remove()
    pre.hidden = false
  }
}
