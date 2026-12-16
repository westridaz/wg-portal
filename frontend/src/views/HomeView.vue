<script setup>
import { computed, onUnmounted, ref, watch } from "vue";
import { RouterLink } from "vue-router";
import { authStore } from "@/stores/auth";
import { profileStore } from "@/stores/profile";
import { interfaceStore } from "@/stores/interfaces";
import { apiWrapper } from "@/helpers/fetch-wrapper";
import { base64_url_encode } from "@/helpers/encoding";
import { humanFileSize } from "@/helpers/utils";

const auth = authStore()
const profile = profileStore()
const interfaces = interfaceStore()

const company = WGPORTAL_SITE_COMPANY_NAME

// connected peers across all interfaces (admins only); null = unknown
const fleetConnected = ref(null)
const loaded = ref(false)

// --- public status (fork server only; hidden when the endpoint is missing) ---
const publicStatus = ref(null)
let publicTimer = null
// latency: browser-measured round trip to the portal, best of the last 3 checks
const latencies = ref([])
async function loadPublicStatus() {
  try {
    const t0 = performance.now()
    const res = await fetch(`${WGPORTAL_BACKEND_BASE_URL}/public/status`, { credentials: 'same-origin', cache: 'no-store' })
    const ms = performance.now() - t0
    publicStatus.value = res.ok ? await res.json() : null
    if (res.ok) latencies.value = [...latencies.value.slice(-2), ms]
  } catch (e) {
    publicStatus.value = null
  }
}
const latency = computed(() => latencies.value.length ? Math.round(Math.min(...latencies.value)) : null)
function since(ts) {
  const secs = Math.max(0, (Date.now() - new Date(ts).getTime()) / 1000)
  const days = Math.floor(secs / 86400)
  if (days >= 1) return { n: days, unit: days === 1 ? 'day' : 'days' }
  const hours = Math.floor(secs / 3600)
  if (hours >= 1) return { n: hours, unit: hours === 1 ? 'hour' : 'hours' }
  const mins = Math.max(1, Math.floor(secs / 60))
  return { n: mins, unit: mins === 1 ? 'minute' : 'minutes' }
}
const publicUptime = computed(() => publicStatus.value ? since(publicStatus.value.StartedAt) : null)
const lastActivity = computed(() => {
  const ts = publicStatus.value && publicStatus.value.LastActivity
  if (!ts) return null
  if (Date.now() - new Date(ts).getTime() < 60000) return { now: true }
  return since(ts)
})

// 24 h chart of connected devices (inline SVG, 600 x 120 units)
const chart = computed(() => {
  const st = publicStatus.value
  if (!st || !st.History || st.History.length < 2) return null
  const pts = st.History.map((h) => ({ t: new Date(h.T).getTime(), c: h.C }))
  pts.push({ t: new Date(st.UpdatedAt).getTime(), c: st.PeersConnected })
  const t0 = pts[0].t, t1 = pts[pts.length - 1].t
  const span = Math.max(1, t1 - t0)
  const max = Math.max(1, st.PeakConnected)
  const W = 600, H = 120, pad = 6
  const xy = pts.map((p) => [((p.t - t0) / span) * W, H - pad - (p.c / max) * (H - 2 * pad)])
  // step line: the count holds until the next sample
  const line = xy.map((p, i) => i === 0
    ? `M ${p[0].toFixed(1)} ${p[1].toFixed(1)}`
    : `H ${p[0].toFixed(1)} V ${p[1].toFixed(1)}`).join(' ')
  return {
    line,
    area: line + ` L ${W} ${H} L 0 ${H} Z`,
    peakY: (pad).toFixed(1),
    from: new Date(t0).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }),
    full: span >= 23 * 3600 * 1000,
  }
})
const publicUpdated = computed(() => publicStatus.value ? new Date(publicStatus.value.UpdatedAt).toLocaleTimeString() : '')
function stopPublic() {
  if (publicTimer) clearInterval(publicTimer)
  publicTimer = null
}
async function startPublic() {
  stopPublic()
  await loadPublicStatus()
  publicTimer = setInterval(loadPublicStatus, 30000)
}

async function loadSignedIn() {
  loaded.value = false
  try {
    await profile.LoadPeers()
    await profile.LoadStats()
  } catch (e) { /* the stores already notify */ }

  if (auth.IsAdmin) {
    await interfaces.LoadInterfaces()
    let connected = 0
    let anyStats = false
    for (const iface of interfaces.All) {
      try {
        const res = await apiWrapper.get(`/peer/iface/${base64_url_encode(iface.Identifier)}/stats`)
        if (res && res.Enabled) {
          anyStats = true
          connected += Object.values(res.Stats || {}).filter((s) => s.IsConnected).length
        }
      } catch (e) { /* stats are optional */ }
    }
    fleetConnected.value = anyStats ? connected : null
  }
  loaded.value = true
}

// follow the sign-in state, not just the first mount: after logout (or login)
// the page can stay open, so switch between the public and the personal view live
watch(() => auth.IsAuthenticated, (signedIn) => {
  if (signedIn) {
    stopPublic()
    loadSignedIn()
  } else {
    startPublic()
  }
}, { immediate: true })

onUnmounted(stopPublic)

// --- your own devices ---
const myPeers = computed(() => profile.Peers || [])
const myConnected = computed(() => myPeers.value.filter((p) => profile.Statistics(p.Identifier).IsConnected).length)
const myTraffic = computed(() => {
  let rx = 0, tx = 0
  for (const p of myPeers.value) {
    const s = profile.Statistics(p.Identifier)
    rx += s.BytesReceived || 0
    tx += s.BytesTransmitted || 0
  }
  return { rx, tx }
})
const myRows = computed(() => myPeers.value.slice(0, 6).map((p) => {
  const s = profile.Statistics(p.Identifier)
  let state = 'offline'
  if (p.Disabled) state = 'disabled'
  else if (s.IsConnected) state = 'connected'
  return {
    id: p.Identifier,
    name: p.DisplayName || p.Identifier,
    ips: (p.Addresses || []).join(', '),
    iface: p.InterfaceIdentifier,
    state,
    handshake: s.LastHandshake ? new Date(s.LastHandshake).toLocaleString() : null,
  }
}))

// --- the whole server (admins) ---
const ifaceUp = computed(() => interfaces.All.filter((i) => !i.Disabled).length)
const peersEnabled = computed(() => interfaces.All.reduce((n, i) => n + (i.EnabledPeers || 0), 0))
const peersTotal = computed(() => interfaces.All.reduce((n, i) => n + (i.TotalPeers || 0), 0))
</script>

<template>
  <div class="page-header aa-home-head">
    <div>
      <h1>{{ $t('home.aa.headline', { company }) }}</h1>
      <p class="lead mb-0">{{ $t(auth.IsAuthenticated ? 'home.aa.abstract-in' : 'home.aa.abstract-out', { company }) }}</p>
    </div>
    <RouterLink v-if="auth.IsAuthenticated" :to="{ name: 'profile' }" class="btn btn-primary">
      <i class="fa-solid fa-download"></i> {{ $t('home.aa.my-configs') }}
    </RouterLink>
  </div>

  <!-- Status: not signed in (needs the fork's /public/status endpoint) -->
  <template v-if="!auth.IsAuthenticated && publicStatus">
    <div v-if="publicStatus.Announcement" class="alert alert-warning d-flex gap-2 align-items-start aa-announcement" role="status">
      <i class="fa-solid fa-bullhorn mt-1"></i>
      <span>{{ publicStatus.Announcement }}</span>
    </div>

    <div class="card mb-2">
      <div class="card-header d-flex justify-content-between align-items-center flex-wrap gap-2">
        <span>
          <span class="aa-status-dot" :class="{ down: !publicStatus.ServiceUp }"></span>
          {{ $t(publicStatus.ServiceUp ? 'home.aa.public-ok' : 'home.aa.public-down') }}
        </span>
        <span class="text-muted fw-normal small">{{ $t('home.aa.public-updated', { time: publicUpdated }) }}</span>
      </div>
      <div class="card-body d-flex flex-column gap-3">
        <div class="aa-stats">
          <div class="aa-stat">
            <div class="aa-stat-value" :class="publicStatus.ServiceUp ? 'green' : 'red'">{{ publicStatus.ServiceUp ? 'UP' : 'DOWN' }}</div>
            <div class="aa-stat-label">{{ $t('home.aa.public-service') }}</div>
          </div>
          <div class="aa-stat">
            <div class="aa-stat-value">{{ publicStatus.InterfacesUp }} / {{ publicStatus.InterfacesTotal }}</div>
            <div class="aa-stat-label">{{ $t('home.aa.public-interfaces') }}</div>
          </div>
          <div class="aa-stat">
            <div class="aa-stat-value" :class="{ green: publicStatus.PeersConnected > 0 }">{{ publicStatus.StatsEnabled ? publicStatus.PeersConnected : '–' }}</div>
            <div class="aa-stat-label">{{ $t('home.aa.public-connected') }}</div>
          </div>
          <div class="aa-stat">
            <div class="aa-stat-value">{{ publicUptime.n }} {{ $t('home.aa.unit-' + publicUptime.unit) }}</div>
            <div class="aa-stat-label">{{ $t('home.aa.public-uptime') }}</div>
          </div>
        </div>

        <div class="aa-stats">
          <div class="aa-stat">
            <div class="aa-stat-value aa-stat-traffic">
              <span :title="$t('home.aa.public-to-devices')"><i class="fa-solid fa-arrow-down fa-xs"></i> {{ humanFileSize(publicStatus.BytesToDevices) }}</span>
              <span :title="$t('home.aa.public-from-devices')"><i class="fa-solid fa-arrow-up fa-xs"></i> {{ humanFileSize(publicStatus.BytesFromDevice) }}</span>
            </div>
            <div class="aa-stat-label">{{ $t('home.aa.public-traffic') }}</div>
          </div>
          <div class="aa-stat">
            <div class="aa-stat-value aa-stat-mid">
              <template v-if="!lastActivity">–</template>
              <template v-else-if="lastActivity.now">{{ $t('home.aa.just-now') }}</template>
              <template v-else>{{ $t('home.aa.ago', { n: lastActivity.n, unit: $t('home.aa.unit-' + lastActivity.unit) }) }}</template>
            </div>
            <div class="aa-stat-label">{{ $t('home.aa.public-last-activity') }}</div>
          </div>
          <div class="aa-stat">
            <div class="aa-stat-value aa-stat-mid" :class="{ green: latency !== null && latency < 80 }">{{ latency === null ? '–' : latency + ' ms' }}</div>
            <div class="aa-stat-label">{{ $t('home.aa.public-latency') }}</div>
          </div>
        </div>

        <div class="aa-chart">
          <div class="aa-chart-head">
            <span class="fw-semibold">{{ $t('home.aa.chart-title') }}</span>
            <span class="text-muted small">{{ $t('home.aa.chart-peak', { n: publicStatus.PeakConnected }) }}</span>
          </div>
          <svg v-if="chart" viewBox="0 0 600 120" preserveAspectRatio="none" class="aa-chart-svg" role="img" :aria-label="$t('home.aa.chart-title')">
            <line x1="0" :y1="chart.peakY" x2="600" :y2="chart.peakY" class="aa-chart-grid" />
            <line x1="0" y1="119" x2="600" y2="119" class="aa-chart-grid" />
            <path :d="chart.area" class="aa-chart-area" />
            <path :d="chart.line" class="aa-chart-line" vector-effect="non-scaling-stroke" />
          </svg>
          <div v-else class="aa-chart-empty text-muted small">{{ $t('home.aa.chart-collecting') }}</div>
          <div v-if="chart" class="aa-chart-axis text-muted small">
            <span>{{ chart.full ? $t('home.aa.chart-24h-ago') : $t('home.aa.chart-since', { time: chart.from }) }}</span>
            <span>{{ $t('home.aa.chart-now') }}</span>
          </div>
        </div>
      </div>
    </div>
  </template>

  <!-- Status: signed in -->
  <template v-if="auth.IsAuthenticated">
    <div class="aa-stats">
      <div class="aa-stat">
        <div class="aa-stat-value">{{ myPeers.length }}</div>
        <div class="aa-stat-label">{{ $t('home.aa.stat-my-devices') }}</div>
      </div>
      <div class="aa-stat">
        <div class="aa-stat-value" :class="{ green: myConnected > 0 }">{{ profile.hasStatistics ? myConnected : '–' }}</div>
        <div class="aa-stat-label">{{ $t('home.aa.stat-connected') }}</div>
      </div>
      <div class="aa-stat">
        <div class="aa-stat-value aa-stat-traffic">
          <span><i class="fa-solid fa-arrow-down fa-xs"></i> {{ humanFileSize(myTraffic.rx) }}</span>
          <span><i class="fa-solid fa-arrow-up fa-xs"></i> {{ humanFileSize(myTraffic.tx) }}</span>
        </div>
        <div class="aa-stat-label">{{ $t('home.aa.stat-traffic') }}</div>
      </div>
    </div>

    <template v-if="auth.IsAdmin">
      <h2 class="aa-section-title">{{ $t('home.aa.server-headline') }}</h2>
      <div class="aa-stats">
        <RouterLink :to="{ name: 'interfaces' }" class="aa-stat aa-stat-link">
          <div class="aa-stat-value" :class="{ green: ifaceUp > 0 && ifaceUp === interfaces.Count }">{{ ifaceUp }} / {{ interfaces.Count }}</div>
          <div class="aa-stat-label">{{ $t('home.aa.stat-interfaces') }}</div>
        </RouterLink>
        <RouterLink :to="{ name: 'interfaces' }" class="aa-stat aa-stat-link">
          <div class="aa-stat-value">{{ peersEnabled }} / {{ peersTotal }}</div>
          <div class="aa-stat-label">{{ $t('home.aa.stat-peers') }}</div>
        </RouterLink>
        <RouterLink :to="{ name: 'interfaces' }" class="aa-stat aa-stat-link">
          <div class="aa-stat-value" :class="{ green: fleetConnected > 0 }">{{ fleetConnected === null ? '–' : fleetConnected }}</div>
          <div class="aa-stat-label">{{ $t('home.aa.stat-connected-all') }}</div>
        </RouterLink>
        <RouterLink :to="{ name: 'users' }" class="aa-stat aa-stat-link">
          <div class="aa-stat-value"><i class="fa-solid fa-users fa-xs"></i></div>
          <div class="aa-stat-label">{{ $t('home.admin.button-user') }}</div>
        </RouterLink>
      </div>
    </template>

    <div class="card mt-4">
      <div class="card-header d-flex justify-content-between align-items-center">
        <span>{{ $t('home.aa.devices-headline') }}</span>
        <RouterLink :to="{ name: 'profile' }" class="btn btn-sm btn-secondary">{{ $t('home.aa.devices-all') }}</RouterLink>
      </div>
      <div v-if="loaded && myRows.length === 0" class="card-body text-muted">{{ $t('home.aa.devices-none') }}</div>
      <div v-else class="table-responsive border-0 shadow-none mt-0">
        <table class="table">
          <thead>
            <tr>
              <th>{{ $t('interfaces.table-heading.name') }}</th>
              <th>{{ $t('interfaces.table-heading.ip') }}</th>
              <th>{{ $t('home.aa.devices-interface') }}</th>
              <th>{{ $t('interfaces.table-heading.status') }}</th>
              <th>{{ $t('home.aa.devices-handshake') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in myRows" :key="row.id">
              <td class="fw-semibold">{{ row.name }}</td>
              <td><span class="badge bg-light">{{ row.ips }}</span></td>
              <td class="text-muted">{{ row.iface }}</td>
              <td>
                <span v-if="row.state === 'connected'" class="badge bg-success aa-dot">{{ $t('interfaces.peer-connected') }}</span>
                <span v-else-if="row.state === 'disabled'" class="badge bg-danger aa-dot">{{ $t('home.aa.state-disabled') }}</span>
                <span v-else class="badge bg-secondary aa-dot aa-dot-plain">{{ $t('interfaces.peer-not-connected') }}</span>
              </td>
              <td class="text-muted">{{ row.handshake || '–' }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </template>

  <!-- Get connected: the WireGuard apps -->
  <h2 class="aa-section-title">{{ $t('home.aa.apps-headline') }}</h2>
  <div class="row g-3">
    <div class="col-lg-4">
      <div class="card h-100">
        <div class="card-header"><i class="fa-solid fa-laptop me-2"></i>{{ $t('home.aa.desktop-headline') }}</div>
        <div class="card-body d-flex flex-column">
          <p class="card-text">{{ $t('home.aa.desktop-content') }}</p>
          <div class="d-flex flex-wrap gap-2 mt-auto">
            <a class="btn btn-sm btn-secondary" href="https://download.wireguard.com/windows-client/wireguard-installer.exe" rel="noopener noreferrer"><i class="fa-brands fa-windows"></i> Windows</a>
            <a class="btn btn-sm btn-secondary" href="https://itunes.apple.com/us/app/wireguard/id1451685025?ls=1&mt=12" target="_blank" rel="noopener noreferrer"><i class="fa-brands fa-apple"></i> macOS</a>
            <a class="btn btn-sm btn-secondary" href="https://www.wireguard.com/install/" target="_blank" rel="noopener noreferrer"><i class="fa-brands fa-linux"></i> Linux</a>
          </div>
        </div>
      </div>
    </div>
    <div class="col-lg-4">
      <div class="card h-100">
        <div class="card-header"><i class="fa-solid fa-mobile-screen me-2"></i>{{ $t('home.aa.mobile-headline') }}</div>
        <div class="card-body d-flex flex-column">
          <p class="card-text">{{ $t('home.aa.mobile-content') }}</p>
          <div class="d-flex flex-wrap gap-2 mt-auto">
            <a class="btn btn-sm btn-secondary" href="https://itunes.apple.com/us/app/wireguard/id1441195209?ls=1&mt=8" target="_blank" rel="noopener noreferrer"><i class="fa-brands fa-apple"></i> iPhone / iPad</a>
            <a class="btn btn-sm btn-secondary" href="https://play.google.com/store/apps/details?id=com.wireguard.android" target="_blank" rel="noopener noreferrer"><i class="fa-brands fa-google-play"></i> Android</a>
          </div>
        </div>
      </div>
    </div>
    <div class="col-lg-4">
      <div class="card h-100">
        <div class="card-header"><i class="fa-solid fa-circle-check me-2"></i>{{ $t('home.aa.steps-headline') }}</div>
        <div class="card-body">
          <ol class="aa-steps">
            <li>{{ $t('home.aa.step-1', { company }) }}</li>
            <li>{{ $t('home.aa.step-2') }}</li>
            <li>{{ $t('home.aa.step-3') }}</li>
          </ol>
        </div>
      </div>
    </div>
  </div>
</template>

<style>
.aa-home-head { margin-bottom: 24px !important; display: flex; flex-wrap: wrap; gap: 16px; justify-content: space-between; align-items: flex-end; }
.aa-home-head .lead { max-width: 760px; }
.aa-section-title { font-size: 16px !important; margin: 28px 0 12px; }
.aa-stats { display: grid; grid-template-columns: repeat(auto-fit, minmax(190px, 1fr)); gap: 16px; }
.aa-stat {
  background: var(--aa-card); border: 1px solid var(--aa-border); border-radius: 10px;
  box-shadow: var(--aa-shadow); padding: 18px 20px; color: var(--aa-text);
}
a.aa-stat-link:hover { background: var(--aa-hover); color: var(--aa-text); }
.aa-stat-value { font-size: 28px; font-weight: 700; line-height: 1.2; }
.aa-stat-value.green { color: var(--aa-green-dark); }
.aa-stat-value.red { color: var(--aa-red); }
.aa-stat-mid { font-size: 20px; padding: 4px 0 1px; }
.aa-announcement { margin-bottom: 16px; font-weight: 500; white-space: pre-line; }
.aa-chart { border: 1px solid var(--aa-border); border-radius: 10px; padding: 14px 16px 10px; background: var(--aa-card); }
.aa-chart-head { display: flex; justify-content: space-between; align-items: baseline; gap: 10px; margin-bottom: 10px; flex-wrap: wrap; }
.aa-chart-svg { width: 100%; height: 120px; display: block; overflow: visible; }
.aa-chart-grid { stroke: var(--aa-border); stroke-width: 1; vector-effect: non-scaling-stroke; stroke-dasharray: 4 4; }
.aa-chart-area { fill: color-mix(in srgb, var(--aa-green) 16%, transparent); }
.aa-chart-line { fill: none; stroke: var(--aa-green); stroke-width: 2; stroke-linejoin: round; }
.aa-chart-axis { display: flex; justify-content: space-between; margin-top: 6px; }
.aa-chart-empty { height: 120px; display: grid; place-items: center; border: 1px dashed var(--aa-border); border-radius: 8px; }
.aa-status-dot { display: inline-block; width: 9px; height: 9px; border-radius: 50%; background: var(--aa-green); margin-right: 8px; vertical-align: 1px; box-shadow: 0 0 0 4px var(--aa-green-light); }
.aa-status-dot.down { background: var(--aa-red); box-shadow: 0 0 0 4px var(--aa-red-light); }
.aa-stat-traffic { font-size: 18px; display: flex; gap: 16px; flex-wrap: wrap; padding: 5px 0 2px; }
.aa-stat-label { color: var(--aa-muted); margin-top: 4px; }
.aa-dot::before { content: ""; display: inline-block; width: 7px; height: 7px; border-radius: 50%; background: currentColor; margin-right: 6px; vertical-align: 1px; }
.badge.bg-secondary.aa-dot-plain { font-family: inherit; font-weight: 600; color: var(--aa-muted) !important; }
@media (max-width: 600px) { .aa-stats { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; } .aa-stat { padding: 14px; } .aa-stat-value { font-size: 22px; } }
.aa-steps { margin: 0; padding-left: 1.2rem; display: flex; flex-direction: column; gap: 8px; }
.card .table-responsive.border-0 { border: 0; border-radius: 0; box-shadow: none; margin: 0 !important; }
</style>
