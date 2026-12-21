// Takes the place of @wailsio/runtime on the boards (vite.config.ts), so src/api.ts runs as it is.

const listeners = new Map<string, Set<(ev: { data: unknown }) => void>>()

export const Call = {
  ByName: (method: string): Promise<never> => Promise.reject(new Error(`this board has no sample for ${method}`)),
}

export const Events = {
  On(name: string, fn: (ev: { data: unknown }) => void): () => void {
    if (!listeners.has(name)) listeners.set(name, new Set())
    listeners.get(name)!.add(fn)
    return () => listeners.get(name)!.delete(fn)
  },
}

export function emit(name: string, data: unknown) {
  listeners.get(name)?.forEach((fn) => fn({ data }))
}
