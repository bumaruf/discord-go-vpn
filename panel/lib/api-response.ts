import { NextResponse } from 'next/server'

const NO_STORE = { 'Cache-Control': 'no-store' }

export function errorResponse(error: string, status: number): NextResponse {
  return NextResponse.json({ error }, { status })
}

export function ticketResponse(ticket: string, url: string): NextResponse {
  return NextResponse.json({ ticket, url }, { headers: NO_STORE })
}
