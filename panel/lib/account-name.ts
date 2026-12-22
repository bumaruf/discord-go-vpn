/** What the panel calls an account: its nickname, or its email until the person chooses one. */
export function accountName(account: { nickname: string; email: string }): string {
  return account.nickname || account.email
}
