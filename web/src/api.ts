export type Settings = {
  baseUrl: string
  principal: string
  token: string
}

const KEY = 'quewe:web:settings'

export function loadSettings(): Settings {
  try {
    const raw = localStorage.getItem(KEY)
    if (raw) {
      const v = JSON.parse(raw)
      return {
        baseUrl: v.baseUrl || '',
        principal: v.principal || 'owner-1',
        token: v.token || '',
      }
    }
  } catch {}
  return { baseUrl: '', principal: 'owner-1', token: '' }
}

export function saveSettings(s: Settings) {
  localStorage.setItem(KEY, JSON.stringify(s))
}

async function request<T>(settings: Settings, method: string, path: string, body?: any): Promise<T> {
  const headers: Record<string, string> = {}
  if (settings.principal) headers['X-Debug-Principal-Id'] = settings.principal
  if (settings.token) headers['Authorization'] = `Bearer ${settings.token}`
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  const base = settings.baseUrl.replace(/\/$/, '')
  const res = await fetch(base + path, {
    method,
    headers,
    body: body !== undefined ? JSON.stringify(body) : undefined,
  })
  const text = await res.text()
  let data: any = null
  try { data = text ? JSON.parse(text) : null } catch { data = text }
  if (!res.ok) {
    const msg = data?.error?.message || data?.error?.code || (typeof data === 'string' && data) || res.statusText
    throw new Error(msg || `HTTP ${res.status}`)
  }
  return data as T
}

export const api = {
  listWorkers: (s: Settings) => request<any>(s, 'GET', '/api/v1/workers'),
  listTasks: (s: Settings) => request<any>(s, 'GET', '/api/v1/tasks?limit=200'),
  listExecutions: (s: Settings) => request<any>(s, 'GET', '/api/v1/executions'),
  listCapabilities: (s: Settings) => request<any>(s, 'GET', '/api/v1/capabilities'),
  createTask: (s: Settings, body: any) => request<any>(s, 'POST', '/api/v1/tasks', body),
  setTaskEnabled: (s: Settings, id: string, enabled: boolean) => request<any>(s, 'PATCH', `/api/v1/tasks/${encodeURIComponent(id)}`, { enabled }),
  deleteTask: (s: Settings, id: string) => request<any>(s, 'DELETE', `/api/v1/tasks/${encodeURIComponent(id)}`),
  updateTask: (s: Settings, id: string, body: any) => request<any>(s, 'PUT', `/api/v1/tasks/${encodeURIComponent(id)}`, body),
  createCapability: (s: Settings, body: any) => request<any>(s, 'POST', '/api/v1/capabilities', body),
  updateCapability: (s: Settings, name: string, body: any) => request<any>(s, 'PUT', `/api/v1/capabilities/${encodeURIComponent(name)}`, body),
  deleteCapability: (s: Settings, name: string) => request<any>(s, 'DELETE', `/api/v1/capabilities/${encodeURIComponent(name)}`),
}
