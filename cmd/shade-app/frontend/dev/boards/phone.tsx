import { LoginQRDialog } from '../../src/components/LoginQRDialog'
import type { Api, Board, Boards } from '../board'
import { signedIn } from '../samples'

const opened = (createLoginQR: Api['createLoginQR']): Board => ({
  render: () => <LoginQRDialog server={signedIn.server} onClose={() => {}} />,
  api: { createLoginQR },
})

// As long as the server's: 32 bytes in base64url.
const newCode = () => crypto.randomUUID().replaceAll('-', '').padEnd(43, 'x')

const lasting = (ms: number) => async () => ({ code: newCode(), expires_at: new Date(Date.now() + ms).toISOString() })

export default {
  qr: opened(lasting(120_000)),
  /** Expired at once: the old QR stays faded until the next one, 10 seconds later. */
  renewing: opened(lasting(900)),
  generating: opened(() => new Promise(() => {})),
  error: opened(async () => {
    throw new Error('O servidor não respondeu. Confira a internet e tente de novo.')
  }),
} satisfies Boards
