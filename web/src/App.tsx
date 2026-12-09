import { useEffect, useMemo, useState } from 'react'
import { api, loadSettings, saveSettings, type Settings } from './api'

type Tab = 'workers' | 'tasks' | 'capabilities' | 'executions'
type Theme = 'dark' | 'light'

const THEME_KEY = 'quewe:web:theme'

function getInitialTheme(): Theme {
  try {
    const v = localStorage.getItem(THEME_KEY)
    if (v === 'light' || v === 'dark') return v
  } catch {}
  return 'dark'
}

function fmtTime(v?: string | null) {
  if (!v) return '-'
  const d = new Date(v)
  if (isNaN(d.getTime())) return String(v).slice(0, 19)
  return d.toLocaleString()
}

function shortId(v?: string | null, n = 12) {
  if (!v) return '-'
  return v.length > n ? v.slice(0, n - 1) + '…' : v
}

function heartbeatAgeSec(v?: string | null): number | null {
  if (!v) return null
  const t = new Date(v).getTime()
  if (isNaN(t)) return null
  return Math.max(0, Math.floor((Date.now() - t) / 1000))
}

function isWorkerOnline(v?: string | null, thresholdSec = 90): boolean {
  const age = heartbeatAgeSec(v)
  if (age == null) return false
  return age <= thresholdSec
}

function fmtAge(v?: string | null): string {
  const age = heartbeatAgeSec(v)
  if (age == null) return '-'
  if (age < 60) return `${age}s`
  const m = Math.floor(age / 60)
  if (m < 60) return `${m}m`
  const h = Math.floor(m / 60)
  if (h < 48) return `${h}h`
  const d = Math.floor(h / 24)
  return `${d}d`
}

function Badge({ text, tone = 'gray' }: { text: string; tone?: 'gray' | 'green' | 'red' | 'amber' | 'blue' | 'violet' }) {
  const cls: Record<string, string> = {
    gray: 'bg-slate-100 text-slate-700 ring-slate-200 dark:bg-slate-800 dark:text-slate-300 dark:ring-slate-700',
    green: 'bg-emerald-50 text-emerald-700 ring-emerald-200 dark:bg-emerald-950/50 dark:text-emerald-300 dark:ring-emerald-800',
    red: 'bg-rose-50 text-rose-700 ring-rose-200 dark:bg-rose-950/50 dark:text-rose-300 dark:ring-rose-800',
    amber: 'bg-amber-50 text-amber-700 ring-amber-200 dark:bg-amber-950/50 dark:text-amber-300 dark:ring-amber-800',
    blue: 'bg-sky-50 text-sky-700 ring-sky-200 dark:bg-sky-950/50 dark:text-sky-300 dark:ring-sky-800',
    violet: 'bg-violet-50 text-violet-700 ring-violet-200 dark:bg-violet-950/50 dark:text-violet-300 dark:ring-violet-800',
  }
  return <span className={`inline-flex items-center rounded-full px-2 py-0.5 text-xs font-medium ring-1 ring-inset ${cls[tone]}`}>{text}</span>
}

function statusTone(s?: string): 'gray' | 'green' | 'red' | 'amber' | 'blue' | 'violet' {
  const v = (s || '').toLowerCase()
  if (['active', 'completed', 'success', 'enabled', 'true', 'online'].includes(v)) return 'green'
  if (['failed', 'dead_letter', 'offline', 'disabled', 'false'].includes(v)) return 'red'
  if (['running', 'queued', 'retrying', 'pending'].includes(v)) return 'amber'
  if (['draining', 'cancelled', 'cancel_requested'].includes(v)) return 'violet'
  return 'gray'
}

function Modal({ title, onClose, children, wide = false }: { title: string; onClose: () => void; children: any; wide?: boolean }) {
  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-sm dark:bg-black/60" onClick={onClose}>
      <div className={`w-full ${wide ? 'max-w-5xl' : 'max-w-2xl'} rounded-2xl bg-white shadow-xl ring-1 ring-slate-200 dark:bg-slate-900 dark:ring-slate-700`} onClick={(e) => e.stopPropagation()}>
        <div className="flex items-center justify-between border-b border-slate-200 px-5 py-4 dark:border-slate-700">
          <h3 className="text-base font-semibold text-slate-900 dark:text-slate-100">{title}</h3>
          <button className="rounded-lg px-2 py-1 text-slate-500 hover:bg-slate-100 dark:text-slate-400 dark:hover:bg-slate-800" onClick={onClose}>✕</button>
        </div>
        <div className="max-h-[80vh] overflow-auto p-5">{children}</div>
      </div>
    </div>
  )
}

function InfoRow({ label, value }: { label: string; value: any }) {
  return (
    <div className="grid grid-cols-3 gap-3 border-b border-slate-100 py-2 text-sm last:border-0 dark:border-slate-800">
      <div className="font-medium text-slate-500 dark:text-slate-400">{label}</div>
      <div className="col-span-2 break-all text-slate-900 dark:text-slate-100">{value ?? '-'}</div>
    </div>
  )
}

function Section({ title, children }: { title: string; children: any }) {
  return (
    <div className="rounded-xl border border-slate-200 bg-slate-50/70 p-4 dark:border-slate-700 dark:bg-slate-800/40">
      <h4 className="mb-3 text-sm font-semibold text-slate-800 dark:text-slate-200">{title}</h4>
      <div className="space-y-0">{children}</div>
    </div>
  )
}

export default function App() {
  const [theme, setTheme] = useState<Theme>(getInitialTheme)
  const [settings, setSettings] = useState<Settings>(loadSettings())
  const [tab, setTab] = useState<Tab>('workers')
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [workers, setWorkers] = useState<any[]>([])
  const [tasks, setTasks] = useState<any[]>([])
  const [caps, setCaps] = useState<any[]>([])
  const [execs, setExecs] = useState<any[]>([])

  const [showSettings, setShowSettings] = useState(false)
  const [taskStatusFilter, setTaskStatusFilter] = useState<'all'|'enabled'|'disabled'>('all')
  const [taskScheduleFilter, setTaskScheduleFilter] = useState<'all'|'once'|'cron'|'manual'|'other'>('all')
  const [taskCapabilityFilter, setTaskCapabilityFilter] = useState<string>('all')
  const [execStatusFilter, setExecStatusFilter] = useState<string>('all')
  const [execWorkerFilter, setExecWorkerFilter] = useState<string>('all')
  const [execTaskFilter, setExecTaskFilter] = useState<string>('all')
  const [execOutcomeFilter, setExecOutcomeFilter] = useState<'all'|'error'|'ok'|'pending'>('all')
  const [execTypeFilter, setExecTypeFilter] = useState<string>('all')

  const [workersQuery, setWorkersQuery] = useState('')
  const [tasksQuery, setTasksQuery] = useState('')
  const [capsQuery, setCapsQuery] = useState('')
  const [execsQuery, setExecsQuery] = useState('')

  const [taskForm, setTaskForm] = useState<boolean>(false)
  const [editTaskId, setEditTaskId] = useState<string>('')
  const [editTaskForm, setEditTaskForm] = useState<boolean>(false)
  const [editName, setEditName] = useState<string>('')
  const [editPayload, setEditPayload] = useState<string>('')
  const [editEnabled, setEditEnabled] = useState<boolean>(true)
  const [capForm, setCapForm] = useState<boolean>(false)
  const [viewWorker, setViewWorker] = useState<any | null>(null)
  const [viewTask, setViewTask] = useState<any | null>(null)
  const [viewCap, setViewCap] = useState<any | null>(null)
  const [viewExec, setViewExec] = useState<any | null>(null)
  const [taskLogs, setTaskLogs] = useState<any | null>(null)

  const tabs: { id: Tab; label: string }[] = [
    { id: 'workers', label: 'Workers' },
    { id: 'tasks', label: 'Tasks' },
    { id: 'capabilities', label: 'Capabilities' },
    { id: 'executions', label: 'Executions' },
  ]

  async function refresh(silent = false) {
    if (!silent) setLoading(true)
    setError(null)
    try {
      const [w, t, c, e] = await Promise.allSettled([
        api.listWorkers(settings),
        api.listTasks(settings),
        api.listCapabilities(settings),
        api.listExecutions(settings),
      ])
      if (w.status === 'fulfilled') setWorkers(w.value?.workers || [])
      if (t.status === 'fulfilled') setTasks(t.value?.items || t.value?.tasks || [])
      if (c.status === 'fulfilled') setCaps(c.value?.capabilities || [])
      else if (c.status === 'rejected') setCaps([])
      if (e.status === 'fulfilled') setExecs(e.value?.items || e.value?.executions || [])
      const firstErr = [w, t, e].find((r) => r.status === 'rejected') as PromiseRejectedResult | undefined
      if (firstErr) setError((firstErr.reason as any)?.message || 'Falha ao carregar dados')
    } finally {
      if (!silent) setLoading(false)
    }
  }

  useEffect(() => {
    const root = document.documentElement
    root.classList.toggle('dark', theme === 'dark')
    try { localStorage.setItem(THEME_KEY, theme) } catch {}
  }, [theme])

  useEffect(() => { refresh() }, [])
  useEffect(() => {
    if (!editTaskId) return
    const task = fTasks.find((t: any) => t.id === editTaskId)
    if (task) {
      setEditName(task.name || '')
      setEditPayload(task.payload ? (typeof task.payload === 'string' ? task.payload : JSON.stringify(task.payload)) : '')
      setEditEnabled(task.enabled ?? true)
    }
  }, [editTaskId])
  useEffect(() => {
    const id = setInterval(() => refresh(true), 5000)
    return () => clearInterval(id)
  }, [settings.baseUrl, settings.principal, settings.token])

  function applySettings(next: Settings) {
    setSettings(next); saveSettings(next); setShowSettings(false); setNotice('Configurações salvas'); setTimeout(() => refresh(), 0)
  }

  function toast(msg: string, isErr = false) {
    if (isErr) { setError(msg); setTimeout(() => setError(null), 5000) }
    else { setNotice(msg); setTimeout(() => setNotice(null), 3500) }
  }

  const execStatuses = useMemo(() => Array.from(new Set(execs.map((e) => String(e.status || '')).filter(Boolean))).sort(), [execs])
  const taskCapabilities = useMemo(() => Array.from(new Set(tasks.map((t) => String(t.target?.capability || '')).filter(Boolean))).sort(), [tasks])
  const execWorkers = useMemo(() => Array.from(new Set(execs.map((e) => String(e.worker_id || '')).filter(Boolean))).sort(), [execs])
  const execTaskIds = useMemo(() => Array.from(new Set(execs.map((e) => String(e.task_id || '')).filter(Boolean))).sort(), [execs])
  const taskById = useMemo(() => {
    const m: Record<string, any> = {}
    for (const t of tasks) { if (t?.id) m[String(t.id)] = t }
    return m
  }, [tasks])
  const taskNameById = useMemo(() => {
    const m: Record<string, string> = {}
    for (const t of tasks) { if (t?.id) m[String(t.id)] = String(t.name || t.id) }
    return m
  }, [tasks])
  const execTypes = useMemo(() => Array.from(new Set(execs.map((e) => {
    const t = taskById[String(e.task_id || '')]
    return String(t?.type || t?.target?.capability || '')
  }).filter(Boolean))).sort(), [execs, taskById])
  const onlineCapabilities = useMemo(() => {
    const set = new Set<string>()
    for (const w of workers) {
      if (!isWorkerOnline(w.last_heartbeat_at)) continue
      for (const c of (w.capabilities || [])) set.add(String(c))
    }
    return set
  }, [workers])

  function matchQ(x: any, q: string) { return !q || JSON.stringify(x).toLowerCase().includes(q) }

  const qw = workersQuery.toLowerCase().trim()
  const qt = tasksQuery.toLowerCase().trim()
  const qc = capsQuery.toLowerCase().trim()
  const qe = execsQuery.toLowerCase().trim()

  const fWorkers = useMemo(() => workers.filter((x) => matchQ(x, qw)), [workers, qw])
  const fTasks = useMemo(() => tasks.filter((x) => {
    if (!matchQ(x, qt)) return false
    if (taskStatusFilter === 'enabled' && !x.enabled) return false
    if (taskStatusFilter === 'disabled' && x.enabled) return false
    const st = String(x.schedule?.type || '')
    if (taskScheduleFilter !== 'all') {
      if (taskScheduleFilter === 'other') { if (['once','cron','manual'].includes(st)) return false }
      else if (st !== taskScheduleFilter) return false
    }
    const cap = String(x.target?.capability || '')
    if (taskCapabilityFilter !== 'all' && cap !== taskCapabilityFilter) return false
    return true
  }), [tasks, qt, taskStatusFilter, taskScheduleFilter, taskCapabilityFilter])
  const fCaps = useMemo(() => caps.filter((x) => matchQ(x, qc)), [caps, qc])
  const fExecs = useMemo(() => {
    const execTime = (x: any) => String(x.updated_at || x.finished_at || x.started_at || x.created_at || x.scheduled_for || '')
    return execs
      .filter((x) => {
        if (!matchQ(x, qe)) return false
        if (execStatusFilter !== 'all' && String(x.status || '') !== execStatusFilter) return false
        if (execWorkerFilter !== 'all' && String(x.worker_id || '') !== execWorkerFilter) return false
        if (execTaskFilter !== 'all' && String(x.task_id || '') !== execTaskFilter) return false
        if (execTypeFilter !== 'all') {
          const t = taskById[String(x.task_id || '')]
          const et = String(t?.type || t?.target?.capability || '')
          if (et !== execTypeFilter) return false
        }
        if (execOutcomeFilter !== 'all') {
          const hasErr = !!(x.error_message || x.error_code)
          const done = ['completed', 'failed', 'dead_letter', 'cancelled', 'success'].includes(String(x.status || '').toLowerCase())
          if (execOutcomeFilter === 'error' && !hasErr) return false
          if (execOutcomeFilter === 'ok' && (hasErr || !done || String(x.status || '').toLowerCase() === 'failed' || String(x.status || '').toLowerCase() === 'dead_letter')) return false
          if (execOutcomeFilter === 'pending' && done) return false
        }
        return true
      })
      .sort((a, b) => execTime(b).localeCompare(execTime(a)))
  }, [execs, qe, execStatusFilter, execWorkerFilter, execTaskFilter, execOutcomeFilter, execTypeFilter, taskById])

  async function submitTask(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const fd = new FormData(e.currentTarget)
    const name = String(fd.get('name') || '').trim()
    const type = String(fd.get('type') || '').trim()
    const capability = String(fd.get('capability') || '').trim()
    const runAtRaw = String(fd.get('run_at') || '').trim()
    const payloadRaw = String(fd.get('payload') || '').trim()
    let run_at = runAtRaw
    if (!run_at) run_at = new Date(Date.now() + 60000).toISOString()
    const body: any = {
      name, type,
      target: { capability },
      execution_policy: { timeout_seconds: 300, max_retries: 0, priority: 5 },
      schedule: { type: 'once', run_at },
    }
    if (payloadRaw) {
      try { body.payload = JSON.parse(payloadRaw) } catch { toast('Payload deve ser JSON válido', true); return }
    }
    try {
      await api.createTask(settings, body)
      setTaskForm(false); toast(`Task criada: ${name}`); refresh(true)
    } catch (err: any) { toast(err.message, true) }
  }

  async function submitEditTask(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const fd = new FormData(e.currentTarget)
    const name = String(fd.get('name') || '').trim()
    const payloadRaw = String(fd.get('payload') || '').trim()
    const enabled = fd.get('enabled') === 'on'
    const body: any = {}
    if (name) body.name = name
    if (payloadRaw) { try { body.payload = JSON.parse(payloadRaw) } catch { toast('Payload inválido', true); return } }
    if (enabled !== undefined) body.enabled = enabled
    try {
      await api.updateTask(settings, editTaskId, body)
      toast(`Task atualizada: ${name || editTaskId}`)
      setEditTaskForm(false)
      refresh(true)
    } catch (err: any) { toast(err.message, true) }
  }

  async function runTask(t: any) {
    const name = t.name || 'task'
    const type = t.type || 'system.command'
    const capability = t.target?.capability || 'system.command'
    const run_at = new Date(Date.now() + 5000).toISOString()
    try {
      await api.createTask(settings, { name: name + '-run', type, target: { capability }, execution_policy: { timeout_seconds: 300, max_retries: 0, priority: 5 }, schedule: { type: 'once', run_at } })
      toast(`Disparo solicitado: ${name}`)
      setTimeout(() => refresh(true), 1000)
    } catch (err: any) { toast(err.message, true) }
  }

  async function toggleTaskEnabled(t: any) {
    const next = !t.enabled
    try {
      await api.setTaskEnabled(settings, t.id, next)
      toast(next ? `Task retomada: ${t.name}` : `Task pausada: ${t.name}`)
      setViewTask((v: any) => v && v.id === t.id ? { ...v, enabled: next } : v)
      refresh(true)
    } catch (err: any) { toast(err.message, true) }
  }

  async function deleteTask(t: any) {
    if (!confirm(`Excluir task "${t.name}"?`)) return
    try {
      await api.deleteTask(settings, t.id)
      toast(`Task excluída: ${t.name}`)
      setViewTask((v: any) => v && v.id === t.id ? null : v)
      refresh(true)
    } catch (err: any) { toast(err.message, true) }
  }

  async function submitCap(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const fd = new FormData(e.currentTarget)
    const body: any = { name: String(fd.get('name') || '').trim(), executor_type: 'template' }
    const desc = String(fd.get('description') || '').trim(); if (desc) body.description = desc
    const handler = String(fd.get('handler') || '').trim(); if (handler) body.handler = handler
    const category = String(fd.get('category') || '').trim(); if (category) body.category = category
    try {
      await api.createCapability(settings, body)
      setCapForm(false); toast(`Capability criada: ${body.name}`); refresh(true)
    } catch (err: any) { toast(err.message, true) }
  }

  async function saveCapEdit(c: any, form: HTMLFormElement) {
    const fd = new FormData(form)
    const body: any = {}
    const desc = String(fd.get('description') || '').trim(); body.description = desc
    const handler = String(fd.get('handler') || '').trim(); if (handler) body.handler = handler
    const category = String(fd.get('category') || '').trim(); body.category = category
    body.enabled = String(fd.get('enabled') || 'true') === 'true'
    try {
      await api.updateCapability(settings, c.name, body)
      toast(`Capability atualizada: ${c.name}`)
      setViewCap((v: any) => v && v.name === c.name ? { ...v, ...body } : v)
      refresh(true)
    } catch (err: any) { toast(err.message, true) }
  }

  async function deleteCap(c: any) {
    if (c.builtin) { toast('Capability builtin não pode ser removida', true); return }
    if (!confirm(`Remover capability "${c.name}"?`)) return
    try {
      await api.deleteCapability(settings, c.name)
      toast(`Capability removida: ${c.name}`)
      setViewCap((v: any) => v && v.name === c.name ? null : v)
      refresh(true)
    } catch (err: any) { toast(err.message, true) }
  }

  const Stat = ({ label, value }: { label: string; value: number }) => (
    <div className="rounded-2xl border border-slate-200 bg-white px-4 py-3 shadow-sm dark:border-slate-800 dark:bg-slate-900/80">
      <div className="text-xs font-medium text-slate-500 dark:text-slate-400">{label}</div>
      <div className="mt-1 text-2xl font-semibold text-slate-900 dark:text-slate-100">{value}</div>
    </div>
  )

  const SearchBar = ({ value, onChange, placeholder }: { value: string; onChange: (v: string) => void; placeholder: string }) => (
    <div className="flex items-center gap-2">
      <input value={value} onChange={(e) => onChange(e.target.value)} placeholder={placeholder} className="w-full max-w-xs rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm text-slate-900 outline-none placeholder:text-slate-400 focus:border-slate-400 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-100 dark:placeholder:text-slate-500 dark:focus:border-slate-500" />
      <button type="button" onClick={() => {}} className="inline-flex h-9 w-9 items-center justify-center rounded-xl border border-slate-200 bg-white text-slate-600 hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300 dark:hover:bg-slate-800" title="Pesquisar" aria-label="Pesquisar">🔎</button>
      {value && <button type="button" onClick={() => onChange('')} className="text-xs text-slate-500 hover:text-slate-700 dark:text-slate-400">limpar</button>}
    </div>
  )

  function taskHealth(t: any) {
    const capName = String(t.target?.capability || '')
    const hasOnlineWorker = capName ? onlineCapabilities.has(capName) : false
    if (!t.enabled) return { icon: '⏸️', label: 'Desabilitada', cls: 'text-slate-400' }
    if (!capName) return { icon: '⚪', label: 'Sem capability alvo', cls: 'text-slate-400' }
    if (hasOnlineWorker) return { icon: '🟢', label: 'Saudável: habilitada e há worker online', cls: 'text-emerald-500' }
    return { icon: '⚠️', label: `Atenção: habilitada mas sem worker online para "${capName}"`, cls: 'text-amber-500' }
  }

  return (
    <div className="min-h-screen bg-gradient-to-b from-slate-50 via-slate-50 to-slate-100 text-slate-900 dark:from-slate-950 dark:via-slate-950 dark:to-slate-900 dark:text-slate-100">
      <header className="sticky top-0 z-40 border-b border-slate-200/80 bg-white/80 backdrop-blur dark:border-slate-800/80 dark:bg-slate-950/80">
        <div className="mx-auto flex max-w-7xl items-center justify-between gap-4 px-4 py-3">
          <div className="flex items-center gap-3">
            <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-slate-900 text-sm font-bold text-white shadow-sm dark:bg-sky-500 dark:text-slate-950">Q</div>
            <div>
              <div className="text-sm font-semibold leading-tight">quewe</div>
              <div className="text-xs text-slate-500 dark:text-slate-400">Painel de orquestração</div>
            </div>
          </div>
          <div className="flex items-center gap-2">
            <button onClick={() => setTheme(theme === 'dark' ? 'light' : 'dark')} className="rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-200 dark:hover:bg-slate-800" title="Alternar tema">{theme === 'dark' ? '☀️' : '🌙'}</button>
            <button onClick={() => refresh()} className="rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-200 dark:hover:bg-slate-800">Atualizar</button>
            <a href={`${(settings.baseUrl || '').replace(/\/$/, '')}/docs`} target="_blank" rel="noreferrer" className="rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-200 dark:hover:bg-slate-800" title="Documentação da API (OpenAPI/Swagger)">API Docs</a>
            <button onClick={() => setShowSettings(true)} className="rounded-xl bg-slate-900 px-3 py-2 text-sm font-medium text-white hover:bg-slate-800 dark:bg-sky-600 dark:hover:bg-sky-500">Config</button>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-7xl px-4 py-6">
        <div className="mb-5 grid grid-cols-2 gap-3 md:grid-cols-4">
          <Stat label="Workers" value={workers.length} />
          <Stat label="Tasks" value={tasks.length} />
          <Stat label="Capabilities" value={caps.length} />
          <Stat label="Executions" value={execs.length} />
        </div>

        {(error || notice) && (
          <div className={`mb-4 rounded-xl border px-4 py-3 text-sm ${error ? 'border-rose-200 bg-rose-50 text-rose-700 dark:border-rose-800 dark:bg-rose-950/40 dark:text-rose-300' : 'border-emerald-200 bg-emerald-50 text-emerald-700 dark:border-emerald-800 dark:bg-emerald-950/40 dark:text-emerald-300'}`}>
            {error || notice}
          </div>
        )}

        <div className="mb-4 flex flex-wrap items-center gap-2">
          <div className="flex gap-1 rounded-xl border border-slate-200 bg-white p-1 shadow-sm dark:border-slate-800 dark:bg-slate-900">
            {tabs.map((t) => (
              <button key={t.id} onClick={() => setTab(t.id)} className={`rounded-lg px-3.5 py-1.5 text-sm font-medium transition ${tab === t.id ? 'bg-slate-900 text-white shadow-sm dark:bg-sky-600' : 'text-slate-600 hover:bg-slate-100 hover:text-slate-900 dark:text-slate-400 dark:hover:bg-slate-800 dark:hover:text-slate-100'}`}>{t.label}</button>
            ))}
          </div>
          <div className="text-xs text-slate-500 dark:text-slate-400">{loading ? 'carregando…' : 'auto-refresh 5s · clique na linha para abrir'}</div>
        </div>

        {/* Per-tab toolbar: search + filters */}
        <div className="mb-3 flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-200 bg-white p-3 shadow-sm dark:border-slate-800 dark:bg-slate-900/70">
          {tab === 'workers' && <SearchBar value={workersQuery} onChange={setWorkersQuery} placeholder="Pesquisar workers..." />}
          {tab === 'tasks' && (
            <div className="flex flex-wrap items-center gap-2">
              <SearchBar value={tasksQuery} onChange={setTasksQuery} placeholder="Pesquisar tasks..." />
              <select value={taskStatusFilter} onChange={(e) => setTaskStatusFilter(e.target.value as any)} className="rounded-xl border border-slate-200 bg-white px-3 py-2 text-xs font-medium text-slate-700 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300">
                <option value="all">Status: todos</option><option value="enabled">Ativas</option><option value="disabled">Pausadas</option>
              </select>
              <select value={taskScheduleFilter} onChange={(e) => setTaskScheduleFilter(e.target.value as any)} className="rounded-xl border border-slate-200 bg-white px-3 py-2 text-xs font-medium text-slate-700 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300">
                <option value="all">Agendamento: todos</option><option value="once">Once</option><option value="cron">Cron</option><option value="manual">Manual</option><option value="other">Outro</option>
              </select>
              <select value={taskCapabilityFilter} onChange={(e) => setTaskCapabilityFilter(e.target.value)} className="rounded-xl border border-slate-200 bg-white px-3 py-2 text-xs font-medium text-slate-700 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300">
                <option value="all">Capability: todas</option>
                {taskCapabilities.map((c) => <option key={c} value={c}>{c}</option>)}
              </select>
            </div>
          )}
          {tab === 'capabilities' && <SearchBar value={capsQuery} onChange={setCapsQuery} placeholder="Pesquisar capabilities..." />}
          {tab === 'executions' && (
            <div className="flex flex-wrap items-center gap-2">
              <SearchBar value={execsQuery} onChange={setExecsQuery} placeholder="Pesquisar execuções..." />
              <select value={execStatusFilter} onChange={(e) => setExecStatusFilter(e.target.value)} className="rounded-xl border border-slate-200 bg-white px-3 py-2 text-xs font-medium text-slate-700 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300">
                <option value="all">Status: todos</option>{execStatuses.map((s) => <option key={s} value={s}>{s}</option>)}
              </select>
              <select value={execTypeFilter} onChange={(e) => setExecTypeFilter(e.target.value)} className="rounded-xl border border-slate-200 bg-white px-3 py-2 text-xs font-medium text-slate-700 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300">
                <option value="all">Tipo: todos</option>{execTypes.map((t) => <option key={t} value={t}>{t}</option>)}
              </select>
              <select value={execWorkerFilter} onChange={(e) => setExecWorkerFilter(e.target.value)} className="max-w-[200px] rounded-xl border border-slate-200 bg-white px-3 py-2 text-xs font-medium text-slate-700 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300">
                <option value="all">Worker: todos</option>{execWorkers.map((w) => <option key={w} value={w}>{shortId(w, 16)}</option>)}
              </select>
              <select value={execTaskFilter} onChange={(e) => setExecTaskFilter(e.target.value)} className="max-w-[200px] rounded-xl border border-slate-200 bg-white px-3 py-2 text-xs font-medium text-slate-700 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300">
                <option value="all">Task: todas</option>{execTaskIds.map((id) => <option key={id} value={id}>{taskNameById[id] || shortId(id, 16)}</option>)}
              </select>
              <select value={execOutcomeFilter} onChange={(e) => setExecOutcomeFilter(e.target.value as any)} className="rounded-xl border border-slate-200 bg-white px-3 py-2 text-xs font-medium text-slate-700 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300">
                <option value="all">Resultado: todos</option><option value="ok">OK</option><option value="error">Com erro</option><option value="pending">Pendente</option>
              </select>
            </div>
          )}
          <div className="flex items-center gap-2">
            {tab === 'tasks' && <button onClick={() => setTaskForm(true)} className="rounded-xl bg-sky-600 px-3 py-2 text-sm font-medium text-white hover:bg-sky-700">+ Nova task</button>}
            {tab === 'capabilities' && <button onClick={() => setCapForm(true)} className="rounded-xl bg-sky-600 px-3 py-2 text-sm font-medium text-white hover:bg-sky-700">+ Nova capability</button>}
          </div>
        </div>

        <div className="overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-sm dark:border-slate-800 dark:bg-slate-900/70">
          {tab === 'workers' && (
            <Table
              cols={['Conectividade', 'ID', 'Host', 'Versão', 'Capabilities', 'Último heartbeat']}
              onRowClick={(i) => setViewWorker(fWorkers[i])}
              rows={fWorkers.map((w) => {
                const online = isWorkerOnline(w.last_heartbeat_at)
                return [
                  <div className="space-y-1"><Badge text={online ? 'online' : 'offline'} tone={online ? 'green' : 'red'} /><div className="text-[11px] text-slate-500 dark:text-slate-400">há {fmtAge(w.last_heartbeat_at)}</div></div>,
                  <span className="font-mono text-xs text-slate-700 dark:text-slate-300">{shortId(w.worker_id, 16)}</span>,
                  <span className="text-slate-900 dark:text-slate-100">{w.hostname || '-'}</span>,
                  <span className="text-xs text-slate-600 dark:text-slate-400">{w.version || '-'}</span>,
                  <div className="flex max-w-md flex-wrap gap-1">{(w.capabilities || []).length ? (w.capabilities || []).map((c: string) => <Badge key={c} text={c} tone="blue" />) : <span className="text-xs text-slate-400">-</span>}</div>,
                  <span className="text-xs text-slate-500 dark:text-slate-400">{fmtTime(w.last_heartbeat_at)}</span>,
                ]
              })}
              empty="Nenhum worker encontrado"
            />
          )}

          {tab === 'tasks' && (
            <Table
              cols={['Saúde', 'Nome', 'Tipo', 'Agendamento', 'Política de execução', 'Próx. run', 'Ações']}
              onRowClick={(i) => setViewTask(fTasks[i])}
              rows={fTasks.map((t) => {
                const sch = t.schedule || {}
                const pol = t.execution_policy || {}
                const st = String(sch.type || '').toLowerCase()
                const scheduleLabel = st === 'cron' ? 'Agendada (cron)' : st === 'once' ? 'Execução única' : st === 'manual' ? 'Manual' : st ? st : 'Não definido'
                const scheduleTone = st === 'cron' ? 'violet' : st === 'once' ? 'amber' : st === 'manual' ? 'blue' : 'gray'
                const health = taskHealth(t)
                return [
                  <div className="flex items-center justify-center" title={health.label}><span className={`text-lg leading-none ${health.cls}`}>{health.icon}</span></div>,
                  <div className="min-w-[160px]">
                    <div className="flex items-center gap-2"><span className="font-medium text-slate-900 dark:text-slate-100">{t.name}</span><Badge text={t.enabled ? 'ativa' : 'pausada'} tone={t.enabled ? 'green' : 'gray'} /></div>
                    <div className="mt-0.5 font-mono text-[11px] text-slate-500 dark:text-slate-400">{shortId(t.id)}</div>
                  </div>,
                  <div className="space-y-1"><Badge text={t.type || '-'} tone="blue" /><div className="text-[11px] text-slate-500 dark:text-slate-400">{t.target?.worker_id ? `worker ${shortId(t.target.worker_id)}` : 'automático'}</div></div>,
                  <div className="space-y-1 text-xs"><Badge text={scheduleLabel} tone={scheduleTone as any} />{st === 'cron' && <div className="font-mono text-slate-600 dark:text-slate-400">{sch.expression || '-'}</div>}</div>,
                  <div className="text-xs text-slate-600 dark:text-slate-400 space-y-0.5"><div>timeout {pol.timeout_seconds ?? '-'}s</div><div>retries {pol.max_retries ?? 0}</div><div>prioridade {pol.priority ?? '-'}</div></div>,
                  <div className="text-xs text-slate-500 dark:text-slate-400">{fmtTime(sch.next_run_at || sch.run_at)}</div>,
                  <div className="flex flex-wrap items-center gap-1.5" onClick={(e) => e.stopPropagation()}>
                    <button onClick={() => toggleTaskEnabled(t)} title={t.enabled ? 'Pausar' : 'Retomar'} className={`inline-flex h-8 w-8 items-center justify-center rounded-lg border text-sm ${t.enabled ? 'border-amber-200 bg-amber-50 text-amber-700 hover:bg-amber-100 dark:border-amber-800 dark:bg-amber-950/40 dark:text-amber-300' : 'border-emerald-200 bg-emerald-50 text-emerald-700 hover:bg-emerald-100 dark:border-emerald-800 dark:bg-emerald-950/40 dark:text-emerald-300'}`}>{t.enabled ? '⏸' : '▶'}</button>
                    <button onClick={() => runTask(t)} title="Executar agora" className="inline-flex h-8 w-8 items-center justify-center rounded-lg bg-emerald-600 text-sm text-white hover:bg-emerald-700">⚡</button>
                    <button onClick={() => setTaskLogs(t)} title="Logs" className="inline-flex h-8 w-8 items-center justify-center rounded-lg border border-sky-200 bg-sky-50 text-sm text-sky-700 hover:bg-sky-100 dark:border-sky-800 dark:bg-sky-950/40 dark:text-sky-300">📜</button>
                    <button onClick={() => deleteTask(t)} title="Excluir" className="inline-flex h-8 w-8 items-center justify-center rounded-lg border border-rose-200 bg-rose-50 text-sm text-rose-700 hover:bg-rose-100 dark:border-rose-800 dark:bg-rose-950/40 dark:text-rose-300">🗑</button>
                    <button onClick={() => setEditTaskId(t.id)} title="Editar" className="inline-flex h-8 w-8 items-center justify-center rounded-lg border border-sky-400 bg-sky-50 text-sm text-sky-700 hover:bg-sky-100 dark:border-sky-800 dark:bg-sky-950/40 dark:text-sky-300">✎</button>
                  </div>,
                ]
              })}
              empty="Nenhuma task encontrada"
            />
          )}

          {tab === 'capabilities' && (
            <Table
              cols={['Nome', 'Handler', 'Builtin', 'Ativa', 'Versão', 'Descrição']}
              onRowClick={(i) => setViewCap(fCaps[i])}
              rows={fCaps.map((c) => [
                <span className="font-mono text-xs font-semibold text-slate-900 dark:text-slate-100">{c.name}</span>,
                <span className="text-xs text-slate-600 dark:text-slate-400">{c.handler || '-'}</span>,
                <Badge text={String(!!c.builtin)} tone={c.builtin ? 'violet' : 'gray'} />,
                <Badge text={c.enabled ? 'sim' : 'não'} tone={statusTone(String(c.enabled))} />,
                <span className="text-xs text-slate-600 dark:text-slate-400">v{c.version ?? 1}</span>,
                <span className="block max-w-sm truncate text-xs text-slate-600 dark:text-slate-400" title={c.description || ''}>{c.description || '-'}</span>,
              ])}
              empty="Nenhuma capability encontrada"
            />
          )}

          {tab === 'executions' && (
            <Table
              cols={['Status', 'Execução', 'Task', 'Tipo', 'Tentativa', 'Worker', 'Agendada', 'Última execução', 'Resultado']}
              onRowClick={(i) => setViewExec(fExecs[i])}
              rows={fExecs.map((x) => {
                const task = taskById[String(x.task_id || '')]
                const execType = task?.type || task?.target?.capability || '-'
                const res = x.result_ref ? String(x.result_ref) : ''
                const err = x.error_message || x.error_code ? `${x.error_code || ''}${x.error_code && x.error_message ? ': ' : ''}${x.error_message || ''}` : ''
                const summary = err || (res ? (res.length > 60 ? res.slice(0,59)+'…' : res) : '-')
                const lastExec = x.finished_at || x.started_at || x.updated_at || null
                return [
                  <div className="space-y-1"><Badge text={x.status || '-'} tone={statusTone(x.status)} /></div>,
                  <span className="font-mono text-xs text-slate-700 dark:text-slate-300">{shortId(x.id || x.execution_id)}</span>,
                  <div><div className="font-medium text-slate-900 dark:text-slate-100 truncate max-w-[150px]">{task?.name || shortId(x.task_id)}</div></div>,
                  <Badge text={String(execType)} tone="blue" />,
                  <span className="text-xs text-slate-700 dark:text-slate-300">{x.attempt ?? '-'} / {x.max_attempts ?? '-'}</span>,
                  <span className="font-mono text-xs text-slate-600 dark:text-slate-400">{shortId(x.worker_id) || '-'}</span>,
                  <span className="text-xs text-slate-500 dark:text-slate-400">{fmtTime(x.scheduled_for)}</span>,
                  <span className="text-xs text-slate-500 dark:text-slate-400">{fmtTime(lastExec)}</span>,
                  <div className={`max-w-[200px] truncate text-xs ${err ? 'text-rose-600 dark:text-rose-400' : 'text-slate-600 dark:text-slate-400'}`} title={err || res || ''}>{summary}</div>,
                ]
              })}
              empty="Nenhuma execução encontrada"
            />
          )}
        </div>

        <p className="mt-4 text-xs text-slate-500 dark:text-slate-400">Clique em uma linha para visualizar/editar (dados estruturados). API: {settings.baseUrl || 'proxy/local'} · tema: {theme}</p>
      </main>

      {/* Worker view */}
      {viewWorker && (() => {
        const w = viewWorker; const online = isWorkerOnline(w.last_heartbeat_at)
        return (
          <Modal title={`Worker · ${w.hostname || shortId(w.worker_id)}`} onClose={() => setViewWorker(null)} wide>
            <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
              <Section title="Identificação">
                <InfoRow label="Worker ID" value={<span className="font-mono text-xs">{w.worker_id}</span>} />
                <InfoRow label="Hostname" value={w.hostname || '-'} />
                <InfoRow label="Versão" value={w.version || '-'} />
                <InfoRow label="Concorrência" value={w.concurrency ?? '-'} />
              </Section>
              <Section title="Estado">
                <InfoRow label="Conectividade" value={<Badge text={online ? 'online' : 'offline'} tone={online ? 'green' : 'red'} />} />
                <InfoRow label="Status (cadastro)" value={<Badge text={w.status || '-'} tone={statusTone(w.status)} />} />
                <InfoRow label="Último heartbeat" value={fmtTime(w.last_heartbeat_at)} />
                <InfoRow label="Há" value={fmtAge(w.last_heartbeat_at)} />
              </Section>
              <div className="md:col-span-2">
                <Section title="Capabilities">
                  <div className="flex flex-wrap gap-1.5">{(w.capabilities || []).length ? (w.capabilities || []).map((c: string) => <Badge key={c} text={c} tone="blue" />) : <span className="text-sm text-slate-500">Nenhuma capability registrada</span>}</div>
                </Section>
              </div>
            </div>
          </Modal>
        )
      })()}

      {/* Task view/edit (structured) */}
      {viewTask && (() => {
        const t = viewTask
        const sch = t.schedule || {}
        const pol = t.execution_policy || {}
        const st = String(sch.type || '').toLowerCase()
        const scheduleLabel = st === 'cron' ? 'Agendada (cron)' : st === 'once' ? 'Execução única (once)' : st === 'manual' ? 'Manual' : st ? st : 'Não definido'
        const health = taskHealth(t)
        const capName = String(t.target?.capability || '')
        return (
          <Modal title={`Task · ${t.name}`} onClose={() => setViewTask(null)} wide>
            <div className="space-y-4">
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-lg">{health.icon}</span>
                <Badge text={health.label} tone={t.enabled ? (health.icon === '🟢' ? 'green' : 'amber') : 'gray'} />
              </div>
              <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
                <Section title="Geral">
                  <InfoRow label="Nome" value={t.name} />
                  <InfoRow label="ID" value={<span className="font-mono text-xs">{t.id}</span>} />
                  <InfoRow label="Tipo (handler)" value={<Badge text={t.type || '-'} tone="blue" />} />
                  <InfoRow label="Descrição" value={t.description || '-'} />
                  <InfoRow label="Owner" value={<span className="font-mono text-xs">{t.owner_id || '-'}</span>} />
                  <InfoRow label="Criada em" value={fmtTime(t.created_at)} />
                  <InfoRow label="Atualizada em" value={fmtTime(t.updated_at)} />
                </Section>
                <Section title="Estado (editável)">
                  <div className="py-2">
                    <label className="mb-1 block text-sm font-medium text-slate-600 dark:text-slate-400">Ativa / Pausada</label>
                    <select
                      value={String(!!t.enabled)}
                      onChange={async (e) => {
                        const next = e.target.value === 'true'
                        try {
                          await api.setTaskEnabled(settings, t.id, next)
                          setViewTask({ ...t, enabled: next })
                          toast(next ? 'Task retomada' : 'Task pausada')
                          refresh(true)
                        } catch (err: any) { toast(err.message, true) }
                      }}
                      className="w-full rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm text-slate-900 outline-none focus:border-slate-400 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-100"
                    >
                      <option value="true">Ativa (em execução conforme agendamento)</option>
                      <option value="false">Pausada (não agenda/dispatch)</option>
                    </select>
                  </div>
                  <InfoRow label="Saúde" value={health.label} />
                </Section>
                <Section title="Agendamento">
                  <InfoRow label="Tipo" value={<Badge text={scheduleLabel} tone={st === 'cron' ? 'violet' : st === 'once' ? 'amber' : 'blue'} />} />
                  <InfoRow label="Expressão (cron)" value={sch.expression ? <code className="font-mono text-xs">{sch.expression}</code> : '-'} />
                  <InfoRow label="Timezone" value={sch.timezone || '-'} />
                  <InfoRow label="Run at" value={fmtTime(sch.run_at)} />
                  <InfoRow label="Próx. execução" value={fmtTime(sch.next_run_at)} />
                  <InfoRow label="Última execução" value={fmtTime(sch.last_run_at)} />
                  <InfoRow label="Misfire policy" value={sch.misfire_policy || '-'} />
                </Section>
                <Section title="Execução / Política">
                  <InfoRow label="Timeout" value={`${pol.timeout_seconds ?? '-'}s`} />
                  <InfoRow label="Retries máx." value={String(pol.max_retries ?? 0)} />
                  <InfoRow label="Prioridade" value={String(pol.priority ?? '-')} />
                  <InfoRow label="Alvo (capability)" value={capName || '-'} />
                  <InfoRow label="Alvo (worker)" value={t.target?.worker_id ? <span className="font-mono text-xs">{t.target.worker_id}</span> : 'automático (qualquer worker compatível)'} />
                </Section>
                <div className="md:col-span-2">
                  <Section title="Payload">
                    <pre className="overflow-auto rounded-lg bg-slate-950 p-3 text-xs text-slate-100">{t.payload ? (typeof t.payload === 'string' ? t.payload : JSON.stringify(t.payload, null, 2)) : '(sem payload)'}</pre>
                  </Section>
                </div>
              </div>
              <div className="flex flex-wrap justify-end gap-2 pt-2">
                <button onClick={() => runTask(t)} className="rounded-xl bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-700">⚡ Executar agora</button>
                <button onClick={() => setTaskLogs(t)} className="rounded-xl border border-sky-200 bg-sky-50 px-4 py-2 text-sm font-medium text-sky-700 hover:bg-sky-100 dark:border-sky-800 dark:bg-sky-950/40 dark:text-sky-300">📜 Logs</button>
                <button onClick={() => deleteTask(t)} className="rounded-xl border border-rose-200 bg-rose-50 px-4 py-2 text-sm font-medium text-rose-700 hover:bg-rose-100 dark:border-rose-800 dark:bg-rose-950/40 dark:text-rose-300">🗑 Excluir</button>
              </div>
            </div>
          </Modal>
        )
      })()}

      {/* Capability view/edit (structured) */}
      {viewCap && (
        <Modal title={`Capability · ${viewCap.name}`} onClose={() => setViewCap(null)} wide>
          <form onSubmit={(e) => { e.preventDefault(); saveCapEdit(viewCap, e.currentTarget) }} className="space-y-4">
            <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
              <Section title="Identificação">
                <InfoRow label="Nome" value={<span className="font-mono">{viewCap.name}</span>} />
                <InfoRow label="Builtin" value={<Badge text={String(!!viewCap.builtin)} tone={viewCap.builtin ? 'violet' : 'gray'} />} />
                <InfoRow label="Versão" value={`v${viewCap.version ?? 1}`} />
                <InfoRow label="Executor" value={viewCap.executor_type || '-'} />
              </Section>
              <Section title="Campos editáveis">
                <div className="space-y-3">
                  <div>
                    <label className="mb-1 block text-sm font-medium text-slate-700 dark:text-slate-300">Descrição</label>
                    <input name="description" defaultValue={viewCap.description || ''} className="w-full rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800 dark:text-slate-100" />
                  </div>
                  <div>
                    <label className="mb-1 block text-sm font-medium text-slate-700 dark:text-slate-300">Handler</label>
                    <select name="handler" defaultValue={viewCap.handler || ''} className="w-full rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800 dark:text-slate-100">
                      <option value="">(não definido)</option>
                      {['echo','alert','curl','bash','custom','office.gateway','system.command','system.maintenance'].map((h) => <option key={h} value={h}>{h}</option>)}
                    </select>
                  </div>
                  <div>
                    <label className="mb-1 block text-sm font-medium text-slate-700 dark:text-slate-300">Categoria</label>
                    <input name="category" defaultValue={viewCap.category || ''} className="w-full rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800 dark:text-slate-100" />
                  </div>
                  <div>
                    <label className="mb-1 block text-sm font-medium text-slate-700 dark:text-slate-300">Ativa</label>
                    <select name="enabled" defaultValue={String(!!viewCap.enabled)} className="w-full rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800 dark:text-slate-100">
                      <option value="true">Sim (ativa)</option>
                      <option value="false">Não (desativada)</option>
                    </select>
                  </div>
                </div>
              </Section>
            </div>
            <div className="flex flex-wrap justify-end gap-2 pt-2">
              {!viewCap.builtin && <button type="button" onClick={() => deleteCap(viewCap)} className="rounded-xl border border-rose-200 bg-rose-50 px-4 py-2 text-sm font-medium text-rose-700 hover:bg-rose-100 dark:border-rose-800 dark:bg-rose-950/40 dark:text-rose-300">Remover</button>}
              <button type="button" onClick={() => setViewCap(null)} className="rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:text-slate-300 dark:hover:bg-slate-800">Fechar</button>
              <button type="submit" className="rounded-xl bg-sky-600 px-4 py-2 text-sm font-medium text-white hover:bg-sky-700">Salvar alterações</button>
            </div>
          </form>
        </Modal>
      )}

      {/* Execution view (structured) */}
      {viewExec && (() => {
        const x = viewExec
        const task = taskById[String(x.task_id || '')]
        const execType = task?.type || task?.target?.capability || '-'
        return (
          <Modal title={`Execução · ${shortId(x.id || x.execution_id)}`} onClose={() => setViewExec(null)} wide>
            <div className="space-y-4">
              <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
                <Section title="Execução">
                  <InfoRow label="ID" value={<span className="font-mono text-xs">{x.id || x.execution_id}</span>} />
                  <InfoRow label="Status" value={<Badge text={x.status || '-'} tone={statusTone(x.status)} />} />
                  <InfoRow label="Tentativa" value={`${x.attempt ?? '-'} / ${x.max_attempts ?? '-'}`} />
                  <InfoRow label="Redrives" value={String(x.redrive_count ?? 0)} />
                  <InfoRow label="Worker" value={x.worker_id ? <span className="font-mono text-xs">{x.worker_id}</span> : '-'} />
                </Section>
                <Section title="Task / Tipo">
                  <InfoRow label="Task" value={task?.name || '-'} />
                  <InfoRow label="Task ID" value={<span className="font-mono text-xs">{x.task_id || '-'}</span>} />
                  <InfoRow label="Tipo" value={<Badge text={String(execType)} tone="blue" />} />
                </Section>
                <Section title="Tempos">
                  <InfoRow label="Agendada para" value={fmtTime(x.scheduled_for)} />
                  <InfoRow label="Criada em" value={fmtTime(x.created_at)} />
                  <InfoRow label="Início" value={fmtTime(x.started_at)} />
                  <InfoRow label="Fim" value={fmtTime(x.finished_at)} />
                  <InfoRow label="Última atualização" value={fmtTime(x.updated_at)} />
                </Section>
                <Section title="Resultado / Erro">
                  <InfoRow label="Error code" value={x.error_code || '-'} />
                  <InfoRow label="Error message" value={x.error_message || '-'} />
                  <InfoRow label="Result ref" value={x.result_ref ? <span className="font-mono text-xs break-all">{String(x.result_ref).slice(0,120)}{String(x.result_ref).length>120?'…':''}</span> : '-'} />
                </Section>
              </div>
              {(x.error_code || x.error_message) && (
                <div>
                  <div className="mb-1 text-sm font-semibold text-rose-700 dark:text-rose-400">Erro</div>
                  <pre className="overflow-auto rounded-xl bg-rose-950/90 p-4 text-xs leading-relaxed text-rose-100">{[x.error_code, x.error_message].filter(Boolean).join('\n')}</pre>
                </div>
              )}
              <div>
                <div className="mb-1 text-sm font-semibold text-slate-700 dark:text-slate-300">Response / Resultado (result_ref)</div>
                <pre className="overflow-auto rounded-xl bg-slate-950 p-4 text-xs leading-relaxed text-slate-100">{x.result_ref ? (typeof x.result_ref === 'string' ? x.result_ref : JSON.stringify(x.result_ref, null, 2)) : '(sem resultado)'}</pre>
              </div>
            </div>
          </Modal>
        )
      })()}

      {/* Task logs modal */}
      {taskLogs && (() => {
        const list = execs
          .filter((e) => String(e.task_id || '') === String(taskLogs.id || ''))
          .sort((a, b) => String(b.updated_at || b.created_at || '').localeCompare(String(a.updated_at || a.created_at || '')))
        return (
          <Modal title={`Logs da task · ${taskLogs.name || shortId(taskLogs.id)}`} onClose={() => setTaskLogs(null)} wide>
            <div className="space-y-3">
              <div className="text-xs text-slate-500 dark:text-slate-400">Execuções desta task (mais recentes primeiro). Clique para ver detalhes/response.</div>
              {list.length === 0 ? (
                <div className="rounded-xl border border-slate-200 bg-slate-50 p-4 text-sm text-slate-600 dark:border-slate-700 dark:bg-slate-800/60 dark:text-slate-300">Nenhuma execução encontrada.</div>
              ) : (
                <div className="overflow-hidden rounded-xl border border-slate-200 dark:border-slate-700">
                  <table className="min-w-full divide-y divide-slate-200 dark:divide-slate-700">
                    <thead className="bg-slate-50 dark:bg-slate-800/70">
                      <tr>{['Execução', 'Status', 'Tentativa', 'Atualizada', 'Resultado/Erro'].map((c) => <th key={c} className="px-3 py-2 text-left text-[11px] font-semibold uppercase tracking-wide text-slate-500 dark:text-slate-400">{c}</th>)}</tr>
                    </thead>
                    <tbody className="divide-y divide-slate-100 dark:divide-slate-800">
                      {list.map((e) => {
                        const err = e.error_message || e.error_code ? `${e.error_code || ''}${e.error_code && e.error_message ? ': ' : ''}${e.error_message || ''}` : ''
                        const res = e.result_ref ? String(e.result_ref) : ''
                        const summary = err || (res ? (res.length > 70 ? res.slice(0,69)+'…' : res) : '-')
                        return (
                          <tr key={e.id || e.execution_id} className="cursor-pointer hover:bg-slate-50/70 dark:hover:bg-slate-800/40" onClick={() => setViewExec(e)}>
                            <td className="px-3 py-2 font-mono text-xs text-slate-700 dark:text-slate-300">{shortId(e.id || e.execution_id)}</td>
                            <td className="px-3 py-2"><Badge text={e.status || '-'} tone={statusTone(e.status)} /></td>
                            <td className="px-3 py-2 text-xs text-slate-600 dark:text-slate-400">{e.attempt ?? '-'} / {e.max_attempts ?? '-'}</td>
                            <td className="px-3 py-2 text-xs text-slate-500 dark:text-slate-400">{fmtTime(e.updated_at || e.finished_at || e.created_at)}</td>
                            <td className={`px-3 py-2 max-w-xs truncate text-xs ${err ? 'text-rose-600 dark:text-rose-400' : 'text-slate-600 dark:text-slate-400'}`} title={err || res || ''}>{summary}</td>
                          </tr>
                        )
                      })}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          </Modal>
        )
      })()}

      {showSettings && (
        <Modal title="Configurações" onClose={() => setShowSettings(false)}>
          <form onSubmit={(e) => { e.preventDefault(); const fd = new FormData(e.currentTarget); applySettings({ baseUrl: String(fd.get('baseUrl')||''), principal: String(fd.get('principal')||'owner-1'), token: String(fd.get('token')||'') }) }} className="space-y-4">
            <Field label="API Base URL (vazio = proxy/local)" name="baseUrl" defaultValue={settings.baseUrl} placeholder="http://localhost:8087" />
            <Field label="Principal (X-Debug-Principal-Id)" name="principal" defaultValue={settings.principal} />
            <Field label="Token (Authorization Bearer)" name="token" defaultValue={settings.token} />
            <div className="flex justify-end gap-2 pt-2">
              <button type="button" onClick={() => setShowSettings(false)} className="rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:text-slate-300 dark:hover:bg-slate-800">Cancelar</button>
              <button type="submit" className="rounded-xl bg-slate-900 px-4 py-2 text-sm font-medium text-white hover:bg-slate-800 dark:bg-sky-600 dark:hover:bg-sky-500">Salvar</button>
            </div>
          </form>
        </Modal>
      )}

      {taskForm && (
        <Modal title="Nova Task" onClose={() => setTaskForm(false)}>
          <form onSubmit={submitTask} className="space-y-4">
            <Field label="Nome" name="name" required placeholder="minha-task" />
            <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
              <Field label="Tipo (handler)" name="type" required defaultValue="alert" />
              <Field label="Capability (alvo)" name="capability" required defaultValue="alert" />
            </div>
            <Field label="Run at (RFC3339, vazio = agora+1m)" name="run_at" placeholder={new Date(Date.now()+60000).toISOString()} />
            <div>
              <label className="mb-1 block text-sm font-medium text-slate-700 dark:text-slate-300">Payload (JSON, opcional)</label>
              <textarea name="payload" rows={5} placeholder='{"title":"Quewe","message":"Alerta","urgency":"normal"}' className="w-full rounded-xl border border-slate-200 bg-white px-3 py-2 font-mono text-sm text-slate-900 outline-none focus:border-slate-400 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-100" />
            </div>
            <div className="flex justify-end gap-2 pt-2">
              <button type="button" onClick={() => setTaskForm(false)} className="rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:text-slate-300 dark:hover:bg-slate-800">Cancelar</button>
              <button type="submit" className="rounded-xl bg-sky-600 px-4 py-2 text-sm font-medium text-white hover:bg-sky-700">Criar task</button>
            </div>
          </form>
        </Modal>
      )}

      {editTaskForm && (
        <Modal title="Editar Task" onClose={() => setEditTaskForm(false)}>
          <form onSubmit={submitEditTask} className="space-y-4">
            <Field label="Nome" name="name" defaultValue={editName} />
            <Field label="Payload (código)" name="payload" rows={8} placeholder='python3 -c "..."' defaultValue={editPayload} />
            <div className="flex items-center gap-2">
              <input type="checkbox" id="enabled-edit" name="enabled" defaultChecked={editEnabled} className="rounded w-4 h-4 bg-slate-200 border border-slate-400 dark:border-slate-600 cursor-pointer" />
              <label htmlFor="enabled-edit" className="text-sm font-medium text-slate-700 dark:text-slate-300">Habilitada</label>
            </div>
            <div className="flex justify-end gap-2 pt-2">
              <button type="button" onClick={() => setEditTaskForm(false)} className="rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:text-slate-300 dark:hover:bg-slate-800">Cancelar</button>
              <button type="submit" className="rounded-xl bg-sky-600 px-4 py-2 text-sm font-medium text-white hover:bg-sky-700">Salvar alterações</button>
            </div>
          </form>
        </Modal>
      )}

      {capForm && (
        <Modal title="Nova Capability" onClose={() => setCapForm(false)}>
          <form onSubmit={submitCap} className="space-y-4">
            <Field label="Nome" name="name" required placeholder="minha-capability" />
            <Field label="Descrição" name="description" placeholder="O que esta capability faz" />
            <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
              <div>
                <label className="mb-1 block text-sm font-medium text-slate-700 dark:text-slate-300">Handler</label>
                <select name="handler" defaultValue="echo" className="w-full rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800 dark:text-slate-100">
                  {['echo','alert','curl','bash','custom','office.gateway'].map((h) => <option key={h} value={h}>{h}</option>)}
                </select>
              </div>
              <Field label="Categoria" name="category" placeholder="util" />
            </div>
            <div className="flex justify-end gap-2 pt-2">
              <button type="button" onClick={() => setCapForm(false)} className="rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:text-slate-300 dark:hover:bg-slate-800">Cancelar</button>
              <button type="submit" className="rounded-xl bg-sky-600 px-4 py-2 text-sm font-medium text-white hover:bg-sky-700">Criar capability</button>
            </div>
          </form>
        </Modal>
      )}
    </div>
  )
}

function Table({ cols, rows, empty, onRowClick }: { cols: string[]; rows: any[][]; empty: string; onRowClick?: (i: number) => void }) {
  return (
    <div className="overflow-x-auto">
      <table className="min-w-full divide-y divide-slate-200 dark:divide-slate-800">
        <thead className="bg-slate-50/80 dark:bg-slate-900/80">
          <tr>
            {cols.map((c) => <th key={c} className="px-4 py-3 text-left text-xs font-semibold uppercase tracking-wide text-slate-500 dark:text-slate-400">{c}</th>)}
          </tr>
        </thead>
        <tbody className="divide-y divide-slate-100 bg-white dark:divide-slate-800 dark:bg-transparent">
          {rows.length === 0 ? (
            <tr><td colSpan={cols.length} className="px-4 py-12 text-center text-sm text-slate-500 dark:text-slate-400">{empty}</td></tr>
          ) : rows.map((r, i) => (
            <tr key={i} onClick={() => onRowClick?.(i)} className={`transition ${onRowClick ? 'cursor-pointer hover:bg-sky-50/60 dark:hover:bg-slate-800/60' : 'hover:bg-slate-50/70 dark:hover:bg-slate-800/50'}`}>
              {r.map((cell, j) => <td key={j} className="px-4 py-3 align-top text-sm text-slate-700 dark:text-slate-300">{cell}</td>)}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

function Field({ label, name, defaultValue, placeholder, required }: { label: string; name: string; defaultValue?: string; placeholder?: string; required?: boolean }) {
  return (
    <div>
      <label className="mb-1 block text-sm font-medium text-slate-700 dark:text-slate-300">{label}</label>
      <input name={name} defaultValue={defaultValue} placeholder={placeholder} required={required} className="w-full rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm text-slate-900 outline-none ring-0 placeholder:text-slate-400 focus:border-slate-400 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-100 dark:placeholder:text-slate-500 dark:focus:border-slate-500" />
    </div>
  )
}
