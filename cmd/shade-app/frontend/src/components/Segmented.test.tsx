// @vitest-environment jsdom
import { act, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { expect, it } from 'vitest'
import { Segmented } from './Segmented'

const g = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
g.IS_REACT_ACT_ENVIRONMENT = true

function Limit() {
  const [limit, setLimit] = useState(5)
  const options = [2, 5, 8].map((n) => ({ value: n, label: String(n), disabled: n < 4 }))
  return <Segmented labelledBy="limit" options={options} value={limit} onChange={setLimit} />
}

it('is one stop for Tab, where an arrow chooses the next option and takes the focus there', () => {
  act(() => createRoot(document.body.appendChild(document.createElement('div'))).render(<Limit />))
  const stops = () => [...document.querySelectorAll<HTMLElement>('[role="radio"]')].filter((r) => r.tabIndex === 0)
  expect(stops().map((r) => r.textContent)).toEqual(['5'])

  stops()[0].focus()
  act(() => void document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true })))
  expect(document.activeElement!.textContent).toBe('8')
  expect(document.activeElement!.getAttribute('aria-checked')).toBe('true')
  expect(stops().map((r) => r.textContent)).toEqual(['8'])
})
