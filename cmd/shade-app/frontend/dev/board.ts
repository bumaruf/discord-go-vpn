import type { ReactNode } from 'react'
import type { api } from '../src/api'
import type { Actor } from './actor'

export type Api = typeof api

/** One state of a screen or a component, with the Go side answering samples. */
export type Board = {
  render: () => ReactNode
  /** What this board's Go side answers, over sampleApi. */
  api?: Partial<Api>
  /** Gets to a state the screen reaches only by being used. */
  play?: (actor: Actor) => Promise<void>
}

/** What a file in boards/ exports by default: its boards, by name. */
export type Boards = Record<string, Board>
