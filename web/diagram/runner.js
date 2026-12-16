/* Runs only inside the opaque-origin diagram sandbox. */
const viewerOrigin = new URL(location.href).origin
const maxTextSize = 30_000

function reportDiagram(data) {
  parent.postMessage(data, viewerOrigin)
}

async function drawDiagram(source) {
  if (source.length > maxTextSize) {
    reportDiagram({ error: "Mermaid diagram source is too large." })
    return
  }
  // Block the two Mermaid configuration syntaxes before parsing. Do not
  // rely on Mermaid's list of secure keys to cover every diagram option.
  if (source.trimStart().startsWith("---") || /%%\s*\{/.test(source)) {
    reportDiagram({ error: "Mermaid configuration overrides are not supported." })
    return
  }
  try {
    mermaid.initialize({
      startOnLoad: false,
      securityLevel: "strict",
      htmlLabels: false,
      flowchart: { htmlLabels: false },
      suppressErrorRendering: true,
      maxTextSize,
      maxEdges: 500,
      theme: matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "default",
    })
    const { svg } = await mermaid.render("viewmd-diagram", source)
    // SVG markup and inline CSS stay in this sandbox. Do not bind Mermaid's
    // event handlers, and disable SVG link navigation within the frame too.
    const output = document.createElement("template")
    output.innerHTML = svg
    for (const link of output.content.querySelectorAll("a")) {
      link.replaceWith(...link.childNodes)
    }
    document.body.replaceChildren(output.content)
    const diagram = document.body.querySelector("svg")
    if (!diagram) throw new Error("Missing SVG")
    const resize = () => reportDiagram({ height: Math.ceil(diagram.getBoundingClientRect().height) })
    new ResizeObserver(resize).observe(diagram)
    resize()
  } catch {
    reportDiagram({ error: "Could not render this Mermaid diagram." })
  }
}

function receiveDiagram(event) {
  if (event.source !== parent || event.origin !== viewerOrigin || typeof event.data?.source !== "string") return
  removeEventListener("message", receiveDiagram)
  void drawDiagram(event.data.source)
}

addEventListener("message", receiveDiagram)
