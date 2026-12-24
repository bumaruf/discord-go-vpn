// The Worker's clock is UTC, where a key created in the evening would already show the next day.
const timeZone = 'America/Sao_Paulo'

export const fullDate = new Intl.DateTimeFormat('pt-BR', { dateStyle: 'short', timeZone })

export const dayMonth = new Intl.DateTimeFormat('pt-BR', {
  day: '2-digit',
  month: '2-digit',
  timeZone,
})
