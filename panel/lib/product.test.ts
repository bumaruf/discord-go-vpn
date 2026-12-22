import { describe, expect, it } from 'vitest'
import { DESCRIPTION, publicMetadata } from './product'

describe('publicMetadata', () => {
  it('previews the page under its own title, out of search engines', () => {
    expect(publicMetadata('Convite para o Shade')).toMatchObject({
      title: 'Convite para o Shade',
      description: DESCRIPTION,
      robots: { index: false },
      openGraph: { title: 'Convite para o Shade', description: DESCRIPTION },
    })
  })
})
