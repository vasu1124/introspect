// Health check endpoints
const HEALTHZ_URL = '/healthz';
const HEALTHZR_URL = '/healthzr';

// State tracking
let allLogs = [];
let currentFilter = 'all'; // 'all', 'liveness', 'readiness', 'errors'
let searchQuery = '';
let autoScroll = true;
let ws = null;
let reconnectTimer = null;

// UI update for liveness
function updateLivenessUI(alive, statusCode) {
  const statusEl = document.getElementById('liveness-indicator');
  const textEl = document.getElementById('liveness-text');
  const codeEl = document.getElementById('liveness-code-badge');
  const switchEl = document.getElementById('liveness-switch');
  
  if (statusEl && textEl && codeEl && switchEl) {
    if (alive) {
      statusEl.className = 'w-3.5 h-3.5 rounded-full bg-green-500 animate-pulse';
      textEl.className = 'text-sm font-semibold text-green-400';
      textEl.textContent = 'Alive';
      codeEl.textContent = statusCode || 200;
      codeEl.className = 'px-2 py-0.5 text-xs font-mono bg-green-500/20 text-green-300 border border-green-500/30 rounded-lg';
      switchEl.checked = true;
    } else {
      statusEl.className = 'w-3.5 h-3.5 rounded-full bg-red-500';
      textEl.className = 'text-sm font-semibold text-red-400';
      textEl.textContent = 'Dead';
      codeEl.textContent = statusCode || 500;
      codeEl.className = 'px-2 py-0.5 text-xs font-mono bg-red-500/20 text-red-300 border border-red-500/30 rounded-lg';
      switchEl.checked = false;
    }
  }
}

// UI update for readiness
function updateReadinessUI(ready, statusCode) {
  const statusEl = document.getElementById('readiness-indicator');
  const textEl = document.getElementById('readiness-text');
  const codeEl = document.getElementById('readiness-code-badge');
  const switchEl = document.getElementById('readiness-switch');
  
  if (statusEl && textEl && codeEl && switchEl) {
    if (ready) {
      statusEl.className = 'w-3.5 h-3.5 rounded-full bg-emerald-500 animate-pulse';
      textEl.className = 'text-sm font-semibold text-emerald-400';
      textEl.textContent = 'Ready';
      codeEl.textContent = statusCode || 200;
      codeEl.className = 'px-2 py-0.5 text-xs font-mono bg-emerald-500/20 text-emerald-300 border border-emerald-500/30 rounded-lg';
      switchEl.checked = true;
    } else {
      statusEl.className = 'w-3.5 h-3.5 rounded-full bg-red-500';
      textEl.className = 'text-sm font-semibold text-red-400';
      textEl.textContent = 'Not Ready';
      codeEl.textContent = statusCode || 503;
      codeEl.className = 'px-2 py-0.5 text-xs font-mono bg-red-500/20 text-red-300 border border-red-500/30 rounded-lg';
      switchEl.checked = false;
    }
  }
}

// Update WebSocket connection badge
function updateWsBadge(status) {
  const badge = document.getElementById('wsStatusBadge');
  const dot = document.getElementById('wsStatusDot');
  const text = document.getElementById('wsStatusText');
  if (!badge || !dot || !text) return;

  if (status === 'connected') {
    badge.className = 'inline-flex items-center px-3 py-1 rounded-full text-xs font-medium bg-green-500/20 text-green-300 border border-green-500/30';
    dot.className = 'w-2 h-2 mr-2 rounded-full bg-green-400 animate-pulse';
    text.textContent = 'Live Feed Connected';
  } else if (status === 'connecting') {
    badge.className = 'inline-flex items-center px-3 py-1 rounded-full text-xs font-medium bg-amber-500/20 text-amber-300 border border-amber-500/30';
    dot.className = 'w-2 h-2 mr-2 rounded-full bg-amber-400 animate-pulse';
    text.textContent = 'Connecting WebSocket...';
  } else {
    badge.className = 'inline-flex items-center px-3 py-1 rounded-full text-xs font-medium bg-red-500/20 text-red-300 border border-red-500/30';
    dot.className = 'w-2 h-2 mr-2 rounded-full bg-red-400';
    text.textContent = 'Feed Disconnected';
  }
}

// Send health probe requests
async function sendHealthRequest(url, action) {
  try {
    const query = action ? `?${action}` : '';
    const response = await fetch(`${url}${query}`, { method: 'GET' });
    // Probe events arrive over the WebSocket log feed; timers replay them there.
    return { ok: response.ok, status: response.status };
  } catch (err) {
    console.error('Health request failed:', err);
    return { ok: false, status: 0, error: err.message };
  }
}

// Toggle switches
async function toggleLiveness() {
  const switchEl = document.getElementById('liveness-switch');
  const action = switchEl.checked ? 'live' : 'die';
  switchEl.disabled = true;
  const result = await sendHealthRequest(HEALTHZ_URL, action);
  if (result.ok) {
    updateLivenessUI(switchEl.checked, result.status);
  } else {
    switchEl.checked = !switchEl.checked;
  }
  switchEl.disabled = false;
}

async function toggleReadiness() {
  const switchEl = document.getElementById('readiness-switch');
  const action = switchEl.checked ? 'live' : 'die';
  switchEl.disabled = true;
  const result = await sendHealthRequest(HEALTHZR_URL, action);
  if (result.ok) {
    updateReadinessUI(switchEl.checked, result.status);
  } else {
    switchEl.checked = !switchEl.checked;
  }
  switchEl.disabled = false;
}

// Connect WebSocket feed
function connectWebSocket() {
  if (reconnectTimer) {
    clearTimeout(reconnectTimer);
    reconnectTimer = null;
  }

  const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
  const wsUrl = `${protocol}//${window.location.host}/healthzws`;

  updateWsBadge('connecting');

  try {
    ws = new WebSocket(wsUrl);

    ws.onopen = () => {
      updateWsBadge('connected');
    };

    ws.onmessage = (evt) => {
      try {
        const msg = JSON.parse(evt.data);
        handleWsMessage(msg);
      } catch (err) {
        console.error('Error parsing WebSocket message:', err);
      }
    };

    ws.onclose = () => {
      updateWsBadge('disconnected');
      reconnectTimer = setTimeout(connectWebSocket, 3000);
    };

    ws.onerror = () => {
      updateWsBadge('disconnected');
    };
  } catch (err) {
    console.error('WebSocket connection attempt error:', err);
    updateWsBadge('disconnected');
    reconnectTimer = setTimeout(connectWebSocket, 3000);
  }
}

// Handle incoming WebSocket payload
function handleWsMessage(msg) {
  if (msg.type === 'init') {
    allLogs = msg.logs || [];
    renderLogs();
    if (msg.livenessStatus) updateLivenessUI(msg.livenessStatus === 200, msg.livenessStatus);
    if (msg.readinessStatus) updateReadinessUI(msg.readinessStatus === 200, msg.readinessStatus);
    if (msg.probeConfig) applyProbeConfig(msg.probeConfig);
    reseedTimerAnchors();
  } else if (msg.type === 'log' && msg.log) {
    allLogs.push(msg.log);
    if (allLogs.length > 150) {
      allLogs.shift();
    }
    renderLogs();
    if (msg.livenessStatus) updateLivenessUI(msg.livenessStatus === 200, msg.livenessStatus);
    if (msg.readinessStatus) updateReadinessUI(msg.readinessStatus === 200, msg.readinessStatus);
    // Sync the probe timers with the actual probe event
    handleProbeEvent(msg.log);
  }
}

// Filter and render logs to DOM
function renderLogs() {
  const container = document.getElementById('logs-container');
  const emptyEl = document.getElementById('logs-empty');
  const countBadge = document.getElementById('log-count-badge');
  if (!container) return;

  const filtered = allLogs.filter((log) => {
    // Probe type filter
    if (currentFilter === 'liveness' && log.type !== 'liveness') return false;
    if (currentFilter === 'readiness' && log.type !== 'readiness') return false;
    if (currentFilter === 'errors' && log.status < 400 && log.level !== 'ERROR') return false;

    // Search query
    if (searchQuery) {
      const q = searchQuery.toLowerCase();
      const target = `${log.timestamp} ${log.probe} ${log.path} ${log.status} ${log.statusText} ${log.remoteIp} ${log.userAgent} ${log.message} ${log.level}`.toLowerCase();
      if (!target.includes(q)) return false;
    }
    return true;
  });

  if (countBadge) {
    countBadge.textContent = `${filtered.length} of ${allLogs.length} logs`;
  }

  if (filtered.length === 0) {
    if (emptyEl) emptyEl.style.display = 'flex';
    // Remove existing rows except empty element
    const rows = container.querySelectorAll('.log-entry-row');
    rows.forEach(r => r.remove());
    return;
  }

  if (emptyEl) emptyEl.style.display = 'none';

  // Build rows HTML
  const rowsHTML = filtered.map(log => {
    const isError = log.status >= 500 || log.level === 'ERROR';
    const isWarn = log.status >= 400 && log.status < 500;
    
    // Status Badge
    let statusClass = 'bg-green-500/20 text-green-300 border-green-500/30';
    if (isError) statusClass = 'bg-red-500/20 text-red-300 border-red-500/30';
    else if (isWarn) statusClass = 'bg-amber-500/20 text-amber-300 border-amber-500/30';

    // Probe Badge
    const isLive = log.type === 'liveness';
    const probeClass = isLive ? 'bg-green-950/80 text-green-400 border-green-700/50' : 'bg-teal-950/80 text-teal-300 border-teal-700/50';
    const probeText = isLive ? 'LIVENESS' : 'READINESS';

    // Source / UserAgent pill
    const isKube = (log.userAgent || '').includes('kube-probe');
    const sourceClass = isKube ? 'bg-blue-500/20 text-blue-300 border-blue-500/30' : 'bg-gray-800/80 text-gray-400 border-gray-700';
    const sourceLabel = isKube ? 'kubelet probe' : (hostOf(log.remoteIp) || 'client');

    return `
      <div class="log-entry-row py-1.5 px-2.5 rounded hover:bg-gray-900/80 transition flex flex-wrap items-center gap-x-2.5 gap-y-1 text-xs">
        <span class="text-gray-500 font-mono text-[11px] select-none">${log.timestamp || ''}</span>
        <span class="px-1.5 py-0.5 rounded text-[10px] font-bold border ${probeClass}">${probeText}</span>
        <span class="px-1.5 py-0.5 rounded text-[10px] font-mono border ${statusClass}">${log.status} ${log.statusText || ''}</span>
        <span class="px-1.5 py-0.5 rounded text-[10px] font-sans border ${sourceClass}" title="${escapeHtml(log.userAgent || '')}">${sourceLabel}</span>
        ${log.duration ? `<span class="text-gray-500 text-[11px]">${log.duration}</span>` : ''}
        <span class="text-gray-200 font-mono flex-1 break-all">${escapeHtml(log.message || '')}</span>
      </div>
    `;
  }).join('');

  // Update container preserving emptyEl element
  const currentRows = container.querySelectorAll('.log-entry-row');
  currentRows.forEach(r => r.remove());
  container.insertAdjacentHTML('beforeend', rowsHTML);

  // Auto-scroll if enabled
  if (autoScroll) {
    container.scrollTop = container.scrollHeight;
  }
}

// hostOf strips the port from a "host:port" address.
// IPv6 addresses contain colons themselves and come in brackets: "[::1]:4321" -> "::1".
function hostOf(addr) {
  if (!addr) return '';
  if (addr.startsWith('[')) return addr.slice(1, addr.indexOf(']'));
  const colon = addr.lastIndexOf(':');
  return colon > 0 ? addr.slice(0, colon) : addr;
}

function escapeHtml(str) {
  if (!str) return '';
  return str.replace(/[&<>"']/g, function(m) {
    switch (m) {
      case '&': return '&amp;';
      case '<': return '&lt;';
      case '>': return '&gt;';
      case '"': return '&quot;';
      case "'": return '&#039;';
      default: return m;
    }
  });
}

// ---------------------------------------------------------------------------
// Probe Timers — synced with actual probe events from the log feed
// Threshold values mirror kubernetes/introspect/deployment.yaml
// ---------------------------------------------------------------------------
// Parse a Go-style duration string like "185\u00b5s", "2.1ms", "1.02s" to ms.
function parseDurationMs(d) {
  if (!d) return null;
  const m = /^([\d.]+)(ns|us|\u00b5s|ms|s|m)$/.exec(String(d).trim());
  if (!m) return null;
  const v = parseFloat(m[1]);
  switch (m[2]) {
    case 'ns': return v / 1e6;
    case 'us':
    case '\u00b5s': return v / 1e3;
    case 'ms': return v;
    case 's': return v * 1e3;
    case 'm': return v * 60e3;
    default: return null;
  }
}

function fmtLatencyHuman(ms) {
  if (ms === null || ms === undefined || isNaN(ms)) return 'unknown';
  if (ms < 1) return '<1ms';
  if (ms < 1000) return `${Math.round(ms)}ms`;
  return `${(ms / 1000).toFixed(2)}s`;
}

function fmtClock(ts) {
  const d = new Date(ts);
  const p = (n, l) => String(n).padStart(l || 2, '0');
  return `${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}.${p(d.getMilliseconds(), 3)}`;
}

// Parameters are delivered by the server via the WebSocket "init" message
// (read from the pod manifest). These are display defaults matching
// kubernetes/introspect/deployment.yaml until the init payload arrives.
const PROBE_CONFIG = {
  liveness:  { periodSeconds: 20, timeoutSeconds: 1, failureThreshold: 3 },
  readiness: { periodSeconds: 20, timeoutSeconds: 1, failureThreshold: 2 }
};

function periodMs(key)  { return PROBE_CONFIG[key].periodSeconds * 1000; }
function timeoutMs(key) { return PROBE_CONFIG[key].timeoutSeconds * 1000; }
// Staleness: after one full period + its timeout without any probe event we
// consider the anchor lost, reset the failure counter (a restarted container
// starts at 0), and go back to the "waiting" state.
function staleMs(key)   { return periodMs(key) + timeoutMs(key); }

const timerState = {
  liveness:  { lastEventAt: null, consecutiveFailures: null, lastHint: '', timeoutAnim: null, breached: false },
  readiness: { lastEventAt: null, consecutiveFailures: null, lastHint: '', timeoutAnim: null, breached: false }
};

const timerEls = {};
timerEls.liveness  = { periodBar: null, periodLabel: null, timeoutBar: null, timeoutLabel: null, failuresLabel: null, pips: [], stateBadge: null, hint: null };
timerEls.readiness = { periodBar: null, periodLabel: null, timeoutBar: null, timeoutLabel: null, failuresLabel: null, pips: [], stateBadge: null, hint: null };

function initTimerElements() {
  ['liveness', 'readiness'].forEach(k => {
    timerEls[k].periodBar      = document.getElementById(`timer-${k}-period-bar`);
    timerEls[k].periodLabel    = document.getElementById(`timer-${k}-period-label`);
    timerEls[k].timeoutBar     = document.getElementById(`timer-${k}-timeout-bar`);
    timerEls[k].timeoutLabel   = document.getElementById(`timer-${k}-timeout-label`);
    timerEls[k].failuresLabel  = document.getElementById(`timer-${k}-failures-label`);
    timerEls[k].pipsContainer  = document.getElementById(`timer-${k}-pips`);
    timerEls[k].pips           = timerEls[k].pipsContainer ? timerEls[k].pipsContainer.querySelectorAll('.timer-pip') : [];
    timerEls[k].stateBadge     = document.getElementById(`timer-${k}-state`);
    timerEls[k].hint           = document.getElementById(`timer-${k}-hint`);
    timerEls[k].periodVal      = document.getElementById(`timer-${k}-period-val`);
    timerEls[k].timeoutVal     = document.getElementById(`timer-${k}-timeout-val`);
    timerEls[k].thresholdVal   = document.getElementById(`timer-${k}-threshold-val`);
    timerEls[k].periodTxt      = document.getElementById(`timer-${k}-period-txt`);
    timerEls[k].timeoutTxt     = document.getElementById(`timer-${k}-timeout-txt`);
  });
}

// Apply probe timing received from the server (read out of the pod manifest).
// Rebuilds the failure pips when failureThreshold changes and refreshes all
// static labels so everything on the page reflects the manifest values.
function applyProbeConfig(pc) {
  if (!pc) return;
  ['liveness', 'readiness'].forEach(key => {
    const src = pc[key];
    if (!src) return;
    const next = {
      periodSeconds:    src.periodSeconds    || PROBE_CONFIG[key].periodSeconds,
      timeoutSeconds:   src.timeoutSeconds   || PROBE_CONFIG[key].timeoutSeconds,
      failureThreshold: src.failureThreshold || PROBE_CONFIG[key].failureThreshold
    };
    PROBE_CONFIG[key] = next;

    const els = timerEls[key];
    if (els.periodVal)    els.periodVal.textContent    = `${next.periodSeconds}s`;
    if (els.timeoutVal)   els.timeoutVal.textContent   = `${next.timeoutSeconds}s`;
    if (els.thresholdVal) els.thresholdVal.textContent = `${next.failureThreshold}`;
    if (els.periodTxt)    els.periodTxt.textContent    = `${next.periodSeconds}s`;
    if (els.timeoutTxt)   els.timeoutTxt.textContent   = `${next.timeoutSeconds}s`;

    // updateFailurePips rebuilds the pip row when the threshold changed
    updateFailurePips(key);
    // Force re-render of labels/hints that embed config values
    timerState[key].lastHint = '';
  });

  const srcEl = document.getElementById('probe-config-source');
  if (srcEl) {
    if (pc.source === 'pod') {
      srcEl.textContent = 'source: pod manifest';
      srcEl.className = 'font-semibold text-green-300';
    } else {
      srcEl.textContent = 'source: fallback defaults (pod manifest unavailable)';
      srcEl.className = 'font-semibold text-amber-300';
    }
  }

  // Fill the configuration reference widget with the actual manifest content
  const yamlEl = document.getElementById('probe-config-yaml');
  if (yamlEl && pc.yaml) {
    yamlEl.textContent = pc.yaml;
  }
  const metaEl = document.getElementById('probe-ref-meta');
  if (metaEl) {
    if (pc.source === 'pod') {
      metaEl.textContent = `live from pod ${pc.podName || '?'} \u00b7 ns ${pc.namespace || '?'} \u00b7 container ${pc.container || '?'}`;
      metaEl.className = 'text-xs font-mono text-green-300';
    } else {
      metaEl.textContent = 'fallback defaults \u2014 pod manifest unavailable (running outside a cluster?)';
      metaEl.className = 'text-xs font-mono text-amber-300';
    }
  }
}

// Re-seed the timer anchors from the current log buffer (e.g. after a
// WebSocket (re)connect init snapshot). Only sets anchors that are missing.
function reseedTimerAnchors() {
  let any = false;
  ['liveness', 'readiness'].forEach(key => {
    if (timerState[key].lastEventAt !== null) return;
    for (let i = allLogs.length - 1; i >= 0; i--) {
      const l = allLogs[i];
      if (l && l.method && l.method !== 'LOG' && l.type === key) {
        timerState[key].lastEventAt = Date.now();
        any = true;
        break;
      }
    }
  });
  if (any) tickProbeTimers(Date.now());
}

// Entry point from the WebSocket log feed: a real probe request was just
// handled by the pod. Anchors the cycle, replays the timeout window, and
// updates the consecutive-failure counter exactly like the kubelet does.
function handleProbeEvent(log) {
  if (!log || !log.method || log.method === 'LOG') return;
  const key = log.type === 'readiness' ? 'readiness' : (log.type === 'liveness' ? 'liveness' : null);
  if (!key) return;

  const cfg = PROBE_CONFIG[key];
  const st = timerState[key];
  const now = Date.now();
  const latencyMs = parseDurationMs(log.duration);
  const failed = log.status >= 400;
  const wasFailing = (st.consecutiveFailures || 0) > 0;

  st.lastEventAt = now;
  if (st.consecutiveFailures === null) st.consecutiveFailures = 0;

  if (failed) {
    st.consecutiveFailures++;
    st.breached = st.consecutiveFailures >= cfg.failureThreshold;
  } else {
    st.consecutiveFailures = 0;
    st.breached = false;
  }

  updateFailurePips(key);

  const source = (log.userAgent || '').includes('kube-probe') ? 'kubelet' : (hostOf(log.remoteIp) || 'client');
  const latencyTxt = latencyMs !== null ? fmtLatencyHuman(latencyMs) : 'unknown';
  const clock = fmtClock(now);

  if (failed) {
    setStateBadge(key, st.breached ? 'breached' : 'failing');
    if (st.breached) {
      setTimerHint(key,
        key === 'liveness'
          ? `${clock} \u00b7 probe from ${source} returned ${log.status} \u2014 failure threshold ${cfg.failureThreshold}/${cfg.failureThreshold} reached: kubelet RESTARTS the container. The counter then resets to 0.`
          : `${clock} \u00b7 probe from ${source} returned ${log.status} \u2014 failure threshold ${cfg.failureThreshold}/${cfg.failureThreshold} reached: pod is REMOVED from Service endpoints until probes pass again.`);
    } else {
      const consequence = key === 'liveness'
        ? 'if this repeats ' + (cfg.failureThreshold - st.consecutiveFailures) + ' more time(s) in a row, the container is restarted.'
        : 'if this repeats ' + (cfg.failureThreshold - st.consecutiveFailures) + ' more time(s) in a row, the pod is removed from Service endpoints.';
      setTimerHint(key,
        `${clock} \u00b7 probe from ${source} returned ${log.status} ${log.statusText || ''} after ${latencyTxt} \u2014 consecutive failure ${st.consecutiveFailures}/${cfg.failureThreshold}; ${consequence}`);
    }
  } else {
    setStateBadge(key, 'ok');
    setTimerHint(key, wasFailing
      ? `${clock} \u00b7 probe from ${source} answered ${log.status} OK in ${latencyTxt} \u2014 consecutive failure counter reset 0/${cfg.failureThreshold}.` + (key === 'readiness' ? ' The pod re-joins Service endpoints.' : '')
      : `${clock} \u00b7 probe from ${source} answered ${log.status} OK in ${latencyTxt}, within the ${cfg.timeoutSeconds}s timeout \u2014 failure counter already 0.`);
  }

  // Replay the observed response window on the timeout bar. Latencies far
  // below the rAF frame budget get a brief minimum playback so it is visible.
  playTimeoutReplay(key, latencyMs);
}

function playTimeoutReplay(key, latencyMs) {
  const st = timerState[key];
  if (st.timeoutAnim && st.timeoutAnim.raf) cancelAnimationFrame(st.timeoutAnim.raf);
  const duration = (latencyMs !== null && latencyMs > 40) ? latencyMs : 300;
  st.timeoutAnim = { start: performance.now(), duration: duration, raf: null };
  const step = (t) => {
    const a = timerState[key].timeoutAnim;
    if (!a) return;
    updateTimeoutReplayUI(key, t);
    if (t - a.start < a.duration) {
      a.raf = requestAnimationFrame(step);
    } else {
      a.raf = null;
    }
  };
  st.timeoutAnim.raf = requestAnimationFrame(step);
}

function updateTimeoutReplayUI(key, t) {
  const cfg = PROBE_CONFIG[key];
  const st = timerState[key];
  const els = timerEls[key];
  const a = st.timeoutAnim;
  if (!a) return;
  const limitMs = timeoutMs(key);
  const elapsed = Math.max(0, t - a.start);
  const fraction = Math.min(1, a.duration > 0 ? elapsed / a.duration : 1);
  const respondedMs = fraction * a.duration;
  // Countdown (right \u2192 left): remaining share of the timeout window.
  const pctLeft = Math.max(0, Math.min(100, 100 * (1 - respondedMs / limitMs)));
  const leftMs = Math.max(0, limitMs - respondedMs);

  if (els.timeoutBar) {
    els.timeoutBar.style.width = `${pctLeft}%`;
    els.timeoutBar.classList.remove('opacity-40');
  }
  if (els.timeoutLabel) {
    if (fraction < 1) {
      els.timeoutLabel.textContent = `probe in flight\u2026 responded after ${fmtLatencyHuman(respondedMs)} \u2014 ${fmtLatencyHuman(leftMs)} of ${cfg.timeoutSeconds}s left`;
      els.timeoutLabel.className = 'font-mono text-amber-300';
    } else {
      els.timeoutLabel.textContent = `response arrived in ${fmtLatencyHuman(a.duration)}, ${fmtLatencyHuman(leftMs)} of the ${cfg.timeoutSeconds}s window left \u2014 window closed`;
      els.timeoutLabel.className = 'font-mono text-gray-400';
    }
  }
}

function setTimerHint(key, text) {
  const st = timerState[key];
  if (st.lastHint === text) return;
  st.lastHint = text;
  const el = timerEls[key].hint;
  if (el) el.textContent = text;
}

function setStateBadge(key, mode) {
  const el = timerEls[key].stateBadge;
  if (!el) return;
  const base = 'px-2.5 py-1 text-[11px] font-semibold uppercase tracking-wide rounded-lg border ';
  if (mode === 'ok') {
    el.className = base + (key === 'liveness'
      ? 'bg-green-500/10 text-green-300 border-green-500/30'
      : 'bg-emerald-500/10 text-emerald-300 border-emerald-500/30');
    el.textContent = key === 'liveness' ? 'alive' : 'ready';
  } else if (mode === 'failing') {
    el.className = base + 'bg-amber-500/10 text-amber-300 border-amber-500/30';
    el.textContent = 'failing';
  } else {
    el.className = base + 'bg-red-500/10 text-red-300 border-red-500/30';
    el.textContent = key === 'liveness' ? 'dead' : 'unready';
  }
}

function updateFailurePips(key) {
  const cfg = PROBE_CONFIG[key];
  const st = timerState[key];
  const els = timerEls[key];
  if (els.failuresLabel) {
    if (st.consecutiveFailures === null) {
      els.failuresLabel.textContent = `\u2014 / ${cfg.failureThreshold}`;
    } else {
      els.failuresLabel.textContent = `${st.consecutiveFailures} / ${cfg.failureThreshold}`;
    }
  }
  // Keep the number of pips in sync with failureThreshold (starts from the
  // static markup, corrected here whenever a manifest config arrives).
  if (els.pipsContainer && els.pips.length !== cfg.failureThreshold) {
    els.pipsContainer.innerHTML = '';
    for (let i = 0; i < cfg.failureThreshold; i++) {
      const pip = document.createElement('span');
      pip.className = 'timer-pip h-3 flex-1 rounded-full bg-gray-800 border border-gray-700 transition-colors duration-300';
      els.pipsContainer.appendChild(pip);
    }
    els.pips = els.pipsContainer.querySelectorAll('.timer-pip');
  }
  els.pips.forEach((pip, i) => {
    if (st.consecutiveFailures !== null && i < st.consecutiveFailures) {
      pip.className = 'timer-pip h-3 flex-1 rounded-full bg-red-500 border border-red-500 transition-colors duration-300';
    } else {
      pip.className = 'timer-pip h-3 flex-1 rounded-full bg-gray-800 border border-gray-700 transition-colors duration-300';
    }
  });
}

// Per-frame render: period bar counting down from the last observed probe
// event, staleness detection, and in-flight timeout replays.
function tickProbeTimers(now) {
  ['liveness', 'readiness'].forEach(key => {
    const st = timerState[key];
    const els = timerEls[key];
    const period = periodMs(key);

    // Keep an in-flight timeout replay on the 60fps main loop.
    if (st.timeoutAnim && st.timeoutAnim.raf) {
      updateTimeoutReplayUI(key, now);
    }

    if (st.lastEventAt === null) {
      if (els.periodBar) els.periodBar.style.width = '0%';
      if (els.periodLabel) {
        els.periodLabel.textContent = 'waiting for first probe\u2026';
        els.periodLabel.className = 'font-mono text-gray-400';
      }
      return;
    }

    const elapsed = now - st.lastEventAt;

    if (elapsed > staleMs(key)) {
      // No events for ~one full period + timeout: the anchor is lost
      // (container restarted, web UI not receiving probes, etc.).
      st.lastEventAt = null;
      st.consecutiveFailures = null;
      st.breached = false;
      if (st.timeoutAnim && st.timeoutAnim.raf) {
        cancelAnimationFrame(st.timeoutAnim.raf);
        st.timeoutAnim = { start: 0, duration: 0, raf: null };
      }
      if (els.timeoutBar) {
        els.timeoutBar.style.width = '0%';
        els.timeoutBar.classList.add('opacity-40');
      }
      if (els.timeoutLabel) {
        els.timeoutLabel.textContent = 'no probe observed yet';
        els.timeoutLabel.className = 'font-mono text-gray-400';
      }
      updateFailurePips(key);
      setStateBadge(key, 'ok');
      const elapsedSec = (elapsed / 1000).toFixed(0);
      setTimerHint(key,
        `No probe events for ${elapsedSec}s (~one full period) \u2014 the timer anchor was lost. If kubelet probes stopped, the container was likely restarted; the failure counter restarts at 0. Waiting for new events\u2026`);
      if (els.periodBar) els.periodBar.style.width = '0%';
      if (els.periodLabel) {
        els.periodLabel.textContent = 'waiting for first probe\u2026';
        els.periodLabel.className = 'font-mono text-gray-400';
      }
      return;
    }

    // Countdown (right \u2192 left): full bar right after a probe event,
    // empty when the next probe is due.
    const remainPct = Math.max(0, Math.min(100, 100 * (1 - elapsed / period)));
    if (els.periodBar) els.periodBar.style.width = `${remainPct}%`;
    if (els.periodLabel) {
      if (elapsed <= period) {
        const remaining = (period - elapsed) / 1000;
        els.periodLabel.textContent = `next probe expected in ${remaining.toFixed(1)}s`;
        els.periodLabel.className = 'font-mono text-gray-400';
      } else {
        const overdue = ((elapsed - period) / 1000).toFixed(1);
        els.periodLabel.textContent = `probe overdue by ${overdue}s`;
        els.periodLabel.className = 'font-mono text-amber-300';
      }
    }
  });
}

// Event Listeners setup
document.addEventListener('DOMContentLoaded', () => {
  // Connect WebSocket
  connectWebSocket();

  // Initialize the probe timers, seed anchors from recent log events, and
  // start a low-frequency refresh loop (timeout replays run at 60fps on top).
  initTimerElements();
  ['liveness', 'readiness'].forEach(key => {
    for (let i = allLogs.length - 1; i >= 0; i--) {
      const l = allLogs[i];
      if (l && l.method && l.method !== 'LOG' && l.type === key) {
        timerState[key].lastEventAt = Date.now(); // anchor; failure replay starts below
        break;
      }
    }
    updateFailurePips(key);
  });
  setInterval(() => tickProbeTimers(Date.now()), 250);
  tickProbeTimers(Date.now());

  // Switch event listeners
  const lSwitch = document.getElementById('liveness-switch');
  if (lSwitch) lSwitch.addEventListener('change', toggleLiveness);

  const rSwitch = document.getElementById('readiness-switch');
  if (rSwitch) rSwitch.addEventListener('change', toggleReadiness);

  // Quick probe buttons
  const qpLive = document.getElementById('quick-probe-liveness');
  if (qpLive) {
    qpLive.addEventListener('click', async () => {
      qpLive.disabled = true;
      await sendHealthRequest(HEALTHZ_URL, '');
      setTimeout(() => { qpLive.disabled = false; }, 300);
    });
  }

  const qpReady = document.getElementById('quick-probe-readiness');
  if (qpReady) {
    qpReady.addEventListener('click', async () => {
      qpReady.disabled = true;
      await sendHealthRequest(HEALTHZR_URL, '');
      setTimeout(() => { qpReady.disabled = false; }, 300);
    });
  }

  // Filter Buttons
  const filterTabs = {
    'filter-all': 'all',
    'filter-liveness': 'liveness',
    'filter-readiness': 'readiness',
    'filter-errors': 'errors'
  };

  Object.entries(filterTabs).forEach(([btnId, filterVal]) => {
    const btn = document.getElementById(btnId);
    if (btn) {
      btn.addEventListener('click', () => {
        currentFilter = filterVal;
        document.querySelectorAll('.filter-tab').forEach(b => {
          b.className = 'filter-tab px-3 py-1.5 rounded-lg text-gray-400 hover:text-white transition';
        });
        btn.className = 'filter-tab px-3 py-1.5 rounded-lg text-white bg-primary-600 shadow transition';
        renderLogs();
      });
    }
  });

  // Search filter
  const searchInput = document.getElementById('log-search-input');
  if (searchInput) {
    searchInput.addEventListener('input', (e) => {
      searchQuery = e.target.value.trim();
      renderLogs();
    });
  }

  // Auto-scroll toggle
  const autoScrollBtn = document.getElementById('toggle-autoscroll');
  const autoScrollDot = document.getElementById('autoscroll-dot');
  const autoScrollText = document.getElementById('autoscroll-text');
  if (autoScrollBtn) {
    autoScrollBtn.addEventListener('click', () => {
      autoScroll = !autoScroll;
      if (autoScroll) {
        autoScrollDot.className = 'w-2 h-2 rounded-full bg-green-400';
        autoScrollText.textContent = 'ON';
        const container = document.getElementById('logs-container');
        if (container) container.scrollTop = container.scrollHeight;
      } else {
        autoScrollDot.className = 'w-2 h-2 rounded-full bg-gray-500';
        autoScrollText.textContent = 'OFF';
      }
    });
  }

  // Clear feed
  const clearBtn = document.getElementById('clear-logs-btn');
  if (clearBtn) {
    clearBtn.addEventListener('click', () => {
      allLogs = [];
      renderLogs();
    });
  }
});
