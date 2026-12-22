import { Suspense } from 'react'
import { PageHeader } from '@/components/ui/page-header'
import { Skeleton } from '@/components/ui/skeleton'
import { readOverview } from '@/lib/overview'
import { ROUTES } from '../routes'
import { cutoffView } from './cutoff'
import { V1Area } from './v1-area'

export default async function V1Layout({ children }: { children: React.ReactNode }) {
  const overview = await readOverview()

  return (
    <>
      <PageHeader
        title={ROUTES.v1.title}
        description="Quem ainda entra pelo app antigo, com um token e sem uma conta."
      />
      <Suspense fallback={<Skeleton className="h-36 rounded-xl" />}>
        <V1Area cutoff={cutoffView(overview?.legacy_cutoff, new Date())}>{children}</V1Area>
      </Suspense>
    </>
  )
}
