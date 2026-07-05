import mermaid from 'mermaid'

let initialized = false

function ensureInit() {
  if (initialized) return
  mermaid.initialize({
    startOnLoad: false,
    securityLevel: 'strict',
    theme: document.documentElement.classList.contains('dark') ? 'dark' : 'default',
  })
  initialized = true
}

let seq = 0

// Render a mermaid diagram asynchronously and hand the result to `apply`.
// The code-block preview treats a renderPreview() that returns undefined as
// async: it shows a loading placeholder and swaps in whatever `apply` is
// called with. We pass the SVG string on success, or an error element whose
// text describes the syntax problem.
export function renderMermaidAsync(
  code: string,
  apply: (value: string | HTMLElement | null) => void,
): void {
  ensureInit()
  const id = `mermaid-${Date.now()}-${seq++}`
  mermaid
    .render(id, code)
    .then(({ svg }) => {
      // Wrap so our .mermaid-preview centering/scroll styles apply. The
      // code-block sanitizes SVG strings, so hand back a string.
      apply(`<div class="mermaid-preview">${svg}</div>`)
    })
    .catch((err: unknown) => {
      const el = document.createElement('div')
      el.className = 'mermaid-preview mermaid-error'
      el.textContent = err instanceof Error ? err.message : '图表语法错误'
      apply(el)
    })
}
