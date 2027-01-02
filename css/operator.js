// Page script of /operator (tmpl/operator.html).
// The server sends its complete state over a WebSocket after every change
// (see pkg/operator/state.go). Buttons only send requests; what they changed
// comes back over the WebSocket, just like changes made with kubectl.

const HIGHLIGHT_MS = 4000; // how long a change stays highlighted in the table

// Colours keys, values and comments of some YAML. Returns HTML.
function highlightYaml(text) {
  const escape = s => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
  return text.split('\n').map(line => {
    if (/^\s*#/.test(line)) {
      return `<span class="text-gray-500">${escape(line)}</span>`;
    }
    const m = line.match(/^(\s*(?:- )*)([\w./-]+:)(\s.*)?$/);
    if (!m) {
      return `<span class="text-green-300">${escape(line)}</span>`;
    }
    return `${m[1]}<span class="text-blue-300">${escape(m[2])}</span>` +
      `<span class="text-green-300">${escape(m[3] || '')}</span>`;
  }).join('\n');
}

// A <textarea> with invisible text on top of a coloured copy of that text.
Vue.component('yaml-editor', {
  props: ['value', 'label', 'height'],
  data() {
    return { left: 0, top: 0 };
  },
  computed: {
    html() {
      return highlightYaml(this.value);
    },
    editorStyle() {
      return { height: this.height, color: 'transparent', background: 'transparent', border: 0, caretColor: '#38bdf8' };
    },
    copyStyle() {
      return { transform: `translate(${-this.left}px, ${-this.top}px)` };
    }
  },
  methods: {
    scrolled(event) {
      this.left = event.target.scrollLeft;
      this.top = event.target.scrollTop;
    }
  },
  template: `
<div class="relative overflow-hidden rounded-xl bg-gray-900/60 border border-gray-700/60 text-gray-300">
  <pre class="absolute top-0 left-0 p-4 font-mono text-xs leading-5 whitespace-pre pointer-events-none"
    aria-hidden="true" :style="copyStyle" v-html="html"></pre>
  <textarea class="relative block w-full p-4 font-mono text-xs leading-5 whitespace-pre overflow-auto resize-none outline-none"
    wrap="off" spellcheck="false" autocomplete="off" :aria-label="label" :style="editorStyle"
    :value="value" @input="$emit('input', $event.target.value)" @scroll="scrolled"></textarea>
</div>`
});

const PUSH_MS = 900; // how long the hand stays after it flipped the switch

// The big switch. It shows the actual state; flipping it asks for a change.
// The hand is the operator. It only illustrates what happens in the cluster: the
// operator changes the state, and the finger moves when that change arrives here.
Vue.component('useless-machine', {
  props: ['prefix', 'id', 'actual', 'desired', 'name', 'namespace', 'operatorActive'],
  data() {
    return {
      hand: 'away', // away, reach or push (see css/hand.css)
      pushDown: false, // direction: false switches on, true switches off
      flippedByUser: false
    };
  },
  computed: {
    // Is the operator about to flip the switch back?
    handNeeded() {
      return !!this.operatorActive && !!this.actual && this.actual !== this.desired;
    },
    checked: {
      get() {
        return (this.actual || this.desired) === 'On';
      },
      set(on) {
        this.flippedByUser = true;
        this.$emit('update', { name: this.name, namespace: this.namespace, state: on ? 'On' : 'Off' });
      }
    },
    _id() {
      return this.prefix + '-' + this.id;
    }
  },
  watch: {
    handNeeded: {
      immediate: true,
      handler(needed) {
        clearTimeout(this.handTimer);
        if (needed) {
          this.flippedByUser = false;
          this.pushDown = this.desired === 'Off';
          this.hand = 'reach';
        } else if (this.hand === 'reach' && this.actual === this.desired && !this.flippedByUser) {
          this.hand = 'push';
          this.handTimer = setTimeout(() => { this.hand = 'away'; }, PUSH_MS);
        } else {
          this.hand = 'away'; // the user was faster, or the operator was deactivated
        }
      }
    }
  },
  beforeDestroy() {
    clearTimeout(this.handTimer);
  },
  template: `
<span class="switch">
  <svg viewBox="0 0 500 400" aria-hidden="true" class="hand" :class="['hand-' + hand, { 'hand-mirrored': pushDown }]">
    <g class="hand-glove">
      <g transform="translate(260 216)">
        <g class="hand-wrist">
          <!-- cuff, palm, three curled fingers, pointing finger, thumb -->
          <rect x="-8" y="-40" width="26" height="80" rx="8" />
          <path d="M-4 -32 H-62 Q-92 -32 -92 -6 V12 Q-92 36 -62 36 H-4 Z" />
          <rect x="-98" y="20" width="48" height="19" rx="9.5" />
          <rect x="-102" y="5" width="52" height="19" rx="9.5" />
          <rect x="-100" y="-10" width="50" height="19" rx="9.5" />
          <g transform="translate(-80 -16)">
            <g class="hand-finger">
              <path d="M8 -12 L-82 -9 A9 9 0 0 0 -82 9 L8 12 A12 12 0 0 0 8 -12 Z" />
              <path d="M-42 -6 Q-46 0 -42 6" fill="none" stroke-width="2.5" />
            </g>
          </g>
          <rect x="-72" y="-9" width="58" height="21" rx="10.5" transform="rotate(-14)" />
        </g>
      </g>
    </g>
  </svg>
  <span class="switch-border1">
    <span class="switch-border2">
      <input :id="_id" type="checkbox" v-model="checked">
      <label :for="_id"></label>
      <span class="switch-top"></span>
      <span class="switch-shadow"></span>
      <span class="switch-handle"></span>
      <span class="switch-handle-left"></span>
      <span class="switch-handle-right"></span>
      <span class="switch-handle-top"></span>
      <span class="switch-handle-bottom"></span>
      <span class="switch-handle-base"></span>
      <span class="switch-led switch-led-green">
        <span class="switch-led-border">
          <span class="switch-led-light">
            <span class="switch-led-glow"></span>
          </span>
        </span>
      </span>
      <span class="switch-led switch-led-red">
        <span class="switch-led-border">
          <span class="switch-led-light">
            <span class="switch-led-glow"></span>
          </span>
        </span>
      </span>
    </span>
  </span>
</span>`
});

new Vue({
  el: '#app',
  data: {
    state: null, // null until the first message from the server
    live: false, // is the WebSocket open?
    rows: [], // the kubectl table: machines, plus recently deleted ones
    now: Date.now(),
    tab: 'crd', // the step on screen: crd, operator, machine or switch

    crdYaml: window.OPERATOR.crdTemplate,
    machineYaml: window.OPERATOR.machineTemplate,
    busy: '', // which request is running
    errors: { crd: '', operator: '', machine: '' },
    confirmDeleteCrd: false
  },

  computed: {
    machines() {
      const list = this.state ? this.state.machines : [];
      return [...list].sort((a, b) =>
        a.metadata.creationTimestamp.localeCompare(b.metadata.creationTimestamp) ||
        a.metadata.name.localeCompare(b.metadata.name));
    },
    connected() {
      return !!this.state && this.state.connected;
    },
    crd() {
      return this.state ? this.state.crd : 'missing';
    },
    operator() {
      return this.state ? this.state.operator : 'off';
    },
    crdBadge() {
      return {
        missing: { text: 'Not installed', color: this.badgeColors.gray },
        creating: { text: 'Creating…', color: this.badgeColors.amber },
        ready: { text: 'Installed', color: this.badgeColors.green },
        deleting: { text: 'Deleting…', color: this.badgeColors.amber }
      }[this.crd];
    },
    operatorBadge() {
      return {
        off: { text: 'Inactive', color: this.badgeColors.gray },
        starting: { text: 'Starting…', color: this.badgeColors.amber },
        on: { text: 'Active', color: this.badgeColors.green },
        stopping: { text: 'Stopping…', color: this.badgeColors.amber }
      }[this.operator];
    },
    machineBadge() {
      const n = this.machines.length;
      return { text: n === 1 ? '1 machine' : n + ' machines', color: n ? this.badgeColors.green : this.badgeColors.gray };
    },
    switchBadge() {
      const broken = this.machines.filter(m => !this.inSync(m)).length;
      if (broken) return { text: broken + ' out of sync', color: this.badgeColors.amber };
      if (!this.machines.length) return { text: 'No machines', color: this.badgeColors.gray };
      return { text: 'In sync', color: this.badgeColors.green };
    },
    // A tab opens when the step before it is done. Step 4 only needs a machine:
    // flipping a switch without an operator is part of the lesson.
    tabs() {
      return [
        { id: 'crd', title: '1. CRD', badge: this.crdBadge, enabled: true },
        { id: 'operator', title: '2. Operator', badge: this.operatorBadge, enabled: this.crd === 'ready' },
        { id: 'machine', title: '3. Machines', badge: this.machineBadge, enabled: this.operator === 'on' },
        { id: 'switch', title: '4. Flip the switch', badge: this.switchBadge, enabled: this.machines.length > 0 }
      ];
    },
    badgeColors() {
      return {
        gray: 'bg-gray-700/50 text-gray-300 border-gray-600',
        amber: 'bg-amber-500/20 text-amber-300 border-amber-500/30',
        green: 'bg-green-500/20 text-green-300 border-green-500/30'
      };
    },
    // What to do next, in one sentence.
    hint() {
      if (!this.state) return 'Connecting to introspect…';
      if (!this.connected) return 'introspect is not connected to a Kubernetes cluster, so this demo is switched off.';
      if (this.state.machinesError) return 'Kubernetes does not list the machines: ' + this.state.machinesError;
      if (this.crd !== 'ready') return 'Start with step 1: teach Kubernetes what a UselessMachine is.';
      if (this.operator !== 'on') {
        return this.machines.length
          ? 'Flip a switch in step 4: nothing flips it back. Then activate the operator in step 2 and watch.'
          : 'Kubernetes knows the new kind. Activate the operator in step 2, so somebody looks after it.';
      }
      if (!this.machines.length) return 'The operator is waiting for work. Create a UselessMachine in step 3.';
      return 'All set. Flip a switch in step 4 and watch the operator flip it back.';
    }
  },

  watch: {
    // If the step on screen is no longer available, go back to the last one that is.
    tabs(tabs) {
      let i = tabs.findIndex(t => t.id === this.tab);
      while (!tabs[i].enabled) i--; // ends at step 1, which is always enabled
      this.tab = tabs[i].id;
    }
  },

  mounted() {
    this.connect();
    // Ages grow and highlights fade with time, not with messages.
    setInterval(() => {
      this.now = Date.now();
      this.rows = this.rows.filter(r => !r.deletedUntil || r.deletedUntil > this.now);
    }, 500);
  },

  methods: {
    connect() {
      const url = new URL('operatorws', window.location.href);
      url.protocol = url.protocol.replace('http', 'ws');
      const ws = new WebSocket(url.href);
      ws.onopen = () => { this.live = true; };
      ws.onmessage = event => {
        const first = this.state === null;
        this.state = JSON.parse(event.data);
        // A new machine has no status yet, so the field is missing.
        this.state.machines.forEach(m => { m.status = m.status || {}; });
        this.updateRows(first);
      };
      ws.onclose = () => {
        this.live = false;
        setTimeout(() => this.connect(), 2000); // e.g. introspect was restarted
      };
      this.ws = ws;
    },

    // --- Requests ---

    // Sends a request. If it fails, the error appears in the given step.
    async send(step, method, path, body) {
      this.busy = step;
      this.errors[step] = '';
      try {
        const response = await fetch(path, { method, body });
        if (!response.ok) {
          const answer = await response.json().catch(() => ({}));
          this.errors[step] = answer.error || `Request failed with status ${response.status}`;
        }
      } catch (err) {
        this.errors[step] = 'introspect did not answer: ' + err.message;
      }
      this.busy = '';
    },
    applyCrd() {
      this.send('crd', 'PUT', 'operator/crd', this.crdYaml);
    },
    deleteCrd() {
      // This deletes all machines too, so ask once more if there are any.
      if (this.machines.length && !this.confirmDeleteCrd) {
        this.confirmDeleteCrd = true;
        return;
      }
      this.confirmDeleteCrd = false;
      this.send('crd', 'DELETE', 'operator/crd');
    },
    resetCrd() {
      this.crdYaml = window.OPERATOR.crdTemplate;
    },
    toggleOperator() {
      this.send('operator', this.operator === 'off' ? 'PUT' : 'DELETE', 'operator/controller');
    },
    applyMachine() {
      this.send('machine', 'PUT', 'operator/machines', this.machineYaml);
    },
    deleteMachine(machine) {
      const { namespace, name } = machine.metadata;
      this.send('machine', 'DELETE', `operator/machines/${encodeURIComponent(namespace)}/${encodeURIComponent(name)}`);
    },
    resetMachine() {
      this.machineYaml = window.OPERATOR.machineTemplate;
    },
    flip(change) {
      if (this.live) {
        this.ws.send(JSON.stringify(change));
      }
    },

    // --- Switches ---

    inSync(machine) {
      return !machine.status.actualState || machine.spec.desiredState === machine.status.actualState;
    },

    // --- kubectl table ---

    // Compares the machines with the rows on screen and marks the differences.
    updateRows(first) {
      const until = Date.now() + HIGHLIGHT_MS;
      const oldRows = new Map(this.rows.map(r => [r.uid, r]));

      const rows = this.machines.map(machine => {
        const old = oldRows.get(machine.metadata.uid);
        oldRows.delete(machine.metadata.uid);
        const row = {
          uid: machine.metadata.uid,
          created: Date.parse(machine.metadata.creationTimestamp),
          cells: {
            namespace: machine.metadata.namespace,
            name: machine.metadata.name,
            desired: machine.spec.desiredState || '',
            actual: machine.status.actualState || '',
            message: machine.status.message || ''
          },
          changed: old ? { ...old.changed } : {}, // column -> { from, until }
          addedUntil: old ? old.addedUntil : (first ? 0 : until),
          deletedUntil: 0
        };
        if (old) {
          for (const column in row.cells) {
            if (row.cells[column] !== old.cells[column]) {
              row.changed[column] = { from: old.cells[column], until };
            }
          }
        }
        return row;
      });

      // Whatever is left has been deleted: show it in red for a moment.
      for (const old of oldRows.values()) {
        rows.push({ ...old, deletedUntil: old.deletedUntil || until });
      }
      this.now = Date.now();
      this.rows = rows;
    },
    rowClass(row) {
      if (row.deletedUntil) return 'bg-red-500/20 text-red-300 line-through';
      if (row.addedUntil > this.now) return 'bg-green-500/20';
      return '';
    },
    isChanged(row, column) {
      return !row.deletedUntil && !!row.changed[column] && row.changed[column].until > this.now;
    },
    cellClass(row, column) {
      if (row.deletedUntil) return '';
      if (this.isChanged(row, column)) return 'bg-amber-500/30 text-amber-300 font-bold';
      return 'text-gray-300';
    },
    // Like the AGE column of kubectl.
    age(row) {
      const s = Math.max(0, Math.floor((this.now - row.created) / 1000));
      if (s < 120) return s + 's';
      if (s < 600) return Math.floor(s / 60) + 'm' + (s % 60 ? s % 60 + 's' : '');
      if (s < 7200) return Math.floor(s / 60) + 'm';
      if (s < 172800) return Math.floor(s / 3600) + 'h';
      return Math.floor(s / 86400) + 'd';
    }
  }
});
