import { useState } from 'react'
import { cn } from '../src/components/ui'
import { boards } from './boards'

const sizes = ['800×560', '1280×800']

/** The list of boards, and the chosen one in a frame the size of the app's window. */
export function Index() {
  const [shown, setShown] = useState(Object.keys(boards)[0])
  const [size, setSize] = useState(sizes[0])
  const [width, height] = size.split('×')
  const address = `?board=${shown}`

  return (
    <div className="flex h-full">
      <nav className="flex w-56 flex-none flex-col overflow-y-auto border-r border-border p-2">
        {Object.keys(boards).map((id) => (
          <button
            key={id}
            type="button"
            onClick={() => setShown(id)}
            className={cn('rounded-md px-2 py-1 text-left hover:bg-muted', id === shown ? 'bg-muted' : 'text-muted-foreground')}
          >
            {id}
          </button>
        ))}
      </nav>
      <main className="flex min-w-0 flex-1 flex-col gap-3 overflow-auto p-4">
        <div className="flex gap-4 text-muted-foreground">
          {sizes.map((s) => (
            <button key={s} type="button" onClick={() => setSize(s)} className={cn(s === size && 'text-foreground')}>
              {s}
            </button>
          ))}
          <a href={address}>open alone</a>
        </div>
        <iframe key={shown} title={shown} src={address} width={width} height={height} className="flex-none outline outline-border" />
      </main>
    </div>
  )
}
