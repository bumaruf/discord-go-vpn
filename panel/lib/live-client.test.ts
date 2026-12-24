import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { followLive, SILENCE_MS } from './live-client'
import { EMPTY_SNAPSHOT } from './live-snapshot'

const encoder = new TextEncoder()
const event = (online: number) =>
  encoder.encode(`data: ${JSON.stringify({ ...EMPTY_SNAPSHOT, online })}\n\n`)

const handlers = { onSnapshot: vi.fn(), onSource: vi.fn(), onSignedOut: vi.fn() }
const fetcher = vi.fn<typeof fetch>()
let stop: () => void
let retry: () => void

/** Opens like provisiond's stream, and ends with the request, as the browser's does. */
function stream(start: (controller: ReadableStreamDefaultController<Uint8Array>) => void) {
  return (_: unknown, init?: RequestInit) =>
    Promise.resolve(
      new Response(
        new ReadableStream<Uint8Array>({
          start(controller) {
            init?.signal?.addEventListener('abort', () => controller.error(init.signal?.reason))
            start(controller)
          },
        }),
      ),
    )
}
const ticket = () => Promise.resolve(Response.json({ ticket: 't', url: 'https://vpn/admin/live' }))
/** A host that is gone: nothing answers, not even a refusal. */
const never = (_: unknown, init?: RequestInit) =>
  new Promise<Response>((_, reject) =>
    init?.signal?.addEventListener('abort', () => reject(init.signal?.reason)),
  )

function follow() {
  ;({ stop, retry } = followLive(handlers))
}

beforeEach(() => {
  vi.useFakeTimers()
  vi.stubGlobal('fetch', fetcher)
  vi.spyOn(console, 'debug').mockImplementation(() => {})
})

afterEach(() => {
  stop()
  vi.useRealTimers()
  vi.unstubAllGlobals()
  vi.resetAllMocks()
})

describe('followLive', () => {
  it('hands over what the stream sends', async () => {
    fetcher
      .mockImplementationOnce(ticket)
      .mockImplementationOnce(stream((controller) => controller.enqueue(event(3))))
    follow()
    await vi.advanceTimersByTimeAsync(10)

    expect(handlers.onSource).toHaveBeenLastCalledWith('live')
    expect(handlers.onSnapshot).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ online: 3 }),
    )
    expect(fetcher.mock.calls[1][1]?.headers).toEqual({ Authorization: 'Bearer t' })
  })

  it('takes a stream that went silent as the server being gone', async () => {
    fetcher
      .mockImplementationOnce(ticket)
      .mockImplementationOnce(stream((controller) => controller.enqueue(event(3))))
      .mockImplementationOnce(ticket)
      .mockImplementation(never)
    follow()
    await vi.advanceTimersByTimeAsync(SILENCE_MS - 100)
    expect(handlers.onSource).toHaveBeenLastCalledWith('live')

    await vi.advanceTimersByTimeAsync(200)
    expect(handlers.onSource).toHaveBeenLastCalledWith('offline')

    // Still gone when the next try hangs too.
    await vi.advanceTimersByTimeAsync(SILENCE_MS * 2)
    expect(handlers.onSource).toHaveBeenLastCalledWith('offline')
  })

  it('stays live while snapshots keep coming', async () => {
    fetcher.mockImplementationOnce(ticket).mockImplementationOnce(
      stream((controller) => {
        const timer = setInterval(() => controller.enqueue(event(1)), 1000)
        setTimeout(() => clearInterval(timer), SILENCE_MS * 3)
      }),
    )
    follow()
    await vi.advanceTimersByTimeAsync(SILENCE_MS * 3)
    expect(handlers.onSource.mock.calls).toEqual([['live']])
  })

  it('says the server is out only after a few refused tries, and comes back', async () => {
    fetcher.mockRejectedValue(new TypeError('Failed to fetch'))
    follow()
    await vi.advanceTimersByTimeAsync(10)
    expect(handlers.onSource).toHaveBeenLastCalledWith('connecting')
    await vi.advanceTimersByTimeAsync(10_000)
    expect(handlers.onSource).toHaveBeenLastCalledWith('offline')

    fetcher.mockReset()
    fetcher.mockImplementationOnce(ticket).mockImplementationOnce(stream(() => {}))
    retry()
    await vi.advanceTimersByTimeAsync(10)
    expect(handlers.onSource).toHaveBeenLastCalledWith('live')
  })

  it.each([401, 403])('ends when the panel answers %i: the session is over', async (status) => {
    fetcher.mockResolvedValue(new Response(null, { status }))
    follow()
    await vi.advanceTimersByTimeAsync(60_000)
    expect(handlers.onSignedOut).toHaveBeenCalledOnce()
    expect(fetcher).toHaveBeenCalledOnce()
    expect(handlers.onSource).not.toHaveBeenCalled()
  })
})
