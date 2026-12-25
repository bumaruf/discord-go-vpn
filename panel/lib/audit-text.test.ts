import { describe, expect, it } from 'vitest'
import type { AuditEntry } from './audit'
import { auditNames, auditText, type AuditNames } from './audit-text'

const names: AuditNames = {
  accounts: { a1: 'Iuri' },
  devices: { d1: 'gabi-pc, de Gabi' },
  invites: { i1: 'Teste antigo' },
}

const entry = (over: Partial<AuditEntry>): AuditEntry => ({
  actorId: 'admin',
  action: 'suspendAccount',
  target: 'a1',
  ok: true,
  detail: '',
  ...over,
})

const settings = (over: object = {}) =>
  JSON.stringify({
    room_creation: 'everyone',
    rooms_per_account: 10,
    default_max_members: 50,
    account_max_leases: 2,
    ...over,
  })

describe('auditText', () => {
  it.each([
    ['suspendAccount', 'a1', 'Suspendeu a conta', 'Iuri'],
    ['reactivateAccount', 'a1', 'Reativou a conta', 'Iuri'],
    ['setAccountRole', 'a1', 'Mudou o papel da conta', 'Iuri'],
    ['blockDevice', 'd1', 'Bloqueou o dispositivo', 'gabi-pc, de Gabi'],
    ['unblockDevice', 'd1', 'Desbloqueou o dispositivo', 'gabi-pc, de Gabi'],
    ['createAccessKey', 'Time do CS', 'Criou a chave', 'Time do CS'],
    ['revokeInvite', 'i1', 'Revogou a chave', 'Teste antigo'],
    ['reactivateInvite', 'i1', 'Reativou a chave', 'Teste antigo'],
    ['deleteInvite', 'i1', 'Excluiu a chave', 'Teste antigo'],
    ['deleteRoom', 'Sala teste', 'Apagou a sala', 'Sala teste'],
    ['saveSettings', 'settings', 'Mudou as configurações', ''],
  ] as const)('writes %s of %s', (action, target, words, name) => {
    expect(auditText(entry({ action, target }), names)).toMatchObject({
      action: words,
      target: name,
    })
  })

  it.each([
    ['suspendAccount', 'conta removida'],
    ['blockDevice', 'dispositivo removido'],
    ['deleteInvite', 'chave excluída'],
  ] as const)('says the target of %s is gone', (action, gone) => {
    expect(auditText(entry({ action, target: 'missing' }), names).target).toBe(gone)
  })

  it('still names a deleted key, which only its own entry knows', () => {
    const deleted = entry({ action: 'deleteInvite', target: 'missing', detail: 'deleted Primos' })
    expect(auditText(deleted, names)).toEqual({
      action: 'Excluiu a chave',
      target: 'Primos',
      result: null,
    })
  })

  it.each([
    ['disconnected 0', null],
    ['disconnected 1', 'Caiu 1 conexão'],
    ['disconnected 2', 'Caíram 2 conexões'],
    ['Conta suspensa', null],
    ['', null],
  ])('reads what %j dropped', (detail, result) => {
    expect(auditText(entry({ detail }), names).result).toBe(result)
  })

  it.each([
    ['individual max 1 expires never', '1 pessoa, sem validade'],
    ['individual max none expires never', '1 pessoa, sem validade'],
    ['global max 5 expires 2026-12-31T16:52:00.000Z', '5 pessoas, vence em 31/12/2026'],
    // Still the 30th in São Paulo.
    ['global max 5 expires 2026-12-31T02:00:00.000Z', '5 pessoas, vence em 30/12/2026'],
    ['global max none expires never', 'Sem limite de pessoas, sem validade'],
    ['Chave de acesso criada', null],
  ])('reads the new key in %j', (detail, result) => {
    const created = entry({ action: 'createAccessKey', target: 'Time do CS', detail })
    expect(auditText(created, names).result).toBe(result)
  })

  it.each([
    ['admin', 'Agora: administrador'],
    ['user', 'Agora: usuário'],
    ['Papel alterado', null],
  ])('reads the role in %j', (detail, result) => {
    expect(auditText(entry({ action: 'setAccountRole', detail }), names).result).toBe(result)
  })

  it('tells why an action failed, whatever it was', () => {
    const failed = entry({ action: 'saveSettings', ok: false, detail: 'O banco não respondeu' })
    expect(auditText(failed, names).result).toBe('O banco não respondeu')
    expect(auditText({ ...failed, detail: '' }, names).result).toBeNull()
  })

  it('translates the only failure stored in English', () => {
    const failed = entry({ action: 'deleteInvite', ok: false, detail: 'invite not found' })
    expect(auditText(failed, names).result).toBe('A chave já tinha sido excluída.')
  })

  describe('of the settings', () => {
    const saved = (detail: string) => entry({ action: 'saveSettings', target: 'settings', detail })

    it('lists what was saved without an earlier entry', () => {
      expect(auditText(saved(settings()), names)).toMatchObject({
        target: '',
        result:
          'Quem cria salas: qualquer conta; salas por conta: 10; pessoas por sala: 50; dispositivos por conta: 2',
      })
    })

    it('names the one setting that changed', () => {
      const previous = saved(settings({ rooms_per_account: 20 }))
      expect(auditText(saved(settings()), names, previous)).toMatchObject({
        target: 'Salas por conta',
        result: 'De 20 para 10',
      })
    })

    it('puts each setting beside its change when there are several', () => {
      const previous = saved(settings({ rooms_per_account: 20, room_creation: 'admins' }))
      expect(auditText(saved(settings()), names, previous)).toMatchObject({
        target: 'Quem cria salas, salas por conta',
        result:
          'Quem cria salas: de só administradores para qualquer conta; salas por conta: de 20 para 10',
      })
    })

    it('says when nothing changed', () => {
      expect(auditText(saved(settings()), names, saved(settings()))).toMatchObject({
        target: '',
        result: 'Nada mudou',
      })
    })

    it.each(['Configurações salvas', '{"rooms_per_account":"x"}', 'null'])(
      'ignores %j as either side',
      (detail) => {
        expect(auditText(saved(detail), names, saved(settings())).result).toBeNull()
        expect(auditText(saved(settings()), names, saved(detail)).result).toContain(
          'salas por conta: 10',
        )
      },
    )
  })
})

describe('auditNames', () => {
  it('names accounts, devices with their account, and keys', () => {
    expect(
      auditNames(
        [
          { id: 'a1', nickname: 'Gabi', email: 'gabi@exemplo.com' },
          { id: 'a2', nickname: '', email: 'iuri@exemplo.com' },
        ],
        [
          { id: 'd1', accountId: 'a1', name: 'gabi-pc' },
          { id: 'd2', accountId: 'a2', name: '' },
          { id: 'd3', accountId: 'gone', name: 'pc' },
        ],
        [{ id: 'i1', label: 'Primos' }],
      ),
    ).toEqual({
      accounts: { a1: 'Gabi', a2: 'iuri@exemplo.com' },
      devices: { d1: 'gabi-pc, de Gabi', d2: 'sem nome, de iuri@exemplo.com', d3: 'pc' },
      invites: { i1: 'Primos' },
    })
  })
})
