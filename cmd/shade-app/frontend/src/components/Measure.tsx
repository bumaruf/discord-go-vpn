import { ArrowDown, ArrowUp } from 'lucide-react'

const marks = {
  rtt: <span>RTT</span>,
  download: <ArrowDown role="img" aria-hidden={false} aria-label="Download" className="size-3 text-download" strokeWidth={2.4} />,
  upload: <ArrowUp role="img" aria-hidden={false} aria-label="Upload" className="size-3 text-upload" strokeWidth={2.4} />,
}

/** One reading of the tunnel, with its unit: "38 ms", "1,2 Mb/s". */
export function Measure({ kind, value }: { kind: keyof typeof marks; value: string }) {
  return (
    <span className="flex h-7 items-center gap-1.5 rounded-full border border-line-segment bg-surface-sunken px-2.5 font-mono text-xs whitespace-nowrap text-muted-foreground tabular-nums">
      {marks[kind]}
      <span className="text-foreground">{value}</span>
    </span>
  )
}
