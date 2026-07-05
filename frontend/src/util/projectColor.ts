// Project card accent palette. Keys are stored on the backend (projects.color);
// keep in sync with validProjectColors in the Go project service.

export interface ProjectColorOption {
  key: string
  label: string
  gradient: string
}

export const PROJECT_COLORS: ProjectColorOption[] = [
  { key: 'blue', label: '蓝', gradient: 'linear-gradient(90deg, #0070f3, #7c3aed)' },
  { key: 'green', label: '绿', gradient: 'linear-gradient(90deg, #10b981, #06b6d4)' },
  { key: 'orange', label: '橙', gradient: 'linear-gradient(90deg, #f59e0b, #ef4444)' },
  { key: 'pink', label: '粉', gradient: 'linear-gradient(90deg, #ec4899, #a855f7)' },
  { key: 'violet', label: '紫', gradient: 'linear-gradient(90deg, #8b5cf6, #3b82f6)' },
  { key: 'teal', label: '青', gradient: 'linear-gradient(90deg, #14b8a6, #22c55e)' },
  { key: 'amber', label: '琥珀', gradient: 'linear-gradient(90deg, #f97316, #eab308)' },
  { key: 'indigo', label: '靛', gradient: 'linear-gradient(90deg, #6366f1, #06b6d4)' },
]

const BY_KEY = new Map(PROJECT_COLORS.map((c) => [c.key, c]))

// Resolve a project's accent gradient. An explicit color key wins; otherwise
// fall back to a stable id-derived choice so existing projects keep their look.
export function projectGradient(color: string | undefined, id: string): string {
  if (color && BY_KEY.has(color)) return BY_KEY.get(color)!.gradient
  let hash = 0
  for (const ch of id) hash = (hash * 31 + ch.charCodeAt(0)) | 0
  return PROJECT_COLORS[Math.abs(hash) % PROJECT_COLORS.length].gradient
}
