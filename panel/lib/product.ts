import type { Metadata } from 'next'

// What Shade is, in the words of internal/product/product.go, whose test compares them.
export const TAGLINE = 'Rede privada para a turma jogar, conversar e trocar arquivos.'
export const DESCRIPTION =
  'O Shade junta os amigos em salas que funcionam como uma rede local, manda arquivos direto do seu PC por um link e leva o Discord por um túnel só dele. O resto do PC continua na rede normal.'

/** A page opened from a link someone sent, whose preview a chat app shows. */
export function publicMetadata(title: string): Metadata {
  return {
    title,
    description: DESCRIPTION,
    robots: { index: false },
    openGraph: {
      type: 'website',
      locale: 'pt_BR',
      siteName: 'Shade',
      title,
      description: DESCRIPTION,
      images: { url: 'https://shade.bumaruf.dev/og.png', width: 1200, height: 630 },
    },
  }
}
