import { RatePills } from '@/components/charts/rate-pills'
import { Throughput } from '@/components/charts/throughput'
import { Section } from '@/components/ui/section'
import type { LiveState } from '@/hooks/use-live'
import type { ServerState } from './rules'

export function LastMinute({ live, link }: { live: LiveState; link: ServerState['link'] }) {
  return (
    <Section title="Último minuto">
      <div className="flex flex-col gap-3.5 rounded-xl border bg-card p-4">
        {link === 'live' ? (
          <>
            <RatePills down={live.snapshot.down_bps} up={live.snapshot.up_bps} />
            <Throughput history={live.history} />
          </>
        ) : (
          <p className="text-[13px] text-muted-foreground">
            {link === 'down'
              ? 'O gráfico volta quando o painel reconectar.'
              : 'O gráfico aparece quando o servidor responder.'}
          </p>
        )}
      </div>
    </Section>
  )
}
