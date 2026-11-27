// Aspis dashboard. Alpine.js state for every page.
// Data from the server is only ever shown with x-text (never x-html), so
// nothing a user or attacker typed can become markup. x-html is used only
// for our own icon SVGs.

const iconCache = {}
function icon(name) {
  if (iconCache[name] !== undefined) return iconCache[name]
  let svg = ''
  try {
    const key = name.split('-').map(p => p[0].toUpperCase() + p.slice(1)).join('')
    const node = window.lucide && window.lucide.icons && window.lucide.icons[key]
    if (node) {
      const el = window.lucide.createElement(node)
      el.setAttribute('width', '16'); el.setAttribute('height', '16'); el.setAttribute('aria-hidden', 'true')
      svg = el.outerHTML
    }
  } catch (e) { svg = '' }
  iconCache[name] = svg
  return svg
}

const PAGES = [
  { id: 'overview', label: 'Overview', icon: 'layout-grid' },
  { id: 'alerts', label: 'Alerts', icon: 'bell' },
  { group: 'Access' },
  { id: 'sessions', label: 'Sessions', icon: 'terminal-square' },
  { id: 'shared', label: 'Shared sessions', icon: 'share-2' },
  { id: 'members', label: 'Members', icon: 'users' },
  { id: 'keys', label: 'Keys & certificates', icon: 'key-round' },
  { group: 'Shield' },
  { id: 'blocked', label: 'Blocked IPs', icon: 'shield-ban' },
  { id: 'activity', label: 'Activity log', icon: 'scroll-text' },
]

function fmtBytes(n) {
  if (!n) return '—'
  const u = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++ }
  return (n >= 10 || i === 0 ? Math.round(n) : n.toFixed(1)) + ' ' + u[i]
}

function ago(t) {
  if (!t) return ''
  const s = Math.max(0, (Date.now() - new Date(t).getTime()) / 1000)
  if (s < 60) return 'just now'
  if (s < 3600) return Math.floor(s / 60) + ' min ago'
  if (s < 86400) return Math.floor(s / 3600) + ' h ago'
  if (s < 172800) return 'yesterday'
  return Math.floor(s / 86400) + ' days ago'
}

function until(t) {
  const s = (new Date(t).getTime() - Date.now()) / 1000
  if (s <= 0) return 'ending'
  if (s < 3600) return Math.ceil(s / 60) + ' min left'
  if (s < 86400) return Math.ceil(s / 3600) + ' h left'
  return Math.ceil(s / 86400) + ' days left'
}

function clock(t) {
  return new Date(t).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
}

// describe turns one activity event into a plain sentence.
function describe(e) {
  const d = e.detail || {}
  const who = e.actor || 'someone'
  switch (e.type) {
    case 'login':
      if (d.method === 'dashboard') return `${who} opened the dashboard`
      return `${who} signed in` + (d.provider ? ` with ${d.provider === 'github' ? 'GitHub' : 'Google'}` : '') + (d.new === 'true' ? ' for the first time' : '')
    case 'login_failed': return `Refused: ${d.reason || 'failed sign-in'}` + (d.identity ? ` (${d.identity})` : '')
    case 'enroll_failed': return `Wrong invite code`
    case 'enroll': return `${d.member || who} joined as ${d.role || 'user'}` + (d.how ? ` (${d.how})` : '')
    case 'invite': return d.action === 'cancel' ? `${who} cancelled the invite for ${d.who}` : `${who} invited ${d.who} as ${d.role}`
    case 'role_change': return `${who} made ${d.member} ${d.role === 'admin' ? 'an admin' : 'a user'}`
    case 'revoke': return `${who} removed ${d.member}`
    case 'expire': return `${d.member}'s access ended`
    case 'key_added': return `${d.member} got ${d.keys} login key(s)`
    case 'share': return d.action === 'join' ? `${who} joined ${d.owner}'s session ${e.session}` + (d.read_only === 'true' ? ' (read-only)' : '')
      : d.action === 'invite' ? `${who} shared session ${e.session}` : d.action === 'kick' ? `${who} removed ${d.guest} from ${e.session}` : `${who} stopped sharing ${e.session}`
    case 'unshare': return `${who} stopped sharing ${d.session || e.session}`
    case 'kick': return d.action === 'end' ? `${who} ended ${d.owner}'s session ${d.session}` : `${who} removed ${d.guest} from ${d.session || e.session}`
    case 'command': return `${who} ran: ${d.line || ''}`
    case 'block': return `${who} blocked ${d.addr}` + (d.reason ? ` — ${d.reason}` : '')
    case 'unblock': return `${who} unblocked ${d.addr}`
    case 'alert': return d.summary || 'Alert'
    case 'settings': return `${who} changed a setting (${d.setting || 'settings'})`
  }
  return `${e.type}` + (e.actor ? ` · ${e.actor}` : '')
}

function kindOf(e) {
  if (e.type === 'login_failed' || e.type === 'enroll_failed' || e.type === 'block') return 'bad'
  if (e.type === 'alert') return 'warn'
  if (e.type === 'enroll' || e.type === 'login') return 'good'
  return 'plain'
}

document.addEventListener('alpine:init', () => {
  Alpine.data('dash', () => ({
    pages: PAGES,
    page: 'overview',
    me: null,
    signedOut: false,
    q: '',
    busy: false,
    toast: null,
    confirmBox: null,
    data: {},
    actKind: '',
    invite: { open: false, who: '', role: 'user', for: '', result: null, error: '' },
    blockForm: { ip: '', minutes: 60, reason: '', error: '' },
    ruleForm: { rule: '', role: 'user', error: '' },
    ssoForm: { provider: '', client_id: '', client_secret: '', error: '' },
    limits: { max: 10, window_minutes: 10, block_minutes: 15 },
    loadedAt: null,

    icon, fmtBytes, ago, until, clock, describe, kindOf,

    async init() {
      const r = await fetch('/api/me', { credentials: 'same-origin' })
      if (r.status === 401) { this.signedOut = true; return }
      this.me = await r.json()
      const h = location.hash.slice(1)
      if (this.validPage(h)) this.page = h
      window.addEventListener('hashchange', () => { const p = location.hash.slice(1); if (this.validPage(p)) this.go(p) })
      window.addEventListener('keydown', e => {
        if (e.key === '/' && document.activeElement.tagName !== 'INPUT' && document.activeElement.tagName !== 'TEXTAREA') { e.preventDefault(); this.$refs.search.focus() }
        if (e.key === 'Escape') { this.confirmBox = null; this.invite.open = false }
      })
      await this.load()
      setInterval(() => { if (!this.confirmBox && !this.invite.open && !document.hidden) this.load(true) }, 10000)
    },

    validPage(p) { return ['overview', 'alerts', 'sessions', 'shared', 'members', 'keys', 'blocked', 'activity', 'settings'].includes(p) },
    title() { const p = PAGES.find(x => x.id === this.page); return p ? p.label : 'Settings' },
    go(p) { if (this.page === p) return; this.page = p; this.q = ''; location.hash = p; this.load() },

    async rpc(method, params) {
      const r = await fetch('/api/rpc', {
        method: 'POST', credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json', 'X-Aspis-CSRF': this.me ? this.me.csrf : '' },
        body: JSON.stringify({ method, params: params || {} }),
      })
      if (r.status === 401) { this.signedOut = true; throw new Error('signed out') }
      const j = await r.json()
      if (j.error) throw new Error(j.error.message || 'request failed')
      return j.result || {}
    },

    say(msg, bad) { this.toast = { msg, bad: !!bad }; clearTimeout(this._t); this._t = setTimeout(() => { this.toast = null }, 4000) },

    async load(quiet) {
      if (!quiet) this.busy = true
      try {
        const p = this.page, d = {}
        if (p === 'overview') { d.ov = await this.rpc('dash.overview'); d.sessions = (await this.rpc('dash.sessions')).sessions }
        if (p === 'alerts') d.alerts = (await this.rpc('dash.alerts')).alerts
        if (p === 'sessions' || p === 'shared') d.sessions = (await this.rpc('dash.sessions')).sessions
        if (p === 'members') {
          const m = await this.rpc('members.list'); d.members = m.members || []; d.denied = m.denied || []
          d.invites = (await this.rpc('members.invites')).invites || []
        }
        if (p === 'keys') { const k = await this.rpc('dash.keys'); d.keys = k.keys; d.certs = k.certificates }
        if (p === 'blocked') { const b = await this.rpc('dash.blocked'); d.blocked = b.blocked; d.ov = await this.rpc('dash.overview') }
        if (p === 'activity') d.events = (await this.rpc('dash.activity', { kind: this.actKind, limit: 300 })).events
        if (p === 'settings') {
          d.settings = await this.rpc('dash.settings')
          d.sso = (await this.rpc('sso.status')).providers || []
          d.rules = (await this.rpc('allow.list')).entries || []
          if (d.settings.shield) this.limits = { ...d.settings.shield }
        }
        if (p === this.page) { this.data = d; this.loadedAt = new Date() }
      } catch (e) {
        if (!this.signedOut && !quiet) this.say(e.message, true)
      } finally { this.busy = false }
    },

    // ask shows a confirm box; run is called only after "Yes".
    ask(title, body, label, run) { this.confirmBox = { title, body, label, run } },
    async confirmYes() {
      const c = this.confirmBox; this.confirmBox = null
      try { await c.run(); await this.load(true) } catch (e) { this.say(e.message, true) }
    },

    matches(...parts) {
      const q = this.q.trim().toLowerCase()
      return !q || parts.join(' ').toLowerCase().includes(q)
    },

    // ---- overview helpers ----
    cells() {
      const h = (this.data.ov && this.data.ov.hours) || []
      const max = Math.max(1, ...h.map(x => x.sign_in + x.codes))
      return h.map(x => { const n = x.sign_in + x.codes; return { n, lit: Math.ceil(n / max * 12), hot: n / max > 0.75, hour: x.hour } })
    },
    memPct() { const s = this.data.ov && this.data.ov.system; return s && s.mem_total ? Math.round((1 - s.mem_avail / s.mem_total) * 100) : null },
    diskPct() { const s = this.data.ov && this.data.ov.system; return s && s.disk_total ? Math.round((1 - s.disk_free / s.disk_total) * 100) : null },
    uptime() {
      const s = this.data.ov && this.data.ov.system; if (!s || !s.uptime_sec) return 'uptime unknown'
      const d = Math.floor(s.uptime_sec / 86400), h = Math.floor(s.uptime_sec % 86400 / 3600)
      return d ? `up ${d} days` : `up ${h} h`
    },
    maxSource() { const l = (this.data.ov && this.data.ov.sources) || []; return Math.max(1, ...l.map(x => x.count)) },

    // ---- actions ----
    kick(s, g) { this.ask(`Remove ${g}?`, `${g} leaves ${s.owner}'s session "${s.name}" now and cannot rejoin it.`, 'Remove', async () => { await this.rpc('dash.kick', { owner: s.owner, session: s.name, guest: g }); this.say(`${g} removed`) }) },
    unshare(s) { this.ask(`Stop sharing "${s.name}"?`, 'Every guest leaves now and open invite codes stop working.', 'Stop sharing', async () => { const r = await this.rpc('dash.unshare', { owner: s.owner, session: s.name }); this.say(`Stopped sharing. ${r.kicked} guest(s) removed.`) }) },
    endSession(s) { this.ask(`End "${s.name}"?`, `This closes ${s.owner}'s shell in that session. Unsaved work in it is lost.`, 'End session', async () => { await this.rpc('dash.end_session', { owner: s.owner, session: s.name }); this.say('Session ended') }) },
    revoke(m) { this.ask(`Remove ${m.name}?`, `${m.name} loses access now. Their account is locked and they cannot sign in again until you unban them.`, 'Remove access', async () => { await this.rpc('members.revoke', { name: m.name }); this.say(`${m.name} removed`) }) },
    async setRole(m, role) {
      if (role === m.role) return
      try { await this.rpc('members.role', { name: m.name, role }); this.say(`${m.name} is now ${role === 'admin' ? 'an admin' : 'a user'}`) } catch (e) { this.say(e.message, true) }
      await this.load(true)
    },
    cancelInvite(i) { this.ask(`Cancel the invite for ${i.who}?`, 'The code stops working at once.', 'Cancel invite', async () => { await this.rpc('members.cancel_invite', { id: i.id }); this.say('Invite cancelled') }) },
    unban(id) { this.ask(`Let ${id} sign in again?`, 'They still need a matching allow rule or a new invite.', 'Unban', async () => { await this.rpc('members.undeny', { name: id }); this.say('Unbanned') }) },
    async sendInvite() {
      this.invite.error = ''; this.invite.result = null
      try {
        const r = await this.rpc('members.invite', { who: this.invite.who.trim(), role: this.invite.role, for: this.invite.for.trim() })
        this.invite.result = r
        await this.load(true)
      } catch (e) { this.invite.error = e.message }
    },
    openInvite() { this.invite = { open: true, who: '', role: 'user', for: '', result: null, error: '' } },
    async copy(text) { try { await navigator.clipboard.writeText(text); this.say('Copied') } catch (e) { this.say('Could not copy; select it by hand', true) } },
    async block() {
      this.blockForm.error = ''
      try {
        const b = await this.rpc('dash.block', { ip: this.blockForm.ip.trim(), minutes: Number(this.blockForm.minutes), reason: this.blockForm.reason })
        this.say(`${b.addr} blocked`); this.blockForm.ip = ''; this.blockForm.reason = ''
        await this.load(true)
      } catch (e) { this.blockForm.error = e.message }
    },
    blockIP(ip) { this.ask(`Block ${ip}?`, 'It is blocked for 24 hours at the sign-up port. You can unblock it any time.', 'Block', async () => { await this.rpc('dash.block', { ip, minutes: 1440, reason: 'blocked from the overview' }); this.say(`${ip} blocked`) }) },
    unblock(b) { this.ask(`Unblock ${b.addr}?`, 'It can try again at once.', 'Unblock', async () => { await this.rpc('dash.unblock', { addr: b.addr }); this.say(`${b.addr} unblocked`) }) },
    async addRule() {
      this.ruleForm.error = ''
      try { await this.rpc('allow.add', { rule: this.ruleForm.rule.trim(), role: this.ruleForm.role }); this.say('Rule added'); this.ruleForm.rule = ''; await this.load(true) } catch (e) { this.ruleForm.error = e.message }
    },
    removeRule(r) {
      const rule = (r.kind === 'google-domain' || r.kind === 'google' ? 'google:@' : (r.kind === 'github-org' ? 'github-org:' : 'github:')) + r.value
      this.ask(`Remove the rule ${rule}?`, 'New people it matched can no longer sign in. People who already joined stay members.', 'Remove rule', async () => { await this.rpc('allow.remove', { rule }); this.say('Rule removed') })
    },
    ruleText(r) { return (r.kind === 'github-org' ? 'github-org:' : r.kind && r.kind.startsWith('google') ? 'google:@' : 'github:') + r.value },
    async saveSSO() {
      this.ssoForm.error = ''
      try {
        await this.rpc('sso.configure', { provider: this.ssoForm.provider, client_id: this.ssoForm.client_id.trim(), client_secret: this.ssoForm.client_secret })
        this.say('Sign-in saved'); this.ssoForm = { provider: '', client_id: '', client_secret: '', error: '' }; await this.load(true)
      } catch (e) { this.ssoForm.error = e.message; this.ssoForm.client_secret = '' }
    },
    async saveLimits() {
      try { this.limits = await this.rpc('dash.shield_limits', { max: Number(this.limits.max), window_minutes: Number(this.limits.window_minutes), block_minutes: Number(this.limits.block_minutes) }); this.say('Shield limits saved') } catch (e) { this.say(e.message, true) }
    },
    setEnroll(on) {
      this.ask(on ? 'Turn the sign-up port on?' : 'Turn the sign-up port off?', on ? 'Invites, sign-in and shared-session codes work again after aspd restarts.' : 'After aspd restarts, nobody can accept invites, sign in with GitHub or Google, or join shared sessions.', on ? 'Turn on' : 'Turn off',
        async () => { await this.rpc('dash.enroll', { enabled: on }); this.say('Saved. Restart aspd to apply it.') })
    },
    async logout() {
      try { await fetch('/logout', { method: 'POST', credentials: 'same-origin', headers: { 'X-Aspis-CSRF': this.me.csrf } }) } catch (e) {}
      this.signedOut = true
    },
    shared() { return (this.data.sessions || []).filter(s => s.guests.length) },
  }))
})
