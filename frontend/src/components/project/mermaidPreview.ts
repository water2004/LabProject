import mermaid from 'mermaid'

let initialized = false

function ensureInit() {
  if (initialized) return
  mermaid.initialize({
    startOnLoad: false,
    securityLevel: 'strict',
    // Follow the app's light/dark theme at init time. Good enough for editing;
    // a full re-theme on toggle isn't worth the complexity here.
    theme: document.documentElement.classList.contains('dark') ? 'dark' : 'default',
  })
  initialized = true
}

let seq = 0

// Render a mermaid diagram into a fresh container element. Returns the element
// synchronously (Crepe's renderPreview accepts an HTMLElement); the SVG is
// filled in asynchronously once mermaid finishes parsing.
export function renderMermaid(code: string): HTMLElement {
  ensureInit()
  const container = document.createElement('div')
  container.className = 'mermaid-preview'

  const id = `mermaid-${Date.now()}-${seq++}`
  mermaid
    .render(id, code)
    .then(({ svg }) => {
      container.innerHTML = svg
    })
    .catch((err: unknown) => {
      container.classList.add('mermaid-error')
      container.textContent = err instanceof Error ? err.message : '图表语法错误'
    })
  return container
}
