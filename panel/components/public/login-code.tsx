/** A login code in one box per digit, like the app shows it, so the two are compared at a glance. */
export function LoginCode({ code }: { code: string }) {
  const digits = code.split('')
  return (
    <p className="flex gap-2.5">
      <span className="sr-only">Código {digits.join(' ')}</span>
      {digits.map((digit, i) => (
        <span
          key={i}
          aria-hidden
          className="flex h-15 w-13 items-center justify-center rounded-xl border bg-background font-mono text-3xl font-medium tabular-nums"
        >
          {digit}
        </span>
      ))}
    </p>
  )
}
