import { describe, expect, it } from 'vitest'

import { renderMarkdown } from '../markdown'

describe('renderMarkdown', () => {
  it('renders markdown and escapes unsafe html exactly', () => {
    expect(renderMarkdown('Hello **Lab** <script>alert(1)</script>\n\n[docs](/projects)')).toBe(
      '<p>Hello <strong>Lab</strong> &lt;script&gt;alert(1)&lt;/script&gt;</p>\n<p><a href="/projects" target="_blank" rel="noopener noreferrer">docs</a></p>\n',
    )
  })

  it('renders headings lists and hard line breaks exactly', () => {
    expect(renderMarkdown('# 项目记录\n- 样品 A\n- 样品 B\n\n第一行\n第二行')).toBe(
      '<h1>项目记录</h1>\n<ul>\n<li>样品 A</li>\n<li>样品 B</li>\n</ul>\n<p>第一行<br>\n第二行</p>\n',
    )
  })
})
