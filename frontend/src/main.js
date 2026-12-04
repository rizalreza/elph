import './style.css';
import { Terminal } from '@xterm/xterm';
import { FitAddon } from '@xterm/addon-fit';
import { WebLinksAddon } from '@xterm/addon-web-links';
import '@xterm/xterm/css/xterm.css';

import {
  Status,
  Unlock,
  Lock,
  SaveEntry,
  DeleteEntry,
  PasswordFor,
  Connect,
  ConfirmFingerprint,
  WriteTerminal,
  ResizeTerminal,
  CloseSession,
  ServerInfo,
  ServerStats,
  Groups,
  MoveEntryToGroup,
  AddGroup,
  RenameGroup,
  DeleteGroup,
  ChangeMasterPassword,
  ChooseKeyFile,
} from '../wailsjs/go/main/Service';
import { EventsOn, EventsOff, ClipboardSetText, BrowserOpenURL } from '../wailsjs/runtime/runtime';

const app = document.querySelector('#app');

const state = {
  vaultExists: false,
  entries: [],
  groups: [],
  expandedGroups: new Set(),
  selectedId: null,
  filter: '',
  tabs: [],
  activeTab: null,
  error: null,
  drawer: closedDrawer(),
};

const STATS_INTERVAL_MS = 4000;

// The workspace shell is built once and then patched in place. Rebuilding the DOM on every
// state change moved the terminal element around, which made xterm refit and the cursor jump
// while typing, so each region below owns a container that is only ever updated inside.
const ui = {
  built: false,
  list: null,
  countLabel: null,
  footer: null,
  tabbar: null,
  actions: null,
  terminalMount: null,
  drawerMount: null,
  errorBar: null,
  unlockError: null,
};

// --- helpers -------------------------------------------------------------------------------

function uid() {
  if (window.crypto?.randomUUID) return window.crypto.randomUUID();
  return 'id-' + Math.random().toString(36).slice(2) + Date.now().toString(36);
}

function closedDrawer() {
  return { tabId: null, info: null, stats: null, error: null, loading: false };
}

function el(tag, attrs = {}, children = []) {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(attrs)) {
    if (key === 'class') node.className = value;
    else if (key === 'onclick') node.addEventListener('click', value);
    else if (key === 'ondblclick') node.addEventListener('dblclick', value);
    else if (key === 'oninput') node.addEventListener('input', value);
    else if (key === 'onchange') node.addEventListener('change', value);
    else if (key === 'onkeydown') node.addEventListener('keydown', value);
    else if (key === 'ondragstart') node.addEventListener('dragstart', value);
    else if (key === 'ondragover') node.addEventListener('dragover', value);
    else if (key === 'ondragleave') node.addEventListener('dragleave', value);
    else if (key === 'ondrop') node.addEventListener('drop', value);
    else if (key === 'ondragend') node.addEventListener('dragend', value);
    else if (key === 'style') node.setAttribute('style', value);
    else if (key in node) {
      // Some properties (input.list, for instance) are read-only and throw when assigned in a
      // module's strict mode, so fall back to an attribute.
      try { node[key] = value; } catch { node.setAttribute(key, value); }
    }
    else node.setAttribute(key, value);
  }
  for (const child of [].concat(children)) {
    if (child == null) continue;
    node.appendChild(typeof child === 'string' ? document.createTextNode(child) : child);
  }
  // macOS auto-capitalises and auto-corrects text fields by default, which mangles hostnames
  // and usernames. Text inputs default to off unless the caller overrides it.
  if (tag === 'input' || tag === 'textarea') {
    if (!('autocapitalize' in attrs)) node.setAttribute('autocapitalize', 'off');
    if (!('autocorrect' in attrs)) node.setAttribute('autocorrect', 'off');
    if (!('spellcheck' in attrs)) node.setAttribute('spellcheck', 'false');
  }
  return node;
}

// One warning mark for every error plate, so a failure is recognisable at a glance no matter
// where it appears.
const warningIcon = svg('svg', {
  viewBox: '0 0 16 16', width: '16', height: '16', 'aria-hidden': 'true',
}, [
  svg('path', {
    d: 'M8 1.8 15 14H1z',
    fill: 'none', stroke: 'currentColor', 'stroke-width': '1.5', 'stroke-linejoin': 'round',
  }),
  svg('path', { d: 'M8 6v4', fill: 'none', stroke: 'currentColor', 'stroke-width': '1.7', 'stroke-linecap': 'round' }),
  svg('circle', { cx: '8', cy: '11.6', r: '0.9', fill: 'currentColor' }),
]);

function errorAlert(message) {
  return el('div', { class: 'error-alert', role: 'alert' }, [
    el('span', { class: 'error-icon' }, [warningIcon.cloneNode(true)]),
    el('div', { class: 'error-text' }, [
      el('strong', {}, 'Error'),
      String(message ?? ''),
    ]),
  ]);
}

// fillAlert swaps the plate's content in place, so a container created once can be reused as
// messages change; an empty message leaves the container empty rather than showing a stale one.
function fillAlert(node, message) {
  if (!node) return;
  node.replaceChildren(...(message ? [errorAlert(message)] : []));
}

function svg(tag, attrs = {}, children = []) {
  const node = document.createElementNS('http://www.w3.org/2000/svg', tag);
  for (const [key, value] of Object.entries(attrs)) node.setAttribute(key, value);
  for (const child of [].concat(children)) if (child) node.appendChild(child);
  return node;
}

function formatKB(kb) {
  if (!kb) return '—';
  const gb = kb / 1024 / 1024;
  if (gb >= 1) return `${gb.toFixed(gb >= 100 ? 0 : 1)} GB`;
  return `${(kb / 1024).toFixed(0)} MB`;
}

function formatBytes(bytes) {
  if (!bytes) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) { value /= 1024; unit += 1; }
  return `${value.toFixed(value >= 100 ? 0 : 1)} ${units[unit]}`;
}

function percent(used, total) {
  if (!total) return 0;
  return Math.max(0, Math.min(100, (used / total) * 100));
}

// Host and port are masked in the sidebar so a screenshot or a shared screen does not expose
// the network layout. The real value stays in the tooltip.
function maskHost(host) {
  const length = Math.max(4, Math.min(14, (host || '').length));
  return '•'.repeat(length);
}

function maskPort(port) {
  return '•'.repeat(String(port ?? '').length || 2);
}

function initials(name) {
  const cleaned = (name || '').trim();
  if (!cleaned) return 'VM';
  return cleaned.slice(0, 2).toUpperCase();
}

// --- terminal tabs -------------------------------------------------------------------------

const terminalTheme = {
  background: '#0d0f12',
  foreground: '#e9ebf0',
  cursor: '#f0a13a',
  cursorAccent: '#0d0f12',
  selectionBackground: 'rgba(240, 161, 58, 0.28)',
  black: '#20252d', red: '#e5534b', green: '#2fbfa4', yellow: '#f0a13a',
  blue: '#5c8df0', magenta: '#8a7ff0', cyan: '#3fb8c9', white: '#e9ebf0',
  brightBlack: '#626a78', brightRed: '#f0766f', brightGreen: '#48d6b8',
  brightYellow: '#f7b258', brightBlue: '#7aa3f5', brightMagenta: '#a99ff5',
  brightCyan: '#5ad0df', brightWhite: '#ffffff',
};

function createTab(entry) {
  const host = document.createElement('div');
  host.className = 'terminal-host';
  const term = new Terminal({
    fontFamily: 'ui-monospace, "SF Mono", Menlo, monospace',
    fontSize: 13,
    cursorBlink: true,
    theme: terminalTheme,
    allowProposedApi: true,
    scrollback: 5000,
  });
  const fit = new FitAddon();
  term.loadAddon(fit);
  term.loadAddon(new WebLinksAddon((_, uri) => {
    BrowserOpenURL(uri);
  }));
  term.open(host);

  const tab = {
    id: uid(),
    entry,
    host,
    term,
    fit,
    sessionId: null,
    exited: false,
    disposed: false,
    statsTimer: null,
  };
  state.tabs.push(tab);
  ui.terminalMount.appendChild(host);
  return tab;
}

function activateTab(tab) {
  state.activeTab = tab;
  showActiveTerminal();
  refreshTabs();
  refreshActions();
  if (state.drawer.tabId !== tab.id) loadServerInfo(tab);
  // Fit only after the tab is visible, and only once per activation: a resize on every render
  // would move the cursor while the user types.
  requestAnimationFrame(() => {
    tab.fit.fit();
    tab.term.focus();
  });
}

function attachSession(tab, sessionId) {
  tab.sessionId = sessionId;
  const outputEvent = `terminal:${sessionId}`;
  const exitEvent = `session-exit:${sessionId}`;
  EventsOn(outputEvent, (data) => {
    if (tab.disposed) return;
    tab.term.write(data);
  });
  EventsOn(exitEvent, (code) => {
    tab.exited = true;
    EventsOff(outputEvent, exitEvent);
    if (tab.disposed) return;
    tab.term.write(`\r\n\x1b[2m[session exited with code ${code}]\x1b[0m\r\n`);
    refreshTabs();
    refreshSidebar();
  });
  tab.term.onData((data) => {
    if (tab.sessionId) WriteTerminal(tab.sessionId, data).catch(() => {});
  });
  tab.term.onResize(({ cols, rows }) => {
    if (tab.sessionId) ResizeTerminal(tab.sessionId, cols, rows).catch(() => {});
  });
  ResizeTerminal(sessionId, tab.term.cols, tab.term.rows).catch(() => {});
  activateTab(tab);
}

// force re-probes ServerInfo even when the tab's spec is cached; only the Refresh button sets
// it, so tab activation keeps reusing the cached spec.
async function loadServerInfo(tab, force = false) {
  const cached = force ? null : (tab.info ?? null);
  state.drawer = { tabId: tab.id, info: cached, stats: null, error: null, loading: !cached };
  refreshDrawer();
  if (cached) {
    startStats(tab);
    return;
  }
  try {
    const info = await ServerInfo(tab.entry.id);
    tab.info = info;
    if (state.drawer.tabId !== tab.id) return;
    state.drawer.info = info;
    state.drawer.loading = false;
    refreshDrawer();
  } catch (err) {
    if (state.drawer.tabId !== tab.id) return;
    state.drawer.error = String(err);
    state.drawer.loading = false;
    refreshDrawer();
  }
  startStats(tab);
}

function startStats(tab) {
  if (tab.statsTimer) clearInterval(tab.statsTimer);
  const sample = async () => {
    if (tab.disposed || tab.exited) return;
    // A hidden drawer is not polled at all: the remote probe costs an ssh round trip, and its
    // answer would only be discarded.
    if (state.drawer.tabId !== tab.id) return;
    try {
      const stats = await ServerStats(tab.entry.id);
      if (state.drawer.tabId !== tab.id) return;
      state.drawer.stats = stats;
      state.drawer.error = null;
      // Only the drawer is rebuilt; the terminal stays untouched, so no resize is sent.
      refreshDrawer();
    } catch (err) {
      if (state.drawer.tabId === tab.id) {
        state.drawer.error = String(err);
        refreshDrawer();
      }
    }
  };
  sample();
  tab.statsTimer = setInterval(sample, STATS_INTERVAL_MS);
}

function closeTab(tab) {
  tab.disposed = true;
  if (tab.statsTimer) clearInterval(tab.statsTimer);
  if (tab.sessionId) CloseSession(tab.sessionId);
  tab.term.dispose();
  tab.host.remove();
  state.tabs = state.tabs.filter((t) => t !== tab);
  if (state.activeTab === tab) {
    state.activeTab = state.tabs[state.tabs.length - 1] ?? null;
  }
  if (state.drawer.tabId === tab.id) {
    state.drawer = closedDrawer();
    if (state.activeTab) loadServerInfo(state.activeTab);
    else refreshDrawer();
  }
  showActiveTerminal();
  refreshTabs();
  refreshActions();
  refreshSidebar();
  refitActive();
}

async function connect(entry) {
  try {
    const result = await Connect(entry.id);
    if (result.needsPrompt) {
      openPrompt({ entryId: entry.id, host: result.host, port: result.port, keys: result.fingerprints });
      return;
    }
    const tab = createTab(entry);
    attachSession(tab, result.sessionId);
    refreshSidebar();
  } catch (err) {
    setError(String(err));
  }
}

async function confirmFingerprint(accept) {
  const prompt = state.prompt;
  if (!prompt) return;
  closePrompt();
  if (!accept) return;
  try {
    const result = await ConfirmFingerprint(prompt.entryId, prompt.keys);
    const entry = state.entries.find((e) => e.id === prompt.entryId);
    const tab = createTab(entry);
    attachSession(tab, result.sessionId);
    refreshSidebar();
  } catch (err) {
    setError(String(err));
  }
}

// --- data actions --------------------------------------------------------------------------

async function unlock(password) {
  try {
    state.entries = (await Unlock(password)) ?? [];
    state.groups = (await Groups()) ?? [];
    state.vaultExists = true;
    setError(null);
    buildShell();
  } catch (err) {
    setError(String(err));
  }
}

async function lock() {
  await Lock();
  for (const tab of state.tabs) {
    tab.disposed = true;
    if (tab.statsTimer) clearInterval(tab.statsTimer);
    tab.term.dispose();
    if (tab.sessionId) CloseSession(tab.sessionId);
  }
  state.tabs = [];
  state.activeTab = null;
  state.drawer = closedDrawer();
  state.entries = [];
  state.groups = [];
  state.selectedId = null;
  state.filter = '';
  ui.built = false;
  renderUnlock();
}

async function saveEntry(entry) {
  try {
    const saved = await SaveEntry(entry);
    const index = state.entries.findIndex((e) => e.id === saved.id);
    if (index >= 0) state.entries[index] = saved;
    else state.entries.push(saved);
    state.selectedId = saved.id;
    closeEditor();
    setError(null);
    refreshSidebar();
  } catch (err) {
    setError(String(err));
  }
}

function openChangePassword() {
  const oldField = el('input', { type: 'password', placeholder: 'Current master password' });
  const newField = el('input', { type: 'password', placeholder: 'New master password' });
  const repeatField = el('input', { type: 'password', placeholder: 'Repeat new master password' });
  const message = el('div', { class: 'error' });

  const submit = () => {
    const oldPassword = oldField.value;
    const newPassword = newField.value;
    if (!newPassword) { message.textContent = 'The new password cannot be empty.'; return; }
    if (newPassword !== repeatField.value) { message.textContent = 'The new passwords do not match.'; return; }
    closeOverlay();
    applyPasswordChange(oldPassword, newPassword);
  };
  for (const field of [oldField, newField, repeatField]) {
    field.addEventListener('keydown', (e) => { if (e.key === 'Enter') submit(); });
  }

  const card = el('div', { class: 'card' }, [
    el('h3', {}, 'Change master password'),
    el('p', { class: 'muted' }, 'The vault is re-encrypted under the new password. The current one is checked first.'),
    el('div', { class: 'field' }, [el('label', {}, 'Current password'), oldField]),
    el('div', { class: 'field' }, [el('label', {}, 'New password'), newField]),
    el('div', { class: 'field' }, [el('label', {}, 'Repeat new password'), repeatField]),
    message,
    el('div', { class: 'actions' }, [
      el('button', { onclick: closeOverlay }, 'Cancel'),
      el('button', { class: 'primary', onclick: submit }, 'Change password'),
    ]),
  ]);
  openOverlay(el('div', { class: 'editor' }, [card]));
  oldField.focus();
}

async function applyPasswordChange(oldPassword, newPassword) {
  try {
    await ChangeMasterPassword(oldPassword, newPassword);
    setError(null);
    openOverlay(el('div', { class: 'prompt' }, [
      el('div', { class: 'card' }, [
        el('h3', {}, 'Password changed'),
        el('p', { class: 'muted' }, 'The vault is now encrypted with the new master password.'),
        el('div', { class: 'actions' }, [
          el('button', { class: 'primary', onclick: closeOverlay }, 'Done'),
        ]),
      ]),
    ]));
  } catch (err) {
    setError(String(err));
  }
}

function confirmDialog(title, message, confirmLabel, onConfirm) {
  const card = el('div', { class: 'card' }, [
    el('h3', {}, title),
    el('p', { class: 'muted' }, message),
    el('div', { class: 'actions' }, [
      el('button', { onclick: closeOverlay }, 'Cancel'),
      el('button', { class: 'primary danger-fill', onclick: () => { closeOverlay(); onConfirm(); } }, confirmLabel),
    ]),
  ]);
  openOverlay(el('div', { class: 'prompt' }, [card]));
}

function requestDeleteEntry(entry) {
  confirmDialog(
    `Delete ${entry.name || entry.host}?`,
    `This removes the VM and its stored credential from the vault. The group is kept.`,
    'Delete VM',
    () => deleteEntry(entry),
  );
}

async function createGroup(name) {
  const trimmed = (name || '').trim();
  if (!trimmed) return;
  try {
    await AddGroup(trimmed);
    state.groups = (await Groups()) ?? [];
    refreshSidebar();
  } catch (err) {
    setError(String(err));
  }
}

async function renameGroup(oldName) {
  const input = el('input', { value: oldName });
  const card = el('div', { class: 'card' }, [
    el('h3', {}, 'Rename group'),
    el('div', { class: 'field' }, [input]),
    el('div', { class: 'actions' }, [
      el('button', { onclick: closeOverlay }, 'Cancel'),
      el('button', { class: 'primary', onclick: () => { closeOverlay(); applyRename(oldName, input.value); } }, 'Rename'),
    ]),
  ]);
  input.addEventListener('keydown', (e) => {
    if (e.key === 'Enter') { closeOverlay(); applyRename(oldName, input.value); }
  });
  openOverlay(el('div', { class: 'editor' }, [card]));
  input.focus();
  input.select();
}

async function applyRename(oldName, newName) {
  const trimmed = (newName || '').trim();
  if (!trimmed || trimmed === oldName) return;
  try {
    await RenameGroup(oldName, trimmed);
    for (const entry of state.entries) {
      if (entry.group === oldName) entry.group = trimmed;
    }
    state.groups = (await Groups()) ?? [];
    refreshSidebar();
  } catch (err) {
    setError(String(err));
  }
}

function requestDeleteGroup(name) {
  const count = state.entries.filter((e) => e.group === name).length;
  confirmDialog(
    `Delete group "${name}"?`,
    count > 0
      ? `Its ${count} VM${count === 1 ? '' : 's'} move to Ungrouped. Their credentials are kept.`
      : 'The group is empty. Nothing else changes.',
    'Delete group',
    () => applyDeleteGroup(name),
  );
}

async function applyDeleteGroup(name) {
  try {
    await DeleteGroup(name);
    for (const entry of state.entries) {
      if (entry.group === name) entry.group = '';
    }
    state.groups = (await Groups()) ?? [];
    refreshSidebar();
  } catch (err) {
    setError(String(err));
  }
}

async function deleteEntry(entry) {
  try {
    await DeleteEntry(entry.id);
    state.entries = state.entries.filter((e) => e.id !== entry.id);
    if (state.selectedId === entry.id) state.selectedId = null;
    refreshSidebar();
  } catch (err) {
    setError(String(err));
  }
}

async function copyPassword(entry) {
  try {
    const password = await PasswordFor(entry.id);
    await ClipboardSetText(password);
  } catch (err) {
    setError(String(err));
  }
}

function newEntry() {
  return {
    id: '',
    name: '',
    host: '',
    port: 22,
    username: '',
    authMethod: 'password',
    password: '',
    keyPath: '',
    group: '',
  };
}

// --- overlays ------------------------------------------------------------------------------

let overlay = null;

function openOverlay(content) {
  closeOverlay();
  overlay = content;
  document.body.appendChild(content);
}

function closeOverlay() {
  if (overlay) {
    overlay.remove();
    overlay = null;
  }
}

function openPrompt(prompt) {
  state.prompt = prompt;
  const card = el('div', { class: 'card' }, [
    el('h3', {}, `Confirm host ${prompt.host}:${prompt.port}`),
    el('p', { class: 'muted' }, 'This host is not in your known-hosts files. Confirm its fingerprints to connect once and remember them.'),
    el('div', { class: 'fingerprints' }, prompt.keys.join('\n')),
    el('div', { class: 'actions' }, [
      el('button', { onclick: () => confirmFingerprint(false) }, 'Reject'),
      el('button', { class: 'primary', onclick: () => confirmFingerprint(true) }, 'Confirm and connect'),
    ]),
  ]);
  openOverlay(el('div', { class: 'prompt' }, [card]));
}

function closePrompt() {
  state.prompt = null;
  closeOverlay();
}

function openEditor(entry) {
  const draft = { ...entry };
  const update = (patch) => Object.assign(draft, patch);

  const groupOptions = [
    el('option', { value: '', selected: !draft.group }, 'Ungrouped'),
    ...knownGroups().map((g) => el('option', { value: g, selected: draft.group === g }, g)),
  ];
  const groupField = el('div', { class: 'field' }, [
    el('label', {}, 'Group'),
    el('select', { onchange: (e) => update({ group: e.target.value }) }, groupOptions),
  ]);

  // The credential input depends on the authentication method. It is rebuilt when the method
  // changes so switching to SSH key shows the picker and switching back shows the password
  // field; a stale field left in place would save the wrong credential.
  const credentialSlot = el('div', { class: 'credential-slot' });

  const buildPasswordField = () => {
    const passwordInput = el('input', {
      type: 'password',
      value: draft.password ?? '',
      placeholder: 'Password for this VM',
      oninput: (e) => update({ password: e.target.value }),
    });
    let revealed = false;
    const reveal = el('button', {
      class: 'reveal',
      title: 'Show password',
      onclick: () => {
        revealed = !revealed;
        passwordInput.type = revealed ? 'text' : 'password';
        reveal.textContent = revealed ? '🙈' : '👁';
        reveal.title = revealed ? 'Hide password' : 'Show password';
      },
    }, '👁');
    return el('div', { class: 'field' }, [
      el('label', {}, 'Password'),
      el('div', { class: 'secret-picker' }, [passwordInput, reveal]),
    ]);
  };

  const buildKeyField = () => {
    const pathInput = el('input', {
      value: draft.keyPath ?? '',
      placeholder: 'Choose a key file',
      readonly: 'readonly',
    });
    return el('div', { class: 'field' }, [
      el('label', {}, 'SSH key file'),
      el('div', { class: 'path-picker' }, [
        pathInput,
        el('button', {
          onclick: async () => {
            try {
              const chosen = await ChooseKeyFile();
              if (!chosen) return;
              update({ keyPath: chosen });
              pathInput.value = chosen;
            } catch (err) {
              setError(String(err));
            }
          },
        }, 'Browse…'),
      ]),
      el('div', { class: 'hint' }, 'The key file you pick is passed to ssh as its identity.'),
    ]);
  };

  const syncCredential = () => {
    credentialSlot.replaceChildren(
      draft.authMethod === 'password' ? buildPasswordField() : buildKeyField());
  };
  syncCredential();

  const authSelect = el('select', {
    // Switching method swaps the field but keeps each credential's value, so switching back
    // does not lose what was already typed. Validation only checks the active method's field.
    onchange: (e) => {
      update({ authMethod: e.target.value });
      syncCredential();
    },
  }, [
    el('option', { value: 'password', selected: draft.authMethod === 'password' }, 'Password'),
    el('option', { value: 'key', selected: draft.authMethod === 'key' }, 'SSH key'),
  ]);

  const card = el('div', { class: 'card' }, [
    el('h3', {}, draft.id ? `Edit ${draft.name || 'VM'}` : 'New VM'),
    el('div', { class: 'field' }, [
      el('label', {}, 'Name'),
      el('input', { value: draft.name, oninput: (e) => update({ name: e.target.value }) }),
    ]),
    el('div', { class: 'row' }, [
      el('div', { class: 'field', style: 'flex:3' }, [
        el('label', {}, 'Host'),
        el('input', { value: draft.host, oninput: (e) => update({ host: e.target.value }) }),
      ]),
      el('div', { class: 'field', style: 'flex:1' }, [
        el('label', {}, 'Port'),
        el('input', { type: 'number', value: String(draft.port), oninput: (e) => update({ port: Number(e.target.value) || 0 }) }),
      ]),
    ]),
    el('div', { class: 'field' }, [
      el('label', {}, 'Username'),
      el('input', { value: draft.username, oninput: (e) => update({ username: e.target.value }) }),
    ]),
    el('div', { class: 'field' }, [
      el('label', {}, 'Authentication'),
      authSelect,
    ]),
    credentialSlot,
    groupField,
    el('div', { class: 'actions' }, [
      el('button', { onclick: closeEditor }, 'Cancel'),
      el('button', { class: 'primary', onclick: () => saveEntry(draft) }, 'Save'),
    ]),
  ]);
  openOverlay(el('div', { class: 'editor' }, [card]));
}

function closeEditor() {
  closeOverlay();
}

// --- workspace -----------------------------------------------------------------------------

// The mark is an elephant head with long tusks, drawn as vector paths so it stays sharp at any
// size. It sits on the same amber plate the app icon uses.
const elephantPaths = [
  // Ears, set behind the head.
  { d: 'M16 27c0-5.5 3.1-10 7-10s7 4.5 7 10-3.1 10-7 10-7-4.5-7-10z', opacity: '0.45' },
  { d: 'M48 27c0-5.5-3.1-10-7-10s-7 4.5-7 10 3.1 10 7 10 7-4.5 7-10z', opacity: '0.45' },
  // Head.
  { d: 'M32 12c7.7 0 14 5.8 14 13s-6.3 13-14 13-14-5.8-14-13 6.3-13 14-13z', opacity: '1' },
  // Trunk, hanging and curling forward at the tip.
  { d: 'M32 34v14c0 5 3 7 6 7', stroke: 'true' },
  // Tusks: long tapered spikes.
  { d: 'M25 35l-9 22 4.5 1.5 8.5-19.5z', opacity: '1' },
  { d: 'M39 35l9 22-4.5 1.5-8.5-19.5z', opacity: '1' },
];

function elephantMark(size = 26) {
  const children = elephantPaths.map((p) => p.stroke
    ? svg('path', { d: p.d, fill: 'none', stroke: 'currentColor', 'stroke-width': '8.5', 'stroke-linecap': 'round' })
    : svg('path', { d: p.d, fill: 'currentColor', opacity: p.opacity }));
  return el('div', { class: 'mark' }, [
    svg('svg', { viewBox: '0 0 64 64', width: String(size), height: String(size), class: 'elephant', 'aria-hidden': 'true' }, children),
  ]);
}

function brandMark() {
  return el('div', { class: 'brand' }, [
    elephantMark(26),
    el('div', { class: 'name' }, ['el', el('span', {}, 'ph')]),
  ]);
}

function buildShell() {
  ui.built = true;

  ui.list = el('div', { class: 'vm-list' });
  ui.countLabel = el('div', { class: 'section-label' });
  ui.footer = el('div', { class: 'footer' });
  ui.tabbar = el('div', { class: 'tabbar' });
  ui.actions = el('div', { class: 'actions-bar' });
  ui.settings = el('div', { class: 'settings-menu' });
  ui.terminalMount = el('div', { class: 'terminal-mount' });
  ui.drawerMount = el('div', { class: 'drawer-mount' });
  ui.errorBar = el('div', { class: 'error-bar' });
  fillAlert(ui.errorBar, state.error);
  ui.settings.replaceChildren(buildSettingsMenu());

  const search = el('input', {
    placeholder: 'Filter hosts…',
    value: state.filter,
    oninput: (e) => { state.filter = e.target.value; refreshSidebar(); },
  });

  const sidebar = el('aside', { class: 'sidebar' }, [
    el('header', {}, [
      brandMark(),
      el('button', { class: 'primary', onclick: () => openEditor(newEntry()) }, 'Add VM'),
    ]),
    el('div', { class: 'search' }, [search]),
    ui.countLabel,
    ui.list,
    ui.footer,
  ]);

  const topbar = el('div', { class: 'topbar' }, [
    ui.tabbar,
    el('div', { class: 'topbar-brand' }, [brandMark()]),
    el('div', { class: 'topbar-right' }, [ui.actions, ui.settings]),
  ]);
  const sessionBody = el('div', { class: 'session-body' }, [ui.terminalMount, ui.drawerMount]);
  const sessions = el('section', { class: 'sessions' }, [topbar, sessionBody]);

  app.replaceChildren(
    el('div', { class: 'workspace' }, [sidebar, sessions]),
    ui.errorBar,
  );

  refreshSidebar();
  refreshTabs();
  refreshActions();
  refreshDrawer();
  showActiveTerminal();
}

function addGroupPrompt() {
  const input = el('input', { placeholder: 'Group name' });
  const card = el('div', { class: 'card' }, [
    el('h3', {}, 'New group'),
    el('div', { class: 'field' }, [input]),
    el('div', { class: 'actions' }, [
      el('button', { onclick: closeOverlay }, 'Cancel'),
      el('button', { class: 'primary', onclick: () => { closeOverlay(); createGroup(input.value); } }, 'Create'),
    ]),
  ]);
  input.addEventListener('keydown', (e) => {
    if (e.key === 'Enter') { closeOverlay(); createGroup(input.value); }
  });
  openOverlay(el('div', { class: 'editor' }, [card]));
  input.focus();
}

function knownGroups() {
  return [...(state.groups ?? [])].sort((a, b) => a.localeCompare(b));
}

// moveEntry sends a drag-and-drop move to the vault. The local list is updated first so the
// card lands where it was dropped, then the backend is asked to persist the new group.
async function moveEntry(entryId, group) {
  const entry = state.entries.find((e) => e.id === entryId);
  if (!entry) return;
  const target = group || '';
  if ((entry.group ?? '') === target) return;
  const previous = entry.group ?? '';
  entry.group = target;
  refreshSidebar();
  try {
    await MoveEntryToGroup(entryId, target);
  } catch (err) {
    entry.group = previous;
    refreshSidebar();
    setError(String(err));
  }
}

function refreshSidebar() {
  if (!ui.built) return;
  const filter = state.filter.trim().toLowerCase();
  const visible = state.entries.filter((e) =>
    !filter || e.name.toLowerCase().includes(filter) || e.host.toLowerCase().includes(filter));

  const liveFor = (entry) => state.tabs.some((t) => t.entry.id === entry.id && !t.exited);

  const storedGroups = state.groups ?? [];
  const groups = new Map();
  for (const name of storedGroups) groups.set(name, []);
  for (const entry of visible) {
    const key = entry.group || '';
    if (!groups.has(key)) groups.set(key, []);
    groups.get(key).push(entry);
  }

  const renderCard = (entry) => {
    const live = liveFor(entry);
    return el('div', {
      class: 'vm-card' + (entry.id === state.selectedId ? ' selected' : ''),
      draggable: 'true',
      onclick: () => { state.selectedId = entry.id; refreshSidebar(); },
      ondblclick: () => connect(entry),
      ondragstart: (e) => {
        e.dataTransfer.setData('text/plain', entry.id);
        e.dataTransfer.effectAllowed = 'move';
      },
    }, [
      el('div', { class: 'glyph' }, initials(entry.name)),
      el('div', { class: 'body' }, [
        el('div', { class: 'name' }, entry.name),
        el('div', {
          class: 'target',
          title: `${entry.username}@${entry.host}:${entry.port}`,
        }, `${entry.username}@${maskHost(entry.host)}:${maskPort(entry.port)}`),
      ]),
      el('span', { class: 'badge' + (live ? ' live' : '') },
        live ? 'live' : entry.authMethod === 'key' ? 'key' : 'password'),
    ]);
  };

  const renderSection = (name, entries, isUngrouped) => {
    const key = isUngrouped ? '__ungrouped__' : name;
    const expanded = state.expandedGroups.has(key);
    const head = el('div', { class: 'group-head', title: 'Expand or collapse this group' }, [
      el('span', { class: 'chevron' + (expanded ? ' open' : '') }, '▸'),
      el('span', { class: 'group-name' }, isUngrouped ? 'Ungrouped' : name),
      el('span', { class: 'group-count' }, String(entries.length)),
    ]);
    head.addEventListener('click', () => {
      if (expanded) state.expandedGroups.delete(key);
      else state.expandedGroups.add(key);
      refreshSidebar();
    });
    if (!isUngrouped) {
      head.appendChild(el('span', { class: 'group-tools' }, [
        el('button', {
          class: 'ghost tiny', title: 'Rename group',
          onclick: (e) => { e.stopPropagation(); renameGroup(name); },
        }, '✎'),
        el('button', {
          class: 'ghost tiny danger', title: 'Delete group',
          onclick: (e) => { e.stopPropagation(); requestDeleteGroup(name); },
        }, '×'),
      ]));
    }
    const section = el('div', {
      class: 'vm-group' + (isUngrouped ? ' ungrouped' : '') + (expanded ? ' expanded' : ''),
    }, [
      head,
      expanded ? el('div', { class: 'group-body' }, entries.map(renderCard)) : null,
    ]);
    section.addEventListener('dragover', (e) => {
      e.preventDefault();
      e.dataTransfer.dropEffect = 'move';
      section.classList.add('drop-target');
    });
    section.addEventListener('dragleave', (e) => {
      if (!section.contains(e.relatedTarget)) section.classList.remove('drop-target');
    });
    section.addEventListener('drop', (e) => {
      e.preventDefault();
      section.classList.remove('drop-target');
      const id = e.dataTransfer.getData('text/plain');
      if (!id) return;
      state.expandedGroups.add(key);
      moveEntry(id, isUngrouped ? '' : name);
    });
    return section;
  };

  const stored = storedGroups.filter((g) => groups.has(g));
  const extra = [...groups.keys()].filter((k) => k !== '' && !stored.includes(k)).sort((a, b) => a.localeCompare(b));
  const order = [...stored, ...extra];
  const nodes = order.map((name) => renderSection(name, groups.get(name), false));
  if (groups.has('')) nodes.push(renderSection('', groups.get(''), true));
  ui.list.replaceChildren(...nodes);

  if (visible.length === 0) {
    ui.list.appendChild(el('div', { class: 'empty-hint' },
      state.entries.length === 0 ? 'No VMs yet. Add one to get started.' : 'No VMs match that filter.'));
  }

  ui.countLabel.replaceChildren(
    el('span', {}, `${state.entries.length} host${state.entries.length === 1 ? '' : 's'}`),
    el('button', { class: 'ghost tiny', onclick: addGroupPrompt }, '+ Group'),
  );

  const selected = state.entries.find((e) => e.id === state.selectedId);
  ui.footer.replaceChildren(
    el('div', { class: 'footer-primary' }, [
      el('button', { class: 'primary grow', disabled: !selected, onclick: () => selected && connect(selected) }, 'Connect'),
    ]),
    el('div', { class: 'footer-secondary' }, [
      el('button', { class: 'half', disabled: !selected, onclick: () => selected && openEditor(selected) }, 'Edit'),
      el('button', { class: 'half danger', disabled: !selected, onclick: () => selected && requestDeleteEntry(selected) }, 'Delete'),
    ]),
  );
}

function refreshTabs() {
  if (!ui.built) return;
  ui.tabbar.replaceChildren(...state.tabs.map((tab) => el('div', {
    class: 'tab' + (tab === state.activeTab ? ' active' : ''),
    onclick: () => activateTab(tab),
  }, [
    el('span', { class: 'dot' + (tab.exited ? ' exited' : '') }),
    el('span', { class: 'label' }, tab.entry.name || tab.entry.host),
    el('button', { class: 'x', onclick: (e) => { e.stopPropagation(); closeTab(tab); }, title: 'Close tab' }, '×'),
  ])));
}

function settingsItems() {
  return [
    { label: 'Change master password', hint: 'Re-encrypt the vault under a new password', action: openChangePassword },
    { label: 'Lock vault', hint: 'Drop the key and entries from memory', action: lock },
  ];
}

function buildSettingsMenu() {
  const button = el('button', { class: 'settings-button', title: 'Settings' }, ['⚙']);
  const panel = el('div', { class: 'settings-panel' }, [
    el('div', { class: 'settings-title' }, 'Settings'),
    ...settingsItems().map((item) => el('button', {
      class: 'settings-item',
      onclick: () => { closeSettingsMenu(); item.action(); },
    }, [
      el('span', { class: 'settings-item-label' }, item.label),
      el('span', { class: 'settings-item-hint' }, item.hint),
    ])),
  ]);
  panel.style.display = 'none';

  const root = el('div', { class: 'settings-root' }, [button, panel]);
  button.addEventListener('click', (e) => {
    e.stopPropagation();
    panel.style.display = panel.style.display === 'none' ? 'block' : 'none';
  });
  root.addEventListener('click', (e) => e.stopPropagation());
  return root;
}

function closeSettingsMenu() {
  const panel = ui.settings?.querySelector('.settings-panel');
  if (panel) panel.style.display = 'none';
}

function refreshActions() {
  if (!ui.built) return;
  const activeEntry = state.activeTab?.entry;
  const children = [];
  if (activeEntry && activeEntry.authMethod === 'password') {
    children.push(el('button', { class: 'ghost', onclick: () => copyPassword(activeEntry) }, 'Copy password'));
  }
  if (state.activeTab) {
    children.push(el('button', {
      class: 'ghost',
      onclick: () => {
        if (state.drawer.tabId === state.activeTab.id) {
          state.drawer = closedDrawer();
          refreshDrawer();
          refitActive();
        } else {
          loadServerInfo(state.activeTab);
        }
      },
    }, state.drawer.tabId === state.activeTab.id ? 'Hide info' : 'Info'));
  }
  ui.actions.replaceChildren(...children);
}

// showActiveTerminal toggles visibility instead of moving elements: moving a terminal host in
// the DOM makes xterm re-measure, which is what displaced the cursor.
function showActiveTerminal() {
  if (!ui.built) return;
  for (const tab of state.tabs) {
    tab.host.classList.toggle('active', tab === state.activeTab);
  }
  let empty = ui.terminalMount.querySelector('.empty');
  if (state.tabs.length === 0) {
    if (!empty) {
      empty = el('div', { class: 'empty' }, [
        el('div', {}, 'No session open.'),
        el('div', { class: 'muted' }, 'Pick a host and connect. Each connection opens its own tab.'),
      ]);
      ui.terminalMount.appendChild(empty);
    }
  } else if (empty) {
    empty.remove();
  }
}

function refitActive() {
  if (!state.activeTab) return;
  requestAnimationFrame(() => {
    if (state.activeTab?.host.classList.contains('active')) {
      state.activeTab.fit.fit();
    }
  });
}

function meter(label, used, total, tone, extra) {
  const pct = percent(used, total);
  return el('div', { class: 'meter ' + tone }, [
    el('div', { class: 'head' }, [
      el('span', {}, label),
      el('span', { class: 'val' }, extra ?? `${pct.toFixed(0)}%`),
    ]),
    el('div', { class: 'track' }, [
      pct > 0 ? el('div', { class: 'fill', style: `width:${pct.toFixed(1)}%` }) : null,
    ]),
  ]);
}

function refreshDrawer() {
  if (!ui.built) return;
  const tab = state.tabs.find((t) => t.id === state.drawer.tabId);
  const wasOpen = ui.drawerMount.childElementCount > 0;

  if (!tab) {
    ui.drawerMount.replaceChildren();
    if (wasOpen) refitActive();
    return;
  }

  const drawer = state.drawer;
  const info = drawer.info ?? {};
  const stats = drawer.stats;

  const specRows = [
    ['Host', info.hostname || tab.entry.host],
    ['Address', `${tab.entry.username}@${tab.entry.host}:${tab.entry.port}`],
    ['IP', info.ip],
    ['OS', info.os],
    ['Kernel', info.kernel],
    ['Arch', info.arch],
    ['CPU', info.cpuModel],
    ['Cores', info.cpuCores],
    ['Uptime', info.uptime],
    ['Load', stats?.load || info.load],
  ].filter(([, v]) => v);

  const body = [];
  body.push(el('header', {}, [
    el('h3', {}, 'Server'),
    el('button', { class: 'ghost', onclick: () => loadServerInfo(tab, true) }, 'Refresh'),
  ]));

  if (drawer.loading) body.push(el('div', { class: 'footnote' }, 'Reading server details…'));

  if (specRows.length) {
    body.push(el('div', { class: 'block' }, [
      el('h4', {}, 'Specification'),
      ...specRows.map(([k, v]) => el('div', { class: 'spec' }, [
        el('span', { class: 'k' }, k),
        el('span', { class: 'v' }, v),
      ])),
    ]));
  }

  if (stats) {
    body.push(el('div', { class: 'block' }, [
      el('h4', {}, 'Live usage'),
      meter('CPU', stats.cpuPercent, 100, '', `${stats.cpuPercent.toFixed(0)}%`),
      meter('Memory', stats.memUsedKB, stats.memTotalKB, 'teal',
        `${formatKB(stats.memUsedKB)} / ${formatKB(stats.memTotalKB)}`),
      meter('Disk', stats.diskUsedKB, stats.diskTotalKB, 'violet',
        `${formatKB(stats.diskUsedKB)} / ${formatKB(stats.diskTotalKB)}`),
      el('div', { class: 'net' }, [
        el('div', { class: 'pill' }, ['Received', el('b', {}, formatBytes(stats.rxBytes))]),
        el('div', { class: 'pill' }, ['Sent', el('b', {}, formatBytes(stats.txBytes))]),
      ]),
    ]));
  }

  if (drawer.error) body.push(el('div', { class: 'footnote error' }, drawer.error));
  if (!specRows.length && !stats && !drawer.loading && !drawer.error) {
    body.push(el('div', { class: 'footnote' }, 'No server details available.'));
  }

  ui.drawerMount.replaceChildren(el('aside', { class: 'drawer' }, body));
  if (!wasOpen) refitActive();
}

function setError(message) {
  state.error = message;
  if (!ui.built) {
    // The workspace error bar does not exist before unlock, so the message has to land on the
    // unlock card instead; without this an unlock failure was recorded but never shown.
    fillAlert(ui.unlockError, message);
    return;
  }
  fillAlert(ui.errorBar, message);
  ui.errorBar.style.display = message ? 'block' : 'none';
}

// --- unlock screen -------------------------------------------------------------------------

function renderUnlock() {
  const password = el('input', { type: 'password', placeholder: 'Master password' });
  const submit = () => {
    // The failure is reported asynchronously; clear the old message so a retry does not show a
    // stale error while the unlock is still running.
    fillAlert(ui.unlockError, null);
    unlock(password.value);
  };
  password.addEventListener('keydown', (e) => { if (e.key === 'Enter') submit(); });
  ui.unlockError = el('div', { class: 'unlock-error' });
  fillAlert(ui.unlockError, state.error);

  app.replaceChildren(
    el('div', { class: 'unlock-wrap' }, [
      el('div', { class: 'unlock' }, [
        brandMark(),
        el('h1', {}, state.vaultExists ? 'Unlock your vault' : 'Create a master password'),
        el('p', { class: 'muted' }, state.vaultExists
          ? 'Nothing in the vault is readable without it.'
          : 'It encrypts the credentials for every VM you store.'),
        el('div', { class: 'field' }, [password]),
        el('div', { class: 'row' }, [
          el('button', { class: 'primary', onclick: submit }, state.vaultExists ? 'Unlock' : 'Create'),
        ]),
        ui.unlockError,
      ]),
    ]),
  );
  password.focus();
}

// --- boot ----------------------------------------------------------------------------------

async function boot() {
  try {
    const status = await Status();
    state.vaultExists = status.exists;
  } catch (err) {
    state.error = String(err);
  }
  renderUnlock();
}

window.addEventListener('resize', () => refitActive());
// One outside-click handler for the settings menu, for the life of the app. Registering it per
// shell build leaked a listener on every lock/unlock cycle.
document.addEventListener('click', () => closeSettingsMenu());

boot();
