// Small client for the Proteus admin API. It logs in with the configured
// account, keeps the access token in memory and logs in again when it expires.

export class ProteusError extends Error {}

const baseUrl = (process.env.PROTEUS_URL ?? "http://localhost:8080").replace(/\/+$/, "")

let token: string | null = null
let tokenExpiresAt = 0

async function errorMessage(res: Response): Promise<string> {
  const text = await res.text()
  try {
    const body = JSON.parse(text)
    if (body?.error) return `${res.status}: ${body.error}`
  } catch {
    /* not JSON */
  }
  return `${res.status}: ${text || res.statusText}`
}

async function login(): Promise<void> {
  const email = process.env.PROTEUS_EMAIL
  const password = process.env.PROTEUS_PASSWORD
  if (!email || !password) {
    throw new ProteusError("PROTEUS_EMAIL and PROTEUS_PASSWORD must be set in the MCP server env")
  }
  const res = await fetch(`${baseUrl}/auth/login`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ email, password }),
  }).catch((e) => {
    throw new ProteusError(`cannot reach Proteus at ${baseUrl}: ${e.message}`)
  })
  if (!res.ok) throw new ProteusError(`login failed, ${await errorMessage(res)}`)
  const body = (await res.json()) as { access_token: string; expires_in: number }
  token = body.access_token
  // Renew a little early so a request never starts with a token about to expire.
  tokenExpiresAt = Date.now() + Math.max(body.expires_in - 30, 5) * 1000
}

export async function api<T>(method: string, path: string, body?: unknown): Promise<T> {
  const send = async () => {
    if (!token || Date.now() >= tokenExpiresAt) await login()
    return fetch(`${baseUrl}/api${path}`, {
      method,
      headers: {
        Authorization: `Bearer ${token}`,
        ...(body === undefined ? {} : { "Content-Type": "application/json" }),
      },
      body: body === undefined ? undefined : JSON.stringify(body),
    }).catch((e) => {
      throw new ProteusError(`cannot reach Proteus at ${baseUrl}: ${e.message}`)
    })
  }
  let res = await send()
  if (res.status === 401) {
    token = null
    res = await send()
  }
  if (!res.ok) throw new ProteusError(await errorMessage(res))
  return res.status === 204 ? (undefined as T) : ((await res.json()) as T)
}

export interface MockResponse {
  status: number
  headers: Record<string, string>
  body: string
}

/** Calls a mock endpoint (no auth needed). */
export async function callMock(
  projectId: string,
  method: string,
  path: string,
  headers: Record<string, string> = {},
  body?: string,
): Promise<MockResponse> {
  const url = `${baseUrl}/mock/${encodeURIComponent(projectId)}/${path.replace(/^\/+/, "")}`
  const res = await fetch(url, { method, headers, body: body || undefined }).catch((e) => {
    throw new ProteusError(`cannot reach Proteus at ${baseUrl}: ${e.message}`)
  })
  return { status: res.status, headers: Object.fromEntries(res.headers), body: await res.text() }
}

export const serverUrl = baseUrl
export const mockBaseUrl = (projectId: string) => `${baseUrl}/mock/${projectId}`
