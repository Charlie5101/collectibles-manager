'use strict';

/* ------------------------------------------------------------------ *
 * state & helpers
 * ------------------------------------------------------------------ */

const view = document.getElementById('view');
const toastWrap = document.getElementById('toast');
const modalRoot = document.getElementById('modal-root');

const state = {
  meta: null,
  settings: null,
  facets: { brands: [], ips: [], categories: [], scales: [], channels: [], tags: [] },
  filters: {
    q: '', status: '', brand: '', ip: '', category: '', scale: '', channel: '', tag: '',
    priceMin: '', priceMax: '', dateField: '', dateFrom: '', dateTo: '', sort: 'updated', purchaseType: '',
  },
  itemDraft: null,
  amountsHidden: readAmountsHidden(),
  stats: null,
  currentItem: null,
  screenshotting: false,
};

function readAmountsHidden() {
  try {
    return localStorage.getItem('amountsHidden') === '1';
  } catch (e) {
    return false;
  }
}

const $ = (sel, root = document) => root.querySelector(sel);

function h(value) {
  return String(value == null ? '' : value)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

function num(value) {
  const n = Number(value);
  return Number.isFinite(n) ? n : 0;
}

function fmtValue(n) {
  const v = num(n);
  return '¥' + v.toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
}

function fmtShortValue(n) {
  const v = num(n);
  if (Math.abs(v) >= 10000) return '¥' + (v / 10000).toFixed(1) + '万';
  if (Math.abs(v) >= 1000) return '¥' + v.toLocaleString('zh-CN', { maximumFractionDigits: 0 });
  return '¥' + v.toFixed(0);
}

function fmt(n) {
  if (state.amountsHidden) return '¥ ****';
  return fmtValue(n);
}

function fmtShort(n) {
  if (state.amountsHidden) return '¥****';
  return fmtShortValue(n);
}

function fmtAlways(n) {
  return fmtValue(n);
}

function fmtForeign(currency, amount, options = {}) {
  const code = currency || 'CNY';
  if (state.amountsHidden) return code + ' ****';
  return code + ' ' + num(amount).toLocaleString('zh-CN', options);
}

function syncAmountToggleUI() {
  document.querySelectorAll('[data-amount-toggle]').forEach((btn) => {
    btn.classList.toggle('is-hidden', state.amountsHidden);
    btn.title = state.amountsHidden ? '显示金额' : '隐藏金额';
    btn.setAttribute('aria-label', state.amountsHidden ? '显示金额' : '隐藏金额');
    btn.setAttribute('aria-pressed', state.amountsHidden ? 'true' : 'false');
  });
}

async function toggleAmountsHidden() {
  state.amountsHidden = !state.amountsHidden;
  try { localStorage.setItem('amountsHidden', state.amountsHidden ? '1' : '0'); } catch (e) { /* ignore */ }
  syncAmountToggleUI();
  const hash = (location.hash || '#/dashboard').replace(/^#/, '');
  const parts = hash.split('/').filter(Boolean);
  if (parts[0] === 'dashboard') {
    await renderDashboard({ silent: true });
  } else if (parts[0] === 'items' && !parts[1]) {
    await loadItemGrid({ silent: true });
    if (state.stats) updateSidebar(state.stats); else await updateSidebar();
  } else if (parts[0] === 'items' && parts[1] && /^\d+$/.test(parts[1]) && !parts[2]) {
    await renderDetail(parts[1], { silent: true });
    if (state.stats) updateSidebar(state.stats); else await updateSidebar();
  } else if (state.stats) {
    updateSidebar(state.stats);
  } else {
    await updateSidebar();
  }
}

function pct(n) {
  return (num(n)).toFixed(1) + '%';
}

function todayStr() {
  const d = new Date();
  const p = (x) => String(x).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
}

function parseDate(value) {
  if (!value) return null;
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(value);
  if (!m) return null;
  return new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]));
}

function daysFromToday(value) {
  const d = parseDate(value);
  if (!d) return null;
  const now = new Date();
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  return Math.round((d - today) / 86400000);
}

function dueLabel(value) {
  if (!value) return '未设日期';
  const days = daysFromToday(value);
  if (days == null) return value;
  if (days < 0) return `逾期 ${-days} 天`;
  if (days === 0) return '今天到期';
  if (days === 1) return '明天到期';
  if (days <= 30) return `${days} 天后`;
  return value;
}

function monthLabel(month) {
  if (!month) return '';
  const [y, m] = month.split('-');
  return `${y} 年 ${Number(m)} 月`;
}

function statusLabel(key) {
  const item = (state.meta?.statuses || []).find((s) => s.key === key);
  return item ? item.label : key;
}

function purchaseTypeLabel(key) {
  const item = (state.meta?.purchaseTypes || []).find((t) => t.key === key);
  return item ? item.label : (key || '预售');
}

function kindLabel(key) {
  const item = (state.meta?.paymentKinds || []).find((k) => k.key === key);
  return item ? item.label : key;
}

function statusBadge(key) {
  return `<span class="badge status-${h(key)}">${h(statusLabel(key))}</span>`;
}

function kindBadge(key) {
  return `<span class="badge kind-${h(key)}">${h(kindLabel(key))}</span>`;
}

function currencyOptions(selected) {
  const list = state.meta?.currencies || [];
  return list
    .map((c) => `<option value="${h(c.code)}"${c.code === selected ? ' selected' : ''}>${h(c.code)} · ${h(c.name)}</option>`)
    .join('');
}

function currencyOf(code) {
  return (state.meta?.currencies || []).find((c) => c.code === code) || { code: code || 'CNY', rateToCny: 1, symbol: '¥' };
}

function coverHTML(item, cls = 'cover') {
  if (item.cover) {
    return `<div class="${cls}"><img loading="lazy" src="/media/${encodeURIComponent(item.cover)}" alt="${h(item.name)}" /></div>`;
  }
  return `<div class="${cls}"><span class="cover-ph">NO IMAGE</span></div>`;
}

function queryString(obj) {
  const params = new URLSearchParams();
  Object.keys(obj).forEach((key) => {
    if (obj[key] != null && obj[key] !== '') params.set(key, obj[key]);
  });
  const s = params.toString();
  return s ? '?' + s : '';
}

const ITEM_BASE_FIELDS = [
  'name', 'ip', 'brand', 'category', 'scale', 'qty', 'officialPrice', 'officialCurrency',
  'channel', 'orderNo', 'preorderDate', 'releaseDate', 'actualShipDate', 'arrivalDate',
  'status', 'purchaseType', 'note', 'tags',
];

const ITEM_DRAFT_FIELDS = [
  ...ITEM_BASE_FIELDS,
  'depositAmount', 'balanceAmount', 'paymentCurrency', 'balanceStatus', 'balanceDueDate', 'balancePaidDate', 'paymentNote',
  'fullAmount', 'fullStatus', 'fullCurrency', 'fullDate', 'fullNote',
  'shippingAmount', 'shippingStatus', 'shippingDate',
];

function collectItemDraft(form) {
  const draft = {};
  ITEM_DRAFT_FIELDS.forEach((name) => {
    const el = form.elements[name];
    if (el) draft[name] = el.value;
  });
  return draft;
}

async function api(path, options = {}) {
  const opts = { headers: {}, ...options };
  if (opts.body != null && !(opts.body instanceof FormData) && typeof opts.body !== 'string') {
    opts.headers['Content-Type'] = 'application/json';
    opts.body = JSON.stringify(opts.body);
  }
  const res = await fetch(path, opts);
  const type = res.headers.get('content-type') || '';
  let payload = null;
  if (res.status !== 204) {
    payload = type.includes('application/json') ? await res.json() : await res.text();
  }
  if (!res.ok) {
    const message = payload && payload.error ? payload.error : (typeof payload === 'string' && payload ? payload : res.statusText);
    throw new Error(message || '请求失败');
  }
  return payload;
}

async function ensureMeta() {
  if (!state.meta) state.meta = await api('/api/meta');
  return state.meta;
}

function toast(message, type = 'ok') {
  const el = document.createElement('div');
  el.className = 'toast ' + type;
  el.textContent = message;
  toastWrap.appendChild(el);
  setTimeout(() => {
    el.style.opacity = '0';
    el.style.transition = 'opacity .25s';
    setTimeout(() => el.remove(), 260);
  }, 2800);
}

function loading() {
  view.innerHTML = '<div class="loading"><i class="spinner"></i> 正在加载…</div>';
}

function restoreScroll(y) {
  requestAnimationFrame(() => requestAnimationFrame(() => {
    window.scrollTo({ top: y, left: 0, behavior: 'auto' });
  }));
}

function errorView(err) {
  view.innerHTML = `<div class="panel"><div class="empty">
    <div class="empty-icon">⚠</div>
    <div class="empty-title">加载失败</div>
    <div class="empty-text">${h(err.message || err)}</div>
    <button class="btn btn-ghost" onclick="route()">重试</button>
  </div></div>`;
}

function emptyBlock(icon, title, text, action = '') {
  return `<div class="empty"><div class="empty-icon">${icon}</div>
    <div class="empty-title">${h(title)}</div>
    <div class="empty-text">${h(text)}</div>${action}</div>`;
}

function goItem(id) {
  location.hash = '#/items/' + id;
}

/* ------------------------------------------------------------------ *
 * modal & confirm
 * ------------------------------------------------------------------ */

function openModal({ title, body, submitText = '保存', cancelText = '取消', onSubmit = null, wide = false, hideSubmit = false }) {
  modalRoot.innerHTML = `<div class="modal-backdrop" id="modal-backdrop">
    <form class="modal ${wide ? 'wide' : ''}" id="modal-form">
      <div class="modal-head"><h3>${h(title)}</h3><button type="button" class="modal-close" id="modal-x">×</button></div>
      <div class="modal-body">${body}</div>
      <div class="modal-foot">
        <button type="button" class="btn btn-ghost" id="modal-cancel">${h(cancelText)}</button>
        ${hideSubmit ? '' : `<button type="submit" class="btn btn-primary">${h(submitText)}</button>`}
      </div>
    </form>
  </div>`;
  const form = document.getElementById('modal-form');
  document.body.classList.add('modal-open');
  const close = () => { modalRoot.innerHTML = ''; document.body.classList.remove('modal-open'); };
  document.getElementById('modal-x').onclick = close;
  document.getElementById('modal-cancel').onclick = close;
  document.getElementById('modal-backdrop').addEventListener('mousedown', (e) => {
    if (e.target.id === 'modal-backdrop') close();
  });
  form.onsubmit = async (event) => {
    event.preventDefault();
    if (!onSubmit) { close(); return; }
    const button = form.querySelector('button[type="submit"]');
    const original = button.textContent;
    button.disabled = true;
    button.textContent = '处理中…';
    try {
      await onSubmit(form);
      close();
    } catch (err) {
      toast(err.message || String(err), 'error');
      button.disabled = false;
      button.textContent = original;
    }
  };
  const first = form.querySelector('input:not([type=hidden]),select,textarea');
  if (first) setTimeout(() => first.focus(), 60);
  return form;
}

function askConfirm(title, message, confirmText = '确认删除') {
  return new Promise((resolve) => {
    document.body.classList.add('modal-open');
    modalRoot.innerHTML = `<div class="modal-backdrop" id="modal-backdrop">
      <div class="modal" style="width:min(430px,100%)">
        <div class="modal-head"><h3>${h(title)}</h3></div>
        <div class="modal-body"><p class="muted" style="margin:0">${h(message)}</p></div>
        <div class="modal-foot">
          <button class="btn btn-ghost" id="confirm-cancel">取消</button>
          <button class="btn btn-danger" id="confirm-ok">${h(confirmText)}</button>
        </div>
      </div>
    </div>`;
    const close = (value) => { modalRoot.innerHTML = ''; document.body.classList.remove('modal-open'); resolve(value); };
    document.getElementById('confirm-cancel').onclick = () => close(false);
    document.getElementById('confirm-ok').onclick = () => close(true);
    document.getElementById('modal-backdrop').addEventListener('mousedown', (e) => {
      if (e.target.id === 'modal-backdrop') close(false);
    });
  });
}

async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text);
    toast('已复制');
  } catch (e) {
    toast('复制失败，请手动选择', 'error');
  }
}

/* ------------------------------------------------------------------ *
 * sidebar & router
 * ------------------------------------------------------------------ */

async function updateSidebar(stats) {
  try {
    const data = stats || await api('/api/stats');
    state.stats = data;
    const strong = document.querySelector('#side-outstanding strong');
    if (strong) strong.textContent = fmtShort(data.totals.outstanding);
  } catch (e) { /* ignore */ }
}

function setActiveNav(section) {
  document.querySelectorAll('.nav a').forEach((a) => {
    a.classList.toggle('active', a.dataset.nav === section);
  });
}

function route() {
  const hash = (location.hash || '#/dashboard').replace(/^#/, '');
  const parts = hash.split('/').filter(Boolean);
  // Navigating always dismisses any open dialog.
  modalRoot.innerHTML = '';
  document.body.classList.remove('modal-open');
  state.currentItem = null;
  state.screenshotting = false;
  window.scrollTo(0, 0);

  if (parts[0] === 'items' && parts[1] === 'new') {
    setActiveNav('new');
    renderItemForm(null);
  } else if (parts[0] === 'items' && parts[1] && parts[2] === 'edit') {
    setActiveNav('items');
    renderItemForm(parts[1]);
  } else if (parts[0] === 'items' && parts[1]) {
    setActiveNav('items');
    renderDetail(parts[1]);
  } else if (parts[0] === 'items') {
    setActiveNav('items');
    renderItems();
  } else if (parts[0] === 'settings') {
    setActiveNav('settings');
    renderSettings();
  } else {
    setActiveNav('dashboard');
    renderDashboard();
  }
}

window.addEventListener('hashchange', route);
window.addEventListener('DOMContentLoaded', async () => {
  try { await ensureMeta(); } catch (e) { /* pages surface errors */ }
  route();
});

/* ------------------------------------------------------------------ *
 * dashboard
 * ------------------------------------------------------------------ */

function barRow(label, value, max, cls = '') {
  const width = max > 0 ? Math.max(0, Math.min(100, (value / max) * 100)) : 0;
  return `<div class="bar-row">
    <span class="bar-label">${h(label)}</span>
    <div class="bar-track"><div class="bar-fill ${cls}" style="width:${width.toFixed(1)}%"></div></div>
    <span class="bar-value">${value > 0 ? fmtShort(value) : '—'}</span>
  </div>`;
}

function delayLabel(row) {
  if (row.dateMissing) return '未设实际出货日期 · 暂不计逾期';
  if (row.dueDate) return `延期至 ${row.dueDate}`;
  return '待定 · 暂不计逾期';
}

function dueList(rows) {
  if (!rows || rows.length === 0) return '';
  return `<div class="due-list">` + rows.map((row) => {
    const overdue = row.days < 0 && !row.delayed;
    const delayed = !!row.delayed;
    const dateText = delayed ? delayLabel(row) : dueLabel(row.dueDate);
    return `<div class="due-row">
      <div class="due-main">
        <div class="due-name"><a href="#/items/${row.itemId}">${h(row.itemName || '未命名')}</a></div>
        <div class="due-meta">
          ${row.brand ? `<span>${h(row.brand)}</span>` : ''}
          ${row.ip ? `<span>${h(row.ip)}</span>` : ''}
          <span>${h(kindLabel(row.kind))}</span>
          <span class="${overdue ? 'red' : (delayed ? 'gold' : '')}">${h(dateText)}</span>
          ${delayed && row.originalDue ? `<span class="muted">原应付 ${h(row.originalDue)}</span>` : ''}
          ${delayed && row.actualShipDate ? `<span class="muted">出货 ${h(row.actualShipDate)}</span>` : ''}
        </div>
      </div>
      <div class="due-amount">
        <strong class="${overdue ? 'red' : (delayed ? 'gold' : '')}">${fmt(row.amountCny)}</strong>
        <span>${h(fmtForeign(row.currency, row.amount))}</span>
      </div>
    </div>`;
  }).join('') + '</div>';
}

async function refreshRatesAndReload() {
  try {
    toast('正在联网更新汇率…');
    const res = await api('/api/rates/refresh', { method: 'POST' });
    state.meta = null;
    await ensureMeta();
    toast(res.updatedAt ? '汇率已更新' : '汇率已更新');
    const hash = location.hash || '#/dashboard';
    if (hash.startsWith('#/settings')) {
      await renderSettings({ silent: true });
    } else if (hash === '#/items' || hash.startsWith('#/items?')) {
      await renderItems({ silent: true });
    } else if (hash.startsWith('#/dashboard')) {
      await renderDashboard({ silent: true });
    } else {
      route();
    }
  } catch (err) {
    toast(err.message, 'error');
  }
}

async function renderDashboard(options = {}) {
  const silent = !!options.silent;
  const scrollY = window.scrollY;
  if (!silent) loading();
  try {
    const stats = await api('/api/stats');
    state.stats = stats;
    updateSidebar(stats);
    const t = stats.totals;

    const cash = [
      { label: '已逾期', value: t.overdue, cls: 'red' },
      { label: '延期/待定', value: t.delayedUndated, cls: 'slate' },
      { label: '30 天内', value: t.next30, cls: 'gold' },
      { label: '31–60 天', value: Math.max(0, t.next60 - t.next30), cls: 'gold' },
      { label: '61–90 天', value: Math.max(0, t.next90 - t.next60), cls: 'slate' },
      { label: '90 天以后', value: Math.max(0, t.outstanding - t.overdue - t.delayedUndated - t.next90), cls: 'slate' },
    ];
    const cashMax = Math.max(1, ...cash.map((c) => c.value));

    const monthRows = stats.months.map((m) => {
      const width = t.outstanding > 0 ? (m.amount / t.outstanding) * 100 : 0;
      return `<tr>
        <td class="nowrap">${h(monthLabel(m.month))}${m.overdue ? ' <span class="badge status-cancelled" style="margin-left:6px">已过</span>' : ''}</td>
        <td class="num">${m.count}</td>
        <td class="num">${fmt(m.amount)}</td>
        <td style="width:32%"><div class="month-bar ${m.overdue ? 'overdue' : ''}"><i style="width:${Math.min(100, width).toFixed(1)}%"></i></div></td>
      </tr>`;
    }).join('');

    const compositionColors = { deposit: '#26559a', balance: '#1f7a4d', shipping: '#0f766e', other: '#586274', unpaid: '#a9741c' };
    const compositionTotal = stats.composition.reduce((sum, row) => sum + row.amount, 0);
    const stack = compositionTotal > 0
      ? stats.composition.map((row) => `<div class="stack-seg" title="${h(row.label)} ${fmt(row.amount)}" style="width:${(row.amount / compositionTotal * 100).toFixed(2)}%;background:${compositionColors[row.key] || '#999'}"></div>`).join('')
      : '';
    const legend = stats.composition.map((row) => `<div class="legend-item">
      <span class="dot" style="background:${compositionColors[row.key] || '#999'}"></span>
      <span>${h(row.label)}</span>
      <span class="legend-value">${fmt(row.amount)} · ${pct(row.percent)}</span>
    </div>`).join('');

    const distBlock = (rows) => {
      if (!rows.length) return '<div class="empty" style="padding:18px 0"><div class="empty-text" style="margin:0">暂无待付款项</div></div>';
      const max = Math.max(1, ...rows.map((r) => r.amount));
      return `<div class="bars">` + rows.map((row) => barRow(row.label, row.amount, max)).join('') + `</div>`;
    };

    const topBlock = stats.topItems.length
      ? `<div class="top-items">` + stats.topItems.map((item) => `<a class="top-item" href="#/items/${item.id}">
          <span class="top-cover">${item.cover ? `<img src="/media/${encodeURIComponent(item.cover)}" alt="">` : '藏'}</span>
          <span class="top-main"><span class="top-name">${h(item.name)}</span><span class="top-meta">${h(item.brand || '—')}${item.ip ? ' · ' + h(item.ip) : ''}</span></span>
          <span class="top-amount">${fmt(item.outstanding)}<span class="${item.overdue ? 'red' : (item.delayed ? 'gold' : '')}">${item.delayed ? h(item.dateMissing ? '未出货 · 暂不计逾期' : (item.nextDue ? '延期至 ' + item.nextDue : '延期/待定')) : h(dueLabel(item.nextDue))}</span></span>
        </a>`).join('') + `</div>`
      : '<div class="empty" style="padding:18px 0"><div class="empty-text" style="margin:0">当前没有待付款项</div></div>';

    const missingItems = stats.missing || [];
    const missingBlock = missingItems.length
      ? `<div class="due-list">` + missingItems.map((item) => `<a class="due-row" href="#/items/${item.id}">
          <div class="due-main">
            <div class="due-name">${h(item.name)}</div>
            <div class="due-meta">
              <span>${h(item.brand || '—')}</span>
              ${item.ip ? `<span>${h(item.ip)}</span>` : ''}
              <span>已付定金 ${fmt(item.paid)}</span>
            </div>
          </div>
          <div class="due-amount"><strong class="gold">去补录</strong><span>→</span></div>
        </a>`).join('') + `</div>`
      : '<div class="empty" style="padding:18px 0"><div class="empty-text" style="margin:0">没有待补尾款的收藏</div></div>';

    const delayedRows = stats.delayed || [];
    const delayedBlock = delayedRows.length
      ? dueList(delayedRows.slice(0, 8))
      : emptyBlock('◷', '没有货品延期', '实际出货后 7 天内未付的尾款会显示在这里');

    const summaryParts = [];
    if (t.balanceMissingCount > 0) summaryParts.push(`${t.balanceMissingCount} 件待补尾款`);
    if (t.delayedCount > 0) summaryParts.push(`${t.delayedCount} 笔货品延期`);
    if (t.unrecordedCount > 0) summaryParts.push(`${t.unrecordedCount} 件还未记录款项`);
    if (t.unpaidItemCount > 0) summaryParts.push(`${t.unpaidItemCount} 件仍有待付款项`);
    const pageSummary = t.itemCount === 0
      ? '还没有收藏品，点击右上角新增第一件收藏'
      : `共 ${t.itemCount} 件收藏` + (summaryParts.length ? ` · ${summaryParts.join(' · ')}` : ' · 当前没有待付款项');

    view.innerHTML = `
      <div class="page-head">
        <div>
          <div class="eyebrow">Balance Overview</div>
          <h1 class="page-title">尾款看板</h1>
          <p class="page-sub">今天是 ${h(stats.today)} · ${pageSummary}</p>
        </div>
        <div class="page-actions">
          <button class="btn btn-ghost" onclick="refreshRatesAndReload()">更新汇率</button>
          <a class="btn btn-primary" href="#/items/new">＋ 新增收藏</a>
        </div>
      </div>

      <section class="kpi-grid">
        <div class="kpi is-gold">
          <div class="kpi-label">待付总额</div>
          <div class="kpi-value">${fmt(t.outstanding)}</div>
          <div class="kpi-sub"><span>尾款 <b>${fmt(t.outstandingBalance)}</b></span><span>${t.unpaidCount} 笔待付</span>${t.balanceMissingCount ? `<span>${t.balanceMissingCount} 件待补</span>` : ''}</div>
        </div>
        <div class="kpi ${t.overdue > 0 ? 'is-red' : ''}">
          <div class="kpi-label">本月应付</div>
          <div class="kpi-value">${fmt(t.thisMonth)}</div>
          <div class="kpi-sub"><span class="${t.overdue > 0 ? 'red' : ''}">逾期 <b>${fmt(t.overdue)}</b></span><span>${t.overdueCount} 笔</span>${t.delayedCount ? `<span class="gold">延期 ${t.delayedCount} 笔</span>` : ''}</div>
        </div>
        <div class="kpi">
          <div class="kpi-label">未来 30 天</div>
          <div class="kpi-value">${fmt(t.next30)}</div>
          <div class="kpi-sub"><span>60 天 ${fmtShort(t.next60)}</span><span>90 天 ${fmtShort(t.next90)}</span></div>
        </div>
        <div class="kpi is-green">
          <div class="kpi-label">总成本</div>
          <div class="kpi-value">${fmt(t.totalCost)}</div>
          <div class="kpi-sub"><span>已付 <b>${fmt(t.paidTotal)}</b></span><span>${t.totalCost > 0 ? pct(t.paidTotal / t.totalCost * 100) : '0%'} 进度</span></div>
        </div>
      </section>

      <div class="panel-grid">
        <section class="panel">
          <div class="panel-head"><div><h2 class="panel-title">现金流预测</h2><p class="panel-sub">按应付日期统计的未付款项</p></div></div>
          <div class="panel-body"><div class="bars">
            ${cash.map((c) => barRow(c.label, c.value, cashMax, c.cls)).join('')}
          </div></div>
        </section>

        <section class="panel">
          <div class="panel-head"><div><h2 class="panel-title">成本构成</h2><p class="panel-sub">已付定金 / 尾款 / 运费 与待付款项</p></div></div>
          <div class="panel-body">
            <div class="stacked">${stack}</div>
            <div class="legend">${legend}</div>
          </div>
        </section>

        <section class="panel">
          <div class="panel-head"><div><h2 class="panel-title">按应付月份分组</h2><p class="panel-sub">尾款、运费及其他未付款项的月度分布</p></div></div>
          <div class="panel-body">
            ${stats.months.length ? `<div class="table-wrap"><table class="month-table">
              <thead><tr><th>月份</th><th class="num">笔数</th><th class="num">待付金额</th><th>占比</th></tr></thead>
              <tbody>${monthRows}</tbody>
            </table></div>` : emptyBlock('◷', '暂无待付款项', '新增收藏品并添加尾款后，这里会按月份自动汇总')}
          </div>
        </section>

        <section class="panel">
          <div class="panel-head">
            <div><h2 class="panel-title">逾期提醒</h2><p class="panel-sub">超过应付日期或出货宽限后仍未付的款项</p></div>
            ${stats.overdue.length ? `<span class="badge status-cancelled">${stats.overdue.length} 笔</span>` : ''}
          </div>
          <div class="panel-body">${stats.overdue.length ? dueList(stats.overdue) : emptyBlock('✓', '没有逾期款项', '保持得很好，所有应付日期都还未超期')}</div>
        </section>

        <section class="panel">
          <div class="panel-head">
            <div><h2 class="panel-title">货品延期</h2><p class="panel-sub">未出货或已出货仍在 7 天宽限期内</p></div>
            ${delayedRows.length ? `<span class="badge status-balance_due">${delayedRows.length} 笔</span>` : ''}
          </div>
          <div class="panel-body">${delayedBlock}</div>
        </section>

        <section class="panel">
          <div class="panel-head">
            <div><h2 class="panel-title">待补尾款</h2><p class="panel-sub">已付定金，但还未记录尾款金额</p></div>
            ${missingItems.length ? `<span class="badge status-balance_missing">${missingItems.length} 件</span>` : ''}
          </div>
          <div class="panel-body">${missingBlock}</div>
        </section>

        <section class="panel">
          <div class="panel-head"><div><h2 class="panel-title">即将到期</h2><p class="panel-sub">未付款项按到期时间排序</p></div></div>
          <div class="panel-body">${stats.upcoming.length ? dueList(stats.upcoming.slice(0, 8)) : emptyBlock('◷', '暂无即将到期', '没有设置应付日期的未付款项')}</div>
        </section>

        <section class="panel">
          <div class="panel-head"><div><h2 class="panel-title">待付金额最高的收藏</h2><p class="panel-sub">按剩余待付金额排序</p></div><a class="link-btn" href="#/items">查看全部 →</a></div>
          <div class="panel-body">${topBlock}</div>
        </section>

        <section class="panel">
          <div class="panel-head"><div><h2 class="panel-title">厂商分布</h2><p class="panel-sub">待付金额按厂商汇总</p></div></div>
          <div class="panel-body">${distBlock(stats.byBrand)}</div>
        </section>

        <section class="panel">
          <div class="panel-head"><div><h2 class="panel-title">IP / 系列分布</h2><p class="panel-sub">待付金额按 IP 或系列汇总</p></div></div>
          <div class="panel-body">${distBlock(stats.byIp)}</div>
        </section>
      </div>
    `;
    if (silent) restoreScroll(scrollY);
  } catch (err) {
    errorView(err);
  }
}

/* ------------------------------------------------------------------ *
 * items list
 * ------------------------------------------------------------------ */

async function loadFacets() {
  try { state.facets = await api('/api/facets'); } catch (e) { /* ignore */ }
}

async function renderItems(options = {}) {
  const silent = !!options.silent;
  const scrollY = window.scrollY;
  if (!silent) loading();
  try {
    await loadFacets();
    renderItemsShell();
    await loadItemGrid();
    if (silent) restoreScroll(scrollY);
  } catch (err) {
    errorView(err);
  }
}

function renderItemsShell() {
  const statusOptions = (state.meta?.statuses || []).map((s) => `<option value="${h(s.key)}">${h(s.label)}</option>`).join('');
  const purchaseTypeOptions = (state.meta?.purchaseTypes || []).map((t) => `<option value="${h(t.key)}">${h(t.label)}</option>`).join('');
  const optionList = (values, allLabel) => `<option value="">${h(allLabel)}</option>` + values.map((v) => `<option value="${h(v)}">${h(v)}</option>`).join('');
  const brandOptions = optionList(state.facets.brands, '全部厂商');
  const ipOptions = optionList(state.facets.ips, '全部 IP');
  const categoryOptions = optionList(state.facets.categories, '全部分类');
  const scaleOptions = optionList(state.facets.scales, '全部比例');
  const channelOptions = optionList(state.facets.channels, '全部渠道');
  const tagOptions = optionList(state.facets.tags, '全部标签');
  const dateFields = [
    ['preorder', '下单日期'],
    ['release', '预计出货'],
    ['actualShip', '实际出货'],
    ['arrival', '到货日期'],
    ['created', '添加时间'],
  ];
  const dateFieldOptions = `<option value="">不限日期</option>` + dateFields.map(([key, label]) => `<option value="${h(key)}">${h(label)}</option>`).join('');
  view.innerHTML = `
    <div class="page-head">
      <div>
        <div class="eyebrow">Collection Library</div>
        <h1 class="page-title">收藏品库</h1>
        <p class="page-sub">管理收藏信息、图片与每一笔定金 / 尾款</p>
      </div>
      <div class="page-actions">
        <button class="btn btn-ghost" type="button" onclick="openBulkRename()">批量修改</button>
        <a class="btn btn-primary" href="#/items/new">＋ 新增收藏</a>
      </div>
    </div>
    <div class="toolbar filter-row">
      <div class="search-box"><input id="f-q" type="text" placeholder="搜索名称、IP、厂商、标签…" value="${h(state.filters.q)}"></div>
      <select id="f-status"><option value="">全部状态</option>${statusOptions}</select>
      <select id="f-purchase-type"><option value="">全部类型</option>${purchaseTypeOptions}</select>
      <select id="f-category">${categoryOptions}</select>
      <select id="f-brand">${brandOptions}</select>
      <select id="f-ip">${ipOptions}</select>
      <select id="f-sort">
        <optgroup label="时间">
          <option value="updated">最近更新</option>
          <option value="created">最近添加</option>
          <option value="preorder_desc">下单日期 新→旧</option>
          <option value="preorder_asc">下单日期 旧→新</option>
          <option value="arrival_desc">到货日期 新→旧</option>
          <option value="release_asc">预计出货 近→远</option>
          <option value="actual_ship_desc">实际出货 新→旧</option>
        </optgroup>
        <optgroup label="名称与价格">
          <option value="name">名称 A-Z</option>
          <option value="name_desc">名称 Z-A</option>
          <option value="price">官方价 高→低</option>
          <option value="price_asc">官方价 低→高</option>
        </optgroup>
        <optgroup label="属性">
          <option value="status">状态</option>
          <option value="category">分类</option>
          <option value="brand">厂商</option>
          <option value="ip">IP / 系列</option>
          <option value="scale">比例 / 尺寸</option>
        </optgroup>
        <optgroup label="自定义">
          <option value="manual">自定义排序（拖拽）</option>
        </optgroup>
      </select>
      <button id="f-clear" class="btn btn-ghost btn-sm" type="button">清空筛选</button>
    </div>
    <div class="toolbar filter-row filter-more">
      <select id="f-scale">${scaleOptions}</select>
      <select id="f-channel">${channelOptions}</select>
      <select id="f-tag">${tagOptions}</select>
      <div class="range-group">
        <span class="range-label">官方价 ¥</span>
        <input id="f-price-min" type="number" min="0" step="0.01" placeholder="最低价">
        <span class="range-sep">—</span>
        <input id="f-price-max" type="number" min="0" step="0.01" placeholder="最高价">
      </div>
      <select id="f-date-field">${dateFieldOptions}</select>
      <input id="f-date-from" type="date" title="开始日期">
      <span class="range-sep">—</span>
      <input id="f-date-to" type="date" title="结束日期">
    </div>
    <div id="manual-sort-hint" class="sort-hint" style="display:none"></div>
    <div id="item-grid" class="item-grid"></div>
  `;
  const sel = {
    status: $('#f-status', view),
    purchaseType: $('#f-purchase-type', view),
    category: $('#f-category', view),
    brand: $('#f-brand', view),
    ip: $('#f-ip', view),
    scale: $('#f-scale', view),
    channel: $('#f-channel', view),
    tag: $('#f-tag', view),
    sort: $('#f-sort', view),
    dateField: $('#f-date-field', view),
  };
  const priceMin = $('#f-price-min', view);
  const priceMax = $('#f-price-max', view);
  const dateFrom = $('#f-date-from', view);
  const dateTo = $('#f-date-to', view);

  Object.keys(sel).forEach((key) => { sel[key].value = state.filters[key]; });
  priceMin.value = state.filters.priceMin;
  priceMax.value = state.filters.priceMax;
  dateFrom.value = state.filters.dateFrom;
  dateTo.value = state.filters.dateTo;

  const syncDateInputs = () => {
    const enabled = !!sel.dateField.value;
    dateFrom.disabled = !enabled;
    dateTo.disabled = !enabled;
    if (!enabled) {
      dateFrom.value = '';
      dateTo.value = '';
      state.filters.dateFrom = '';
      state.filters.dateTo = '';
    }
  };
  syncDateInputs();

  let timer = null;
  const scheduleLoad = () => {
    clearTimeout(timer);
    timer = setTimeout(() => loadItemGrid({ silent: true }), 220);
  };

  $('#f-q', view).addEventListener('input', (e) => {
    state.filters.q = e.target.value.trim();
    scheduleLoad();
  });
  Object.keys(sel).forEach((key) => {
    sel[key].addEventListener('change', () => {
      state.filters[key] = sel[key].value;
      if (key === 'dateField') {
        syncDateInputs();
        loadItemGrid({ silent: true });
      } else {
        loadItemGrid({ silent: true });
      }
    });
  });
  priceMin.addEventListener('input', () => {
    state.filters.priceMin = priceMin.value.trim();
    scheduleLoad();
  });
  priceMax.addEventListener('input', () => {
    state.filters.priceMax = priceMax.value.trim();
    scheduleLoad();
  });
  dateFrom.addEventListener('change', () => {
    state.filters.dateFrom = dateFrom.value;
    loadItemGrid({ silent: true });
  });
  dateTo.addEventListener('change', () => {
    state.filters.dateTo = dateTo.value;
    loadItemGrid({ silent: true });
  });
  $('#f-clear', view).addEventListener('click', () => {
    state.filters = {
      q: '', status: '', brand: '', ip: '', category: '', scale: '', channel: '', tag: '',
      priceMin: '', priceMax: '', dateField: '', dateFrom: '', dateTo: '', sort: 'updated', purchaseType: '',
    };
    $('#f-q', view).value = '';
    Object.keys(sel).forEach((key) => { sel[key].value = state.filters[key]; });
    priceMin.value = '';
    priceMax.value = '';
    dateFrom.value = '';
    dateTo.value = '';
    syncDateInputs();
    loadItemGrid({ silent: true });
  });
}

function hasActiveFilters() {
  const f = state.filters;
  return ['q', 'status', 'purchaseType', 'brand', 'ip', 'category', 'scale', 'channel', 'tag',
    'priceMin', 'priceMax', 'dateField', 'dateFrom', 'dateTo'].some((key) => (f[key] || '') !== '');
}

function setupManualSort(grid) {
  const manual = state.filters.sort === 'manual';
  const filtered = hasActiveFilters();
  const hint = document.getElementById('manual-sort-hint');
  if (hint) {
    hint.style.display = manual ? 'block' : 'none';
    hint.classList.toggle('warn', manual && filtered);
    hint.textContent = !manual
      ? ''
      : (filtered ? '手动排序：清空搜索和筛选条件后，才能拖动卡片调整顺序' : '拖动卡片调整顺序，松开后自动保存');
  }
  const cards = Array.from(grid.querySelectorAll('.item-card'));
  if (!manual || filtered) {
    cards.forEach((card) => {
      card.draggable = false;
      card.classList.remove('draggable', 'dragging', 'drag-over');
    });
    return;
  }

  let draggedId = null;
  let justDragged = false;
  let dropped = false;
  let saving = false;
  let settling = false;
  let lockPoint = null;
  const DEAD_ZONE = 14;
  const MOVE_DISTANCE = 10;

  const capturePositions = () => {
    const positions = new Map();
    grid.querySelectorAll('.item-card').forEach((card) => {
      positions.set(card.dataset.id, card.getBoundingClientRect());
    });
    return positions;
  };
  const animateCards = (before) => {
    const animations = [];
    grid.querySelectorAll('.item-card').forEach((card) => {
      if (card.classList.contains('dragging') || !card.animate) return;
      const old = before.get(card.dataset.id);
      if (!old) return;
      const now = card.getBoundingClientRect();
      const dx = old.left - now.left;
      const dy = old.top - now.top;
      if (!dx && !dy) return;
      animations.push(card.animate(
        [{ transform: `translate(${dx}px, ${dy}px)` }, { transform: 'translate(0, 0)' }],
        { duration: 180, easing: 'cubic-bezier(.2, .7, .2, 1)' },
      ));
    });
    return animations;
  };
  const currentIDs = () => Array.from(grid.querySelectorAll('.item-card')).map((card) => card.dataset.id);
  const saveOrder = async () => {
    if (saving) return;
    saving = true;
    grid.classList.add('sort-saving');
    if (hint) hint.textContent = '正在保存排序…';
    try {
      await api('/api/items/order', { method: 'PUT', body: { ids: currentIDs().map(Number) } });
      toast('排序已保存');
      if (state.filters.sort === 'manual' && !hasActiveFilters()) {
        try {
          const data = await api('/api/items?sort=manual');
          const serverIDs = data.items.map((item) => String(item.id));
          const domIDs = currentIDs();
          const matches = serverIDs.length === domIDs.length && serverIDs.every((id, index) => id === domIDs[index]);
          if (!matches) await loadItemGrid({ silent: true });
        } catch (verifyErr) {
          // The order is already saved; a failed verification must not look
          // like a failed save.
        }
      }
    } catch (err) {
      toast(err.message, 'error');
      await loadItemGrid({ silent: true });
    } finally {
      saving = false;
      grid.classList.remove('sort-saving');
      if (hint) {
        hint.textContent = hasActiveFilters()
          ? '手动排序：清空搜索和筛选条件后，才能拖动卡片调整顺序'
          : '拖动卡片调整顺序，松开后自动保存';
      }
    }
  };

  cards.forEach((card) => {
    card.draggable = true;
    card.classList.add('draggable');
    card.querySelectorAll('img').forEach((img) => { img.draggable = false; });
    card.addEventListener('dragstart', (event) => {
      if (saving) {
        event.preventDefault();
        return;
      }
      draggedId = Number(card.dataset.id);
      justDragged = true;
      dropped = false;
      settling = false;
      lockPoint = null;
      card.classList.add('dragging');
      if (event.dataTransfer) {
        event.dataTransfer.effectAllowed = 'move';
        event.dataTransfer.setData('text/plain', String(draggedId));
      }
    });
    card.addEventListener('dragend', async () => {
      card.classList.remove('dragging');
      settling = false;
      lockPoint = null;
      grid.querySelectorAll('.drag-over').forEach((el) => el.classList.remove('drag-over'));
      if (!dropped) await loadItemGrid({ silent: true });
      setTimeout(() => { justDragged = false; }, 120);
    });
    card.addEventListener('dragover', (event) => {
      if (!draggedId || saving || settling) return;
      if (lockPoint && Math.hypot(event.clientX - lockPoint.x, event.clientY - lockPoint.y) < MOVE_DISTANCE) return;
      event.preventDefault();
      const targetId = Number(card.dataset.id);
      if (targetId === draggedId) return;
      const dragged = grid.querySelector('.item-card.dragging');
      if (!dragged || dragged === card) return;
      const rect = card.getBoundingClientRect();
      const mid = rect.left + rect.width / 2;
      if (Math.abs(event.clientX - mid) < DEAD_ZONE) return;
      const after = event.clientX > mid;
      const before = capturePositions();
      let moved = false;
      if (after) {
        if (card.nextElementSibling !== dragged) {
          card.parentNode.insertBefore(dragged, card.nextElementSibling);
          moved = true;
        }
      } else if (card.previousElementSibling !== dragged) {
        card.parentNode.insertBefore(dragged, card);
        moved = true;
      }
      if (!moved) return;
      lockPoint = { x: event.clientX, y: event.clientY };
      const animations = animateCards(before);
      if (animations.length > 0) {
        settling = true;
        const waits = animations.map((animation) => (
          animation.finished ? animation.finished.catch(() => {}) : Promise.resolve()
        ));
        Promise.all(waits).finally(() => { settling = false; });
      }
    });
    card.addEventListener('drop', (event) => {
      event.preventDefault();
      if (!draggedId) return;
      dropped = true;
      saveOrder();
    });
    card.addEventListener('click', (event) => {
      if (!justDragged) return;
      event.preventDefault();
      event.stopPropagation();
    });
  });
}

function openBulkRename() {
  const fields = [
    { key: 'ip', label: 'IP / 系列', values: state.facets.ips, param: 'ip' },
    { key: 'brand', label: '厂商', values: state.facets.brands, param: 'brand' },
    { key: 'category', label: '分类', values: state.facets.categories, param: 'category' },
    { key: 'channel', label: '购买渠道', values: state.facets.channels, param: 'channel' },
    { key: 'tag', label: '标签', values: state.facets.tags, param: 'tag' },
  ];
  const body = `
    <div class="form-grid two">
      <div class="field"><label>修改字段</label>
        <select name="field">${fields.map((f) => `<option value="${h(f.key)}">${h(f.label)}</option>`).join('')}</select>
      </div>
      <div class="field"><label>原值</label><select name="from"></select></div>
      <div class="field span-2"><label>新值</label><input name="to" type="text" placeholder="留空则清空该字段"><div class="field-hint" id="bulk-hint"></div></div>
      <div class="field span-2"><div id="bulk-preview" class="bulk-preview">请选择原值</div></div>
      <div class="field span-2" id="bulk-clear-confirm" style="display:none">
        <label class="check-row"><input type="checkbox" name="confirmClear"> <span id="bulk-clear-label">我确认要清空该字段</span></label>
      </div>
    </div>`;
  let previewCount = 0;
  let previewSeq = 0;
  const form = openModal({
    title: '批量修改',
    body,
    submitText: '开始修改',
    onSubmit: async (form) => {
      const config = fields.find((f) => f.key === form.elements.field.value);
      const from = form.querySelector('[name="from"]').value;
      const to = form.querySelector('[name="to"]').value.trim();
      if (!config || !from) throw new Error('请选择要修改的原值');
      if (config.key === 'tag' && /[，,、]/.test(to)) throw new Error('标签新值不能包含逗号');
      if (previewCount <= 0) throw new Error('没有找到可修改的收藏');
      if (to === '' && !form.elements.confirmClear.checked) throw new Error('请先勾选确认清空');
      const result = await api('/api/items/bulk-rename', {
        method: 'POST',
        body: { field: config.key, from, to },
      });
      toast(`已修改 ${result.updated} 件收藏`);
      if ((state.filters[config.key] || '') === from) {
        state.filters[config.key] = to;
      }
      await renderItems({ silent: true });
    },
  });

  const fieldSelect = form.elements.field;
  const fromSelect = form.querySelector('[name="from"]');
  const toInput = form.querySelector('[name="to"]');
  const hint = document.getElementById('bulk-hint');
  const preview = document.getElementById('bulk-preview');
  const clearRow = document.getElementById('bulk-clear-confirm');
  const confirmClear = form.elements.confirmClear;
  const submit = form.querySelector('button[type="submit"]');

  const config = () => fields.find((f) => f.key === fieldSelect.value) || fields[0];
  const updateSubmitState = () => {
    const to = toInput.value.trim();
    const isClear = to === '';
    const tagComma = fieldSelect.value === 'tag' && /[，,、]/.test(to);
    clearRow.style.display = isClear && fromSelect.value ? '' : 'none';
    if (!isClear) confirmClear.checked = false;
    if (submit && !submit.dataset.busy) {
      submit.disabled = previewCount <= 0 || tagComma || (isClear && !confirmClear.checked);
    }
  };
  const loadPreview = async () => {
    const c = config();
    const value = fromSelect.value;
    const seq = ++previewSeq;
    previewCount = 0;
    preview.classList.remove('warn');
    if (!value) {
      preview.textContent = '请选择原值';
      updateSubmitState();
      return;
    }
    preview.textContent = '正在统计…';
    try {
      const data = await api('/api/items?' + c.param + '=' + encodeURIComponent(value));
      if (seq !== previewSeq) return;
      previewCount = num(data.total);
      preview.textContent = previewCount > 0
        ? `将修改 ${previewCount} 件收藏的「${value}」`
        : `没有找到使用「${value}」的收藏`;
      preview.classList.toggle('warn', previewCount === 0);
    } catch (err) {
      if (seq !== previewSeq) return;
      previewCount = 0;
      preview.textContent = err.message;
      preview.classList.add('warn');
    }
    updateSubmitState();
  };
  const refreshFrom = () => {
    const c = config();
    const values = c.values || [];
    fromSelect.innerHTML = `<option value="">请选择原值</option>` +
      values.map((v) => `<option value="${h(v)}">${h(v)}</option>`).join('');
    toInput.value = '';
    confirmClear.checked = false;
    hint.textContent = c.key === 'tag'
      ? '按完整标签替换；留空会删除该标签'
      : '留空会清空该字段，需要勾选确认';
    const clearLabel = document.getElementById('bulk-clear-label');
    if (clearLabel) {
      clearLabel.textContent = c.key === 'tag' ? '我确认要删除这个标签' : '我确认要清空该字段';
    }
    loadPreview();
  };

  fieldSelect.addEventListener('change', refreshFrom);
  fromSelect.addEventListener('change', loadPreview);
  toInput.addEventListener('input', updateSubmitState);
  confirmClear.addEventListener('change', updateSubmitState);
  refreshFrom();
}

let itemGridSeq = 0;

async function loadItemGrid(options = {}) {
  const silent = !!options.silent;
  const grid = document.getElementById('item-grid');
  if (!grid) return;
  const scrollY = window.scrollY;
  const seq = ++itemGridSeq;
  if (silent) grid.classList.add('is-reloading');
  else grid.innerHTML = '<div class="loading" style="grid-column:1/-1"><i class="spinner"></i> 加载中…</div>';
  try {
    const data = await api('/api/items' + queryString(state.filters));
    if (seq !== itemGridSeq) return;
    if (!data.items.length) {
      grid.innerHTML = `<div style="grid-column:1/-1">${emptyBlock('▦', '没有找到收藏品', state.filters.q ? '换个关键词试试，或清空筛选条件' : '点击右上角「新增收藏」开始记录第一件收藏', '<a class="btn btn-primary" href="#/items/new">＋ 新增收藏</a>')}</div>`;
      setupManualSort(grid);
      restoreScroll(scrollY);
      return;
    }
    grid.innerHTML = data.items.map((item) => {
      const money = item.money || {};
      const paymentCount = num(money.paymentCount);
      const owing = num(money.unpaid) > 0;
      const settledStatuses = ['arrived', 'sold', 'balance_paid', 'full_paid'];
      const settled = !owing && paymentCount > 0 && settledStatuses.includes(item.status);
      let primary;
      let sub;
      let primaryClass;
      if (owing) {
        primary = fmt(money.unpaid);
        sub = '待付';
        primaryClass = 'gold';
      } else if (item.status === 'balance_missing') {
        primary = '待补尾款';
        sub = '已付定金，待补录尾款';
        primaryClass = 'gold';
      } else if (paymentCount === 0) {
        primary = '未记录款项';
        sub = '尚未添加定金/尾款';
        primaryClass = 'muted';
      } else if (settled) {
        primary = '已结清';
        sub = '总成本 ' + fmtShort(money.total);
        primaryClass = 'green';
      } else {
        primary = statusLabel(item.status);
        sub = '尚未结清';
        primaryClass = 'muted';
      }
      const hint = !owing && item.status === 'balance_missing'
        ? 'title="进入详情补录尾款"'
        : (!owing && paymentCount === 0 ? 'title="进入详情添加定金或尾款"' : '');
      let dueTagClass = '';
      let dueTagText = item.status === 'balance_missing' ? '去补录' : statusLabel(item.status);
      if (owing) {
        if (money.overdue) {
          dueTagClass = 'overdue';
          dueTagText = dueLabel(money.nextDue);
        } else if (money.delayed) {
          dueTagClass = 'delayed';
          dueTagText = money.dateMissing
            ? '未出货 · 暂不计逾期'
            : (money.nextDue ? `延期至 ${money.nextDue}` : '延期/待定');
        } else {
          dueTagText = dueLabel(money.nextDue);
        }
      }
      return `<a class="item-card" data-id="${item.id}" href="#/items/${item.id}">
        <div class="cover">
          ${item.cover ? `<img loading="lazy" src="/media/${encodeURIComponent(item.cover)}" alt="${h(item.name)}">` : '<span class="cover-ph">NO IMAGE</span>'}
          <span class="badge status-${h(item.status)}" style="position:absolute;left:10px;top:10px">${h(statusLabel(item.status))}</span>
          ${item.purchaseType === 'instock' ? '<span class="badge badge-plain" style="position:absolute;left:auto;right:10px;top:10px">现货</span>' : ''}
        </div>
        <div class="item-body">
          <div class="item-title">${h(item.name)}</div>
          <div class="item-meta">${h(item.brand || '—')}${item.ip ? ' · ' + h(item.ip) : ''}${item.scale ? ' · ' + h(item.scale) : ''}${item.category ? ' · ' + h(item.category) : ''}</div>
          <div class="item-foot">
            <div class="item-money ${primaryClass}" ${hint}>${primary}<small>${sub}</small></div>
            <div class="due-tag ${dueTagClass}">${h(dueTagText)}</div>
          </div>
        </div>
      </a>`;
    }).join('');
    setupManualSort(grid);
    restoreScroll(scrollY);
  } catch (err) {
    if (seq !== itemGridSeq) return;
    grid.innerHTML = `<div style="grid-column:1/-1">${emptyBlock('⚠', '加载失败', err.message)}</div>`;
    restoreScroll(scrollY);
  } finally {
    if (seq === itemGridSeq) grid.classList.remove('is-reloading');
  }
}

/* ------------------------------------------------------------------ *
 * item detail
 * ------------------------------------------------------------------ */

async function renderDetail(id, options = {}) {
  const scrollY = window.scrollY;
  const silent = !!(options && options.silent);
  if (!silent) loading();
  try {
    const item = await api('/api/items/' + id);
    state.currentItem = item;
    const m = item.money || {};
    const images = item.images || [];
    const mainImage = images.find((img) => img.isPrimary) || images[0];
    const mainImageID = mainImage ? mainImage.id : null;
    const payments = item.payments || [];
    const hasDepositPayment = payments.some((p) => p.kind === 'deposit' && num(p.amount) > 0);
    const hasDepositPaid = payments.some((p) => p.kind === 'deposit' && p.status === 'paid' && num(p.amount) > 0);
    const hasBalancePayment = payments.some((p) => p.kind === 'balance');
    const needsBalance = hasDepositPaid && !hasBalancePayment;
    const noDepositFull = payments.length > 0 && !hasDepositPayment && hasBalancePayment;
    const infoRow = (key, value, full = false) => `<div class="info-row"${full ? ' style="grid-column:1/-1"' : ''}><div class="info-key">${h(key)}</div><div class="info-val ${value ? '' : 'empty-val'}">${h(value || '—')}</div></div>`;

    const paymentRows = (item.payments || []).map((p) => {
      const delayed = p.status !== 'paid' && p.delayed;
      const overdue = p.status !== 'paid' && !delayed && p.effectiveDue && daysFromToday(p.effectiveDue) < 0;
      const dueText = p.kind === 'balance' && p.effectiveDue && p.effectiveDue !== p.dueDate
        ? `<div class="small muted">逾期起算 ${h(p.effectiveDue)}</div>`
        : '';
      return `<tr>
        <td>${kindBadge(p.kind)}</td>
        <td><div>${h(p.label || kindLabel(p.kind))}</div>${p.note ? `<div class="small muted">${h(p.note)}</div>` : ''}</td>
        <td class="num"><div class="mono">${h(fmtForeign(p.currency, p.amount, { maximumFractionDigits: 2 }))}</div><div class="small muted">≈ ${fmt(p.amountCny)}</div></td>
        <td class="small nowrap">${p.status === 'paid' ? `实付 ${h(p.paidDate || '—')}` : `应付 <span class="${overdue ? 'red' : (delayed ? 'gold' : '')}">${h(p.dueDate || '未设置')}</span>${dueText}${delayed ? `<div class="small gold">${h(p.dateMissing ? '未设实际出货日期 · 暂不计逾期' : '延期至 ' + (p.effectiveDue || '待定'))}</div>` : ''}${overdue ? `<div class="small red">${h(dueLabel(p.effectiveDue))}</div>` : ''}`}</td>
        <td>${p.status === 'paid' ? '<span class="badge status-arrived">已付</span>' : (delayed ? '<span class="badge status-balance_due">延期</span>' : (overdue ? '<span class="badge status-cancelled">逾期</span>' : '<span class="badge status-balance_due">未付</span>'))}</td>
        <td><div class="row-actions">
          <button class="btn btn-ghost btn-sm" onclick="openPaymentModal(${item.id}, ${p.id})">编辑</button>
          <button class="btn btn-danger btn-sm" onclick="deletePayment(${item.id}, ${p.id})">删除</button>
        </div></td>
      </tr>`;
    }).join('');

    const delayedPayments = payments.filter((p) => p.status !== 'paid' && p.delayed);
    const delayedMissing = delayedPayments.some((p) => p.dateMissing);
    const balanceUnpaid = payments.filter((p) => p.kind === 'balance' && p.status !== 'paid');
    const effectiveDates = [...new Set(balanceUnpaid.map((p) => p.effectiveDue).filter(Boolean))];
    const effectiveText = effectiveDates.length
      ? effectiveDates.sort().join(' / ')
      : (balanceUnpaid.length && !item.actualShipDate ? '未设置实际出货日期，暂不计逾期' : '');

    view.innerHTML = `
      <div class="page-head">
        <div>
          <div class="eyebrow"><a href="#/items" class="muted">← 返回收藏品库</a></div>
          <h1 class="page-title" style="display:flex;align-items:center;gap:10px;flex-wrap:wrap">${h(item.name)} ${statusBadge(item.status)}${item.purchaseType === 'instock' ? ' <span class="badge badge-plain">现货</span>' : ''}</h1>
          <p class="page-sub">${h(item.brand || '—')}${item.ip ? ' · ' + h(item.ip) : ''}${item.category ? ' · ' + h(item.category) : ''}${item.scale ? ' · ' + h(item.scale) : ''}</p>
        </div>
        <div class="page-actions">
          <button class="btn btn-primary" onclick="openPaymentModal(${item.id}, null)">＋ 添加款项</button>
          <a class="btn btn-ghost" href="#/items/${item.id}/edit">编辑资料</a>
          <button class="btn btn-danger" onclick="deleteItem(${item.id})">删除</button>
        </div>
      </div>

      <div class="detail-grid">
        <div class="gallery">
          <div class="g-main" id="g-main">${mainImage ? `<img id="g-main-img" src="/media/${encodeURIComponent(mainImage.filename)}" alt="${h(item.name)}">` : '<div class="g-empty">还没有图片<br><span class="small">点击下方按钮上传</span></div>'}</div>
          <div class="g-thumbs" id="g-thumbs">
            ${images.map((img) => `<div class="g-thumb ${img.id === mainImageID ? 'active primary' : ''}" data-src="/media/${encodeURIComponent(img.filename)}" onclick="selectThumb(this, ${item.id}, ${img.id})" title="点击设为主图">
              <img src="/media/${encodeURIComponent(img.filename)}" alt="">
              <span class="thumb-primary">主图</span>
              <button class="del" title="删除图片" onclick="event.stopPropagation();deleteImage(${item.id}, ${img.id})">×</button>
            </div>`).join('')}
          </div>
          <div class="g-actions">
            <button class="btn btn-primary btn-sm" onclick="takeScreenshot(${item.id})">截图</button>
            <button class="btn btn-ghost btn-sm" onclick="document.getElementById('img-input').click()">＋ 上传图片</button>
            <button class="btn btn-ghost btn-sm" onclick="pasteClipboardImage(${item.id})">粘贴</button>
            <input id="img-input" type="file" accept="image/jpeg,image/png,image/webp,image/gif" multiple style="display:none" onchange="uploadImages(${item.id}, this)">
          </div>
          <div class="g-hint small muted">也可按 Ctrl+V 粘贴，或把图片拖进这里</div>
        </div>

        <div>
          <div class="money-strip">
            <div class="money-cell"><span>已付</span><strong class="green">${fmt(m.paid)}</strong></div>
            <div class="money-cell"><span>待付</span><strong class="${m.overdue ? 'red' : 'gold'}">${fmt(m.unpaid)}</strong></div>
            <div class="money-cell"><span>尾款待付</span><strong>${fmt(m.outstandingBalance)}</strong></div>
            <div class="money-cell"><span>总成本</span><strong>${fmt(m.total)}</strong></div>
          </div>
          <div class="progress"><i style="width:${Math.min(100, num(m.progress))}%"></i></div>
          <div class="small muted" style="margin-top:6px">已付 ${pct(m.progress)}${m.overdue ? ` · <span class="red">逾期 ${fmt(m.overdueAmount)}</span>` : ''}${m.delayed ? ` · <span class="gold">延期/待定 ${fmt(m.delayedAmount)}</span>` : ''}${m.nextDue ? ` · 最近应付 ${h(m.nextDue)}` : ''}</div>

          ${delayedPayments.length ? `<div class="no-payment-callout delayed-callout">
            <div>
              <strong>货品延期，暂不计逾期</strong>
              <div class="small muted">${delayedMissing
                ? '尾款对应收藏尚未填写实际出货日期；填写后按「实际出货 + 7 天」计算逾期。'
                : `已按实际出货日期 ${h(item.actualShipDate)} 计算，尾款宽限至 ${h(effectiveDates.join(' / ') || '待定')}。`}</div>
            </div>
          </div>` : ''}

          ${(item.payments || []).length === 0 ? `<div class="no-payment-callout">
            <div>
              <strong>还没有记录定金和尾款</strong>
              <div class="small muted">记录后，尾款看板、逾期提醒和现金流才会开始统计</div>
            </div>
            <div class="callout-actions">
              <button class="btn btn-primary btn-sm" onclick="openPaymentModal(${item.id}, null, 'deposit')">＋ 添加定金</button>
              <button class="btn btn-ghost btn-sm" onclick="openPaymentModal(${item.id}, null, 'balance')">＋ 添加尾款</button>
            </div>
          </div>` : ''}
          ${(item.payments || []).length > 0 && needsBalance ? `<div class="no-payment-callout">
            <div>
              <strong>尾款金额还未记录</strong>
              <div class="small muted">已付定金，补录尾款后会进入待付统计</div>
            </div>
            <div class="callout-actions">
              <button class="btn btn-primary btn-sm" onclick="openPaymentModal(${item.id}, null, 'balance')">＋ 添加尾款</button>
            </div>
          </div>` : ''}

          <div class="info-list" style="margin-top:16px">
            ${infoRow('IP / 系列', item.ip)}
            ${infoRow('厂商', item.brand)}
            ${infoRow('分类', item.category)}
            ${infoRow('比例 / 尺寸', item.scale)}
            ${infoRow('数量', String(item.qty || 1))}
            ${infoRow('状态', statusLabel(item.status))}
            ${infoRow('购买类型', purchaseTypeLabel(item.purchaseType))}
            ${infoRow('购买渠道', item.channel)}
            ${infoRow('订单号', item.orderNo)}
            ${infoRow('下单日期', item.preorderDate)}
            ${infoRow('预计发售 / 出货', item.releaseDate)}
            ${infoRow('实际出货日期', item.actualShipDate)}
            ${infoRow('尾款逾期起算', effectiveText)}
            ${infoRow('到货日期', item.arrivalDate)}
            ${infoRow('官方价', item.officialPrice ? `${fmtForeign(item.officialCurrency, item.officialPrice)} ≈ ${fmt(m.officialCny)}` : '—')}
            ${infoRow('标签', item.tags)}
            ${infoRow('备注', item.note)}
          </div>
        </div>
      </div>

      <section class="panel" style="margin-top:20px">
        <div class="panel-head">
          <div><h2 class="panel-title">款项管理 ${noDepositFull ? '<span class="badge badge-plain" style="margin-left:6px">无定金 · 全款</span>' : ''}</h2><p class="panel-sub">定金、尾款、运费与其他费用；未付款项会计入尾款看板</p></div>
          <button class="btn btn-primary btn-sm" onclick="openPaymentModal(${item.id}, null)">＋ 添加款项</button>
        </div>
        <div class="panel-body">
          ${item.payments && item.payments.length ? `<div class="table-wrap"><table>
            <thead><tr><th>类型</th><th>说明</th><th class="num">金额</th><th>日期</th><th>状态</th><th></th></tr></thead>
            <tbody>${paymentRows}</tbody>
          </table></div>` : emptyBlock('¥', '还没有款项记录', '添加定金和尾款后，系统会自动计算待付总额与到期提醒', `<button class="btn btn-primary" onclick="openPaymentModal(${item.id}, null)">＋ 添加第一笔款项</button>`)}
        </div>
      </section>
    `;

    const gallery = view.querySelector('.gallery');
    if (gallery) {
      gallery.addEventListener('dragover', (event) => {
        if (!event.dataTransfer || !Array.from(event.dataTransfer.types || []).includes('Files')) return;
        event.preventDefault();
        gallery.classList.add('dragging');
      });
      gallery.addEventListener('dragleave', () => gallery.classList.remove('dragging'));
      gallery.addEventListener('drop', (event) => {
        event.preventDefault();
        gallery.classList.remove('dragging');
        const files = Array.from(event.dataTransfer?.files || []);
        if (files.length) uploadFiles(item.id, files);
      });
    }
    restoreScroll(scrollY);
  } catch (err) {
    errorView(err);
  }
}

let primaryTimer = null;

async function selectThumb(el, itemId, imageId) {
  const alreadyPrimary = el.classList.contains('primary');
  document.querySelectorAll('.g-thumb').forEach((t) => t.classList.remove('active', 'primary'));
  el.classList.add('active', 'primary');
  const img = document.getElementById('g-main-img');
  if (img) img.src = el.dataset.src;
  if (alreadyPrimary) return;
  clearTimeout(primaryTimer);
  primaryTimer = setTimeout(async () => {
    try {
      await api('/api/images/' + imageId + '/primary', { method: 'PUT' });
      if (state.currentItem && state.currentItem.id === itemId && state.currentItem.images) {
        let cover = '';
        state.currentItem.images.forEach((entry) => {
          entry.isPrimary = entry.id === imageId;
          if (entry.isPrimary) cover = entry.filename;
        });
        if (cover) state.currentItem.cover = cover;
      }
    } catch (err) {
      toast(err.message, 'error');
      if (location.hash === '#/items/' + itemId) renderDetail(itemId, { silent: true });
    }
  }, 120);
}

async function uploadImages(itemId, input) {
  const files = Array.from(input.files || []);
  try {
    if (files.length) await uploadFiles(itemId, files);
  } finally {
    input.value = '';
  }
}

async function uploadFiles(itemId, files) {
  const images = Array.from(files || []).filter((file) => file && (file.type || '').startsWith('image/'));
  if (!images.length) {
    toast('没有可上传的图片', 'error');
    return;
  }
  const fd = new FormData();
  images.forEach((file) => fd.append('file', file));
  try {
    await api('/api/items/' + itemId + '/images', { method: 'POST', body: fd });
    toast(images.length > 1 ? `已添加 ${images.length} 张图片` : '图片已上传');
    renderDetail(itemId, { silent: true });
    updateSidebar();
  } catch (err) {
    toast(err.message, 'error');
  }
}

async function takeScreenshot(itemId) {
  if (state.screenshotting) return;
  state.screenshotting = true;
  const runtime = window.runtime;
  const canMinimise = !!(runtime && typeof runtime.WindowMinimise === 'function');
  const canRestore = !!(runtime && typeof runtime.WindowUnminimise === 'function');
  if (canMinimise) runtime.WindowMinimise();
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), 130000);
  try {
    await api('/api/items/' + itemId + '/screenshot', { method: 'POST', signal: controller.signal });
    toast('截图已添加');
    renderDetail(itemId, { silent: true });
    updateSidebar();
  } catch (err) {
    const message = err.name === 'AbortError'
      ? '截图超时，请重试或按 Ctrl+V 粘贴'
      : err.message;
    toast(message, 'error');
  } finally {
    clearTimeout(timer);
    state.screenshotting = false;
    if (canRestore) runtime.WindowUnminimise();
  }
}

async function pasteClipboardImage(itemId) {
  if (navigator.clipboard && typeof navigator.clipboard.read === 'function') {
    try {
      const entries = await navigator.clipboard.read();
      for (const entry of entries) {
        const type = (entry.types || []).find((t) => t.startsWith('image/'));
        if (!type) continue;
        const blob = await entry.getType(type);
        const ext = type.split('/')[1] || 'png';
        await uploadFiles(itemId, [new File([blob], `clipboard.${ext}`, { type })]);
        return;
      }
      toast('剪贴板里没有图片', 'error');
      return;
    } catch (err) {
      // Permission denied or unsupported; the Ctrl+V path still works.
    }
  }
  toast('请按 Ctrl+V 粘贴截图', 'error');
}

async function handlePaste(event) {
  const item = state.currentItem;
  if (!item || document.getElementById('modal-form')) return;
  const files = Array.from(event.clipboardData?.items || [])
    .filter((entry) => entry.kind === 'file' && (entry.type || '').startsWith('image/'))
    .map((entry) => entry.getAsFile())
    .filter(Boolean);
  if (!files.length) return;
  event.preventDefault();
  await uploadFiles(item.id, files);
}

async function deleteImage(itemId, imageId) {
  if (!await askConfirm('删除图片', '确定删除这张图片吗？此操作不可撤销。')) return;
  try {
    await api('/api/images/' + imageId, { method: 'DELETE' });
    toast('图片已删除');
    renderDetail(itemId, { silent: true });
  } catch (err) {
    toast(err.message, 'error');
  }
}

async function deleteItem(id) {
  if (!await askConfirm('删除收藏品', '删除后，该收藏品及其所有款项、图片都会被移除，且不可恢复。确定继续吗？')) return;
  try {
    await api('/api/items/' + id, { method: 'DELETE' });
    toast('已删除');
    location.hash = '#/items';
    updateSidebar();
  } catch (err) {
    toast(err.message, 'error');
  }
}

/* ------------------------------------------------------------------ *
 * payment modal
 * ------------------------------------------------------------------ */

async function openPaymentModal(itemId, paymentId, presetKind) {
  let payment = null;
  if (paymentId) {
    const item = state.currentItem && state.currentItem.id === itemId ? state.currentItem : await api('/api/items/' + itemId);
    payment = (item.payments || []).find((p) => p.id === paymentId);
    if (!payment) { toast('款项不存在', 'error'); return; }
  }
  const defaultKind = presetKind === 'deposit' ? 'deposit' : 'balance';
  const p = payment || {
    kind: defaultKind, label: '', amount: '', currency: 'CNY', rateSnapshot: 1,
    status: presetKind === 'deposit' ? 'paid' : 'unpaid',
    dueDate: '', paidDate: presetKind === 'deposit' ? todayStr() : '', note: '',
  };
  const isEdit = !!payment;
  const presetLabel = presetKind === 'deposit' ? '定金' : presetKind === 'balance' ? '尾款' : '';
  const rate = num(p.rateSnapshot) || currencyOf(p.currency).rateToCny || 1;

  const body = `
    <div class="form-grid two">
      <div class="field"><label>款项类型</label>
        <select name="kind">${(state.meta?.paymentKinds || []).map((k) => `<option value="${h(k.key)}"${k.key === p.kind ? ' selected' : ''}>${h(k.label)}</option>`).join('')}</select>
      </div>
      <div class="field"><label>说明（可选）</label><input name="label" type="text" value="${h(p.label)}" placeholder="例如：官方定金 / 补款 / 国际运费"></div>
      <div class="field"><label>金额</label><input name="amount" type="number" step="0.01" min="0" value="${p.amount === '' ? '' : num(p.amount)}" required></div>
      <div class="field"><label>币种</label><select name="currency" id="pay-currency">${currencyOptions(p.currency)}</select></div>
      <div class="field"><label>汇率（1 外币 = ? CNY）</label><input name="rateSnapshot" id="pay-rate" type="number" step="0.000001" min="0" value="${rate}"><div class="field-hint" id="pay-rate-hint"></div></div>
      <div class="field"><label>付款状态</label>
        <select name="status" id="pay-status"><option value="unpaid"${p.status === 'unpaid' ? ' selected' : ''}>未付款</option><option value="paid"${p.status === 'paid' ? ' selected' : ''}>已付款</option></select>
      </div>
      <div class="field"><label>应付日期</label><input name="dueDate" type="date" value="${h(p.dueDate)}"><div class="field-hint">用于尾款看板的月份分组与逾期提醒</div></div>
      <div class="field"><label>实付日期</label><input name="paidDate" type="date" value="${h(p.paidDate)}" ${p.status === 'paid' ? '' : 'disabled'}></div>
      <div class="field span-2"><label>备注</label><input name="note" type="text" value="${h(p.note)}" placeholder="可选"></div>
    </div>
    <div class="code-box" style="margin-top:14px"><span>折合人民币</span><strong class="gold" id="pay-preview">—</strong></div>
  `;

  openModal({
    title: isEdit ? '编辑款项' : (presetLabel ? `添加${presetLabel}` : '添加款项'),
    body,
    submitText: isEdit ? '保存修改' : (presetLabel ? `添加${presetLabel}` : '添加款项'),
    onSubmit: async (form) => {
      const data = {
        kind: form.elements.kind.value,
        label: form.elements.label.value.trim(),
        amount: num(form.elements.amount.value),
        currency: form.elements.currency.value,
        rateSnapshot: num(form.elements.rateSnapshot.value) || 1,
        status: form.elements.status.value,
        dueDate: form.elements.dueDate.value,
        paidDate: form.elements.paidDate.value,
        note: form.elements.note.value.trim(),
      };
      if (!(data.amount > 0)) throw new Error('金额必须大于 0');
      if (isEdit) await api('/api/payments/' + p.id, { method: 'PUT', body: data });
      else await api('/api/items/' + itemId + '/payments', { method: 'POST', body: data });
      toast(isEdit ? '款项已更新' : '款项已添加');
      await ensureMeta();
      renderDetail(itemId, { silent: true });
      updateSidebar();
    },
  });

  const currency = document.getElementById('pay-currency');
  const rateInput = document.getElementById('pay-rate');
  const amountInput = document.querySelector('[name="amount"]');
  const status = document.getElementById('pay-status');
  const paidDate = document.querySelector('[name="paidDate"]');
  const hint = document.getElementById('pay-rate-hint');
  const preview = document.getElementById('pay-preview');

  const refreshPreview = () => {
    const c = currencyOf(currency.value);
    hint.textContent = `${c.code} 当前汇率 ${c.rateToCny}，录入时快照可手动调整`;
    const value = num(amountInput.value) * (num(rateInput.value) || 0);
    preview.textContent = value > 0 ? fmtAlways(value) : '—';
  };
  currency.onchange = () => {
    rateInput.value = currencyOf(currency.value).rateToCny;
    refreshPreview();
  };
  amountInput.addEventListener('input', refreshPreview);
  rateInput.addEventListener('input', refreshPreview);
  status.onchange = () => {
    paidDate.disabled = status.value !== 'paid';
    if (status.value === 'paid' && !paidDate.value) paidDate.value = todayStr();
  };
  refreshPreview();
}

async function deletePayment(itemId, paymentId) {
  if (!await askConfirm('删除款项', '确定删除这笔款项记录吗？')) return;
  try {
    await api('/api/payments/' + paymentId, { method: 'DELETE' });
    toast('款项已删除');
    renderDetail(itemId, { silent: true });
    updateSidebar();
  } catch (err) {
    toast(err.message, 'error');
  }
}

/* ------------------------------------------------------------------ *
 * item form
 * ------------------------------------------------------------------ */

async function renderItemForm(id) {
  loading();
  const draft = !id ? state.itemDraft : null;
  let item = {
    name: '', ip: '', brand: '', category: '', scale: '', qty: 1,
    officialPrice: '', officialCurrency: 'CNY', channel: '', orderNo: '',
    preorderDate: '', releaseDate: '', actualShipDate: '', arrivalDate: '', status: 'preorder', purchaseType: 'preorder', note: '', tags: '',
  };
  if (id) {
    try { item = await api('/api/items/' + id); } catch (err) { errorView(err); return; }
  } else if (draft) {
    ITEM_BASE_FIELDS.forEach((key) => {
      if (draft[key] != null) item[key] = draft[key];
    });
  }
  await ensureMeta();
  await loadFacets();

  const statusOptions = (state.meta?.statuses || []).map((s) => `<option value="${h(s.key)}"${s.key === item.status ? ' selected' : ''}>${h(s.label)}</option>`).join('');
  const purchaseTypeFormOptions = (state.meta?.purchaseTypes || []).map((t) => `<option value="${h(t.key)}"${t.key === (item.purchaseType || 'preorder') ? ' selected' : ''}>${h(t.label)}</option>`).join('');
  const categoryList = (state.meta?.categories || []).map((c) => `<option value="${h(c)}">`).join('');
  const brandList = state.facets.brands.map((b) => `<option value="${h(b)}">`).join('');
  const ipList = state.facets.ips.map((b) => `<option value="${h(b)}">`).join('');

  view.innerHTML = `
    <div class="form-page">
    <div class="page-head">
      <div>
        <div class="eyebrow">${id ? 'Edit Collectible' : 'New Collectible'}</div>
        <h1 class="page-title">${id ? '编辑收藏品' : '新增收藏品'}</h1>
        <p class="page-sub">先记录基础信息，保存后可以继续上传图片和添加定金 / 尾款</p>
      </div>
    </div>
    <form class="form" id="item-form">
      <section class="form-section">
        <h2 class="form-section-title">基础信息</h2>
        <p class="form-section-sub">名称必填，其余信息可稍后补充</p>
        <div class="form-grid">
          <div class="field span-2"><label>名称<span class="req">*</span></label><input name="name" type="text" value="${h(item.name)}" placeholder="例如：Saber 1/7 手办" required></div>
          <div class="field"><label>状态</label><select name="status">${statusOptions}</select></div>
          <div class="field"><label>购买类型</label><select name="purchaseType">${purchaseTypeFormOptions}</select><div class="field-hint">现货不套用出货延期，尾款按原应付日期算逾期</div></div>
          <div class="field"><label>IP / 系列</label><input name="ip" type="text" list="ip-list" value="${h(item.ip)}" placeholder="例如：Fate/stay night"><datalist id="ip-list">${ipList}</datalist></div>
          <div class="field"><label>厂商</label><input name="brand" type="text" list="brand-list" value="${h(item.brand)}" placeholder="例如：Good Smile Company"><datalist id="brand-list">${brandList}</datalist></div>
          <div class="field"><label>分类</label><input name="category" type="text" list="category-list" value="${h(item.category)}" placeholder="手办 / 雕像 / 模型…"><datalist id="category-list">${categoryList}</datalist></div>
          <div class="field"><label>比例 / 尺寸</label><input name="scale" type="text" value="${h(item.scale)}" placeholder="例如：1/7、约 25cm"></div>
          <div class="field"><label>数量</label><input name="qty" type="number" min="1" step="1" value="${item.qty || 1}"></div>
          <div class="field"><label>标签</label><input name="tags" type="text" value="${h(item.tags)}" placeholder="用逗号分隔，例如：限定, 特典"></div>
        </div>
      </section>

      <section class="form-section">
        <h2 class="form-section-title">订单信息</h2>
        <p class="form-section-sub">用于追踪购买渠道和到货时间</p>
        <div class="form-grid">
          <div class="field"><label>购买渠道 / 平台</label><input name="channel" type="text" value="${h(item.channel)}" placeholder="官方商城 / 淘宝 / AmiAmi…"></div>
          <div class="field"><label>订单号</label><input name="orderNo" type="text" value="${h(item.orderNo)}"></div>
          <div class="field"><label>下单日期</label><input name="preorderDate" type="date" value="${h(item.preorderDate)}"></div>
          <div class="field" id="field-release"><label>预计发售 / 出货</label><input name="releaseDate" type="date" value="${h(item.releaseDate)}"><div class="field-hint" id="release-hint">预计出货时间，用于自动填尾款应付日期</div></div>
          <div class="field" id="field-actual-ship"><label>实际出货日期</label><input name="actualShipDate" type="date" value="${h(item.actualShipDate)}"><div class="field-hint" id="actual-ship-hint">卖家实际发货后填写，用于计算尾款逾期宽限</div></div>
          <div class="field"><label>到货日期</label><input name="arrivalDate" type="date" value="${h(item.arrivalDate)}"></div>
          <div class="field"><label>官方价</label><input name="officialPrice" type="number" step="0.01" min="0" value="${item.officialPrice === 0 || item.officialPrice === '' ? '' : num(item.officialPrice)}" placeholder="0.00"></div>
          <div class="field"><label>官方价币种</label><select name="officialCurrency" id="official-currency">${currencyOptions(item.officialCurrency)}</select></div>
          <div class="field"><label>折合人民币</label><div class="code-box" style="padding:9px 12px"><span class="small muted">当前汇率估算</span><strong class="gold" id="official-cny">—</strong></div></div>
          <div class="field span-3"><label>备注</label><textarea name="note" placeholder="特典、瑕疵、存放位置、售后信息…">${h(item.note)}</textarea></div>
        </div>
      </section>

      ${!id ? `<section class="form-section" id="first-payment">
        <h2 class="form-section-title">首笔款项（可选）</h2>
        <p class="form-section-sub" id="first-payment-sub">保存收藏品时一并记录定金和尾款；无定金时定金留空、只填尾款即可</p>
        <div class="form-grid" id="pay-preorder">
          <div class="field"><label>定金金额（已付，可留空）</label><input name="depositAmount" type="number" step="0.01" min="0" value="${h(draft?.depositAmount || '')}" placeholder="0.00"><div class="field-hint">留空时视为无定金；实付日期默认使用下单日期</div></div>
          <div class="field"><label>尾款金额</label><input name="balanceAmount" type="number" step="0.01" min="0" value="${h(draft?.balanceAmount || '')}" placeholder="0.00"><div class="field-hint">无定金时这里填全款；可选择未付或已付</div></div>
          <div class="field"><label>款项币种</label><select name="paymentCurrency">${currencyOptions(draft?.paymentCurrency || 'CNY')}</select><div class="field-hint">按当前汇率保存快照</div></div>
          <div class="field"><label>尾款付款状态</label><select name="balanceStatus" id="balance-status"><option value="unpaid"${draft?.balanceStatus === 'paid' ? '' : ' selected'}>未支付</option><option value="paid"${draft?.balanceStatus === 'paid' ? ' selected' : ''}>已支付</option></select><div class="field-hint">已支付会记录实付日期，不再设置应付日期</div></div>
          <div class="field" id="balance-due-field"><label>尾款应付日期</label><input name="balanceDueDate" type="date" value="${h(draft?.balanceDueDate || '')}"><div class="field-hint" id="balance-due-hint">留空时默认使用预计发售/出货日期</div></div>
          <div class="field" id="balance-paid-field" style="display:none"><label>尾款实付日期</label><input name="balancePaidDate" type="date" value="${h(draft?.balancePaidDate || '')}"><div class="field-hint">已到货默认实际出货日期，否则默认下单日期</div></div>
          <div class="field span-2"><label>款项说明（可选）</label><input name="paymentNote" type="text" value="${h(draft?.paymentNote || '')}" placeholder="例如：官方定金 / 补款"></div>
        </div>
        <div class="form-grid" id="pay-instock" style="display:none">
          <div class="field"><label>全款金额</label><input name="fullAmount" type="number" step="0.01" min="0" value="${h(draft?.fullAmount || '')}" placeholder="0.00"><div class="field-hint">现货通常一次付清；也可留空稍后添加</div></div>
          <div class="field"><label>付款状态</label><select name="fullStatus" id="full-status"><option value="paid"${draft?.fullStatus === 'unpaid' ? '' : ' selected'}>已付</option><option value="unpaid"${draft?.fullStatus === 'unpaid' ? ' selected' : ''}>未付</option></select></div>
          <div class="field"><label>款项币种</label><select name="fullCurrency">${currencyOptions(draft?.fullCurrency || 'CNY')}</select><div class="field-hint">按当前汇率保存快照</div></div>
          <div class="field"><label id="full-date-label">实付日期</label><input name="fullDate" type="date" value="${h(draft?.fullDate || '')}"><div class="field-hint">默认跟下单日期，可手动修改</div></div>
          <div class="field span-2"><label>款项说明（可选）</label><input name="fullNote" type="text" value="${h(draft?.fullNote || '')}" placeholder="例如：现货全款"></div>
        </div>
        <div class="form-section-sub" style="margin-top:18px;margin-bottom:10px">邮费（可选）<span class="small muted"> · 币种跟随上方首笔款项</span></div>
        <div class="form-grid" id="pay-shipping">
          <div class="field"><label>邮费金额</label><input name="shippingAmount" type="number" step="0.01" min="0" value="${h(draft?.shippingAmount || '')}" placeholder="0.00"><div class="field-hint">留空则不创建邮费款项</div></div>
          <div class="field"><label>邮费付款状态</label><select name="shippingStatus" id="shipping-status"><option value="unpaid"${draft?.shippingStatus === 'paid' ? '' : ' selected'}>未支付</option><option value="paid"${draft?.shippingStatus === 'paid' ? ' selected' : ''}>已支付</option></select></div>
          <div class="field"><label id="shipping-date-label">邮费应付日期</label><input name="shippingDate" type="date" value="${h(draft?.shippingDate || '')}"><div class="field-hint">默认跟随尾款/全款日期，可手动修改</div></div>
        </div>
      </section>` : ''}

      <div class="form-actions">
        ${!id ? `<button class="btn btn-ghost" type="button" id="clear-item-form" style="margin-right:auto">清空</button>` : ''}
        <a class="btn btn-ghost" href="${id ? '#/items/' + id : '#/items'}">取消</a>
        <button class="btn btn-primary" type="submit">${id ? '保存修改' : '创建收藏品'}</button>
      </div>
    </form>
    </div>
  `;

  const form = document.getElementById('item-form');
  const priceInput = form.elements.officialPrice;
  const currencySelect = form.elements.officialCurrency;
  const cnyLabel = document.getElementById('official-cny');
  const refreshOfficial = () => {
    const value = num(priceInput.value) * (currencyOf(currencySelect.value).rateToCny || 1);
    cnyLabel.textContent = value > 0 ? fmtAlways(value) : '—';
  };
  priceInput.addEventListener('input', refreshOfficial);
  currencySelect.addEventListener('change', refreshOfficial);
  refreshOfficial();

  const purchaseTypeInput = form.elements.purchaseType;
  const releaseInput = form.elements.releaseDate;
  const actualShipInput = form.elements.actualShipDate;
  const statusInput = form.elements.status;
  const balanceDueInput = form.elements.balanceDueDate;
  const balancePaidInput = form.elements.balancePaidDate;
  const balanceStatusInput = form.elements.balanceStatus;
  const balanceDueField = document.getElementById('balance-due-field');
  const balancePaidField = document.getElementById('balance-paid-field');
  const fieldRelease = document.getElementById('field-release');
  const fieldActualShip = document.getElementById('field-actual-ship');
  const releaseHint = document.getElementById('release-hint');
  const actualShipHint = document.getElementById('actual-ship-hint');
  const balanceDueHint = document.getElementById('balance-due-hint');
  const orderDateInput = form.elements.preorderDate;
  const fullDateInput = form.elements.fullDate;
  let fullDateAuto = draft ? draft.fullDateAuto !== false : true;
  let balanceDueAuto = draft ? draft.balanceDueAuto !== false : true;
  let balancePaidAuto = draft ? draft.balancePaidAuto !== false : true;
  const shippingAmountInput = form.elements.shippingAmount;
  const shippingStatusInput = form.elements.shippingStatus;
  const shippingDateInput = form.elements.shippingDate;
  const shippingDateLabel = document.getElementById('shipping-date-label');
  let shippingDateAuto = draft ? draft.shippingDateAuto !== false : true;
  const autoShippingDate = () => {
    const orderDate = orderDateInput?.value || todayStr();
    const instock = purchaseTypeInput?.value === 'instock';
    const shippingPaid = shippingStatusInput?.value === 'paid';
    if (instock) {
      const full = num(form.elements.fullAmount?.value);
      const fs = form.elements.fullStatus?.value || 'paid';
      const fd = form.elements.fullDate?.value || orderDate;
      if (shippingPaid) return full > 0 && fs === 'paid' ? fd : orderDate;
      return full > 0 && fs === 'unpaid' ? fd : orderDate;
    }
    const deposit = num(form.elements.depositAmount?.value);
    const balance = num(form.elements.balanceAmount?.value);
    const bStatus = balanceStatusInput?.value || 'unpaid';
    if (shippingPaid) {
      if (balance > 0 && bStatus === 'paid') return balancePaidInput?.value || orderDate;
      if (deposit > 0) return orderDate;
      return orderDate;
    }
    if (balance > 0 && bStatus === 'unpaid') return balanceDueInput?.value || orderDate;
    if (deposit > 0) return orderDate;
    return orderDate;
  };
  const syncShippingDate = () => {
    if (!shippingDateInput) return;
    if (shippingDateLabel) {
      shippingDateLabel.textContent = shippingStatusInput?.value === 'paid' ? '邮费实付日期' : '邮费应付日期';
    }
    if (!shippingDateAuto) return;
    shippingDateInput.value = num(shippingAmountInput?.value) > 0 ? autoShippingDate() : '';
  };
  const autoBalanceDueDate = () => {
    if (!statusInput) return '';
    if (statusInput.value === 'arrived' && actualShipInput?.value) return actualShipInput.value;
    return releaseInput?.value || '';
  };
  const autoBalancePaidDate = () => {
    if (statusInput?.value === 'arrived' && actualShipInput?.value) return actualShipInput.value;
    return orderDateInput?.value || todayStr();
  };
  const syncBalanceDue = () => {
    if (!balanceDueInput) return;
    if (purchaseTypeInput?.value !== 'preorder') return;
    if (balanceStatusInput?.value === 'paid') return;
    if (balanceDueHint) {
      balanceDueHint.textContent = statusInput?.value === 'arrived'
        ? '已到货：默认使用实际出货日期，可手动修改'
        : '留空时默认使用预计发售/出货日期';
    }
    if (balanceDueAuto) balanceDueInput.value = autoBalanceDueDate();
  };
  const syncBalancePaid = () => {
    if (!balancePaidInput) return;
    if (purchaseTypeInput?.value !== 'preorder') return;
    if (balanceStatusInput?.value !== 'paid') return;
    if (balancePaidAuto) balancePaidInput.value = autoBalancePaidDate();
  };
  const syncBalanceStatus = () => {
    if (!balanceStatusInput) return;
    const paid = balanceStatusInput.value === 'paid';
    if (balanceDueField) balanceDueField.style.display = paid ? 'none' : '';
    if (balancePaidField) balancePaidField.style.display = paid ? '' : 'none';
    if (paid) syncBalancePaid();
    else syncBalanceDue();
    syncShippingDate();
  };
  const syncFullDateFromOrder = () => {
    if (!fullDateInput || !purchaseTypeInput || purchaseTypeInput.value !== 'instock' || !fullDateAuto) return;
    fullDateInput.value = orderDateInput?.value || todayStr();
  };
  const syncPurchaseType = (resetDate = false) => {
    const instock = purchaseTypeInput?.value === 'instock';
    if (instock && resetDate) fullDateAuto = true;
    if (instock && fullDateAuto) syncFullDateFromOrder();
    fieldRelease?.classList.toggle('is-muted', instock);
    fieldActualShip?.classList.toggle('is-muted', instock);
    if (releaseHint) {
      releaseHint.textContent = instock
        ? '现货可不填，不参与尾款逾期计算'
        : '预计出货时间，用于自动填尾款应付日期';
    }
    if (actualShipHint) {
      actualShipHint.textContent = instock
        ? '现货可不填，不参与尾款逾期计算'
        : '卖家实际发货后填写，用于计算尾款逾期宽限';
    }
    if (balanceDueHint) {
      balanceDueHint.textContent = instock
        ? '现货按这里的日期正常计算逾期'
        : '';
    }
    const preorderBlock = document.getElementById('pay-preorder');
    const instockBlock = document.getElementById('pay-instock');
    if (preorderBlock && instockBlock) {
      preorderBlock.style.display = instock ? 'none' : 'grid';
      instockBlock.style.display = instock ? 'grid' : 'none';
    }
    const sub = document.getElementById('first-payment-sub');
    if (sub) {
      sub.textContent = instock
        ? '现货默认记录一笔全款；日期默认跟下单日期，可手动修改；也可留空稍后添加'
        : '保存收藏品时一并记录定金和尾款；无定金时定金留空、只填尾款即可';
    }
    if (!instock) syncBalanceStatus();
    syncShippingDate();
  };
  purchaseTypeInput?.addEventListener('change', () => syncPurchaseType(true));
  syncPurchaseType(false);
  orderDateInput?.addEventListener('input', () => { syncFullDateFromOrder(); syncBalancePaid(); syncShippingDate(); });
  orderDateInput?.addEventListener('change', () => { syncFullDateFromOrder(); syncBalancePaid(); syncShippingDate(); });
  fullDateInput?.addEventListener('input', () => { fullDateAuto = false; syncShippingDate(); });
  fullDateInput?.addEventListener('change', () => { fullDateAuto = false; syncShippingDate(); });
  [releaseInput, actualShipInput, statusInput].forEach((input) => {
    if (!input) return;
    input.addEventListener('input', syncBalanceStatus);
    input.addEventListener('change', syncBalanceStatus);
  });
  balanceStatusInput?.addEventListener('input', syncBalanceStatus);
  balanceStatusInput?.addEventListener('change', syncBalanceStatus);
  balanceDueInput?.addEventListener('input', () => { balanceDueAuto = false; syncShippingDate(); });
  balanceDueInput?.addEventListener('change', () => { balanceDueAuto = false; syncShippingDate(); });
  balancePaidInput?.addEventListener('input', () => { balancePaidAuto = false; syncShippingDate(); });
  balancePaidInput?.addEventListener('change', () => { balancePaidAuto = false; syncShippingDate(); });
  ['depositAmount', 'balanceAmount', 'fullAmount'].forEach((name) => {
    const input = form.elements[name];
    if (!input) return;
    input.addEventListener('input', syncShippingDate);
    input.addEventListener('change', syncShippingDate);
  });
  shippingAmountInput?.addEventListener('input', syncShippingDate);
  shippingAmountInput?.addEventListener('change', syncShippingDate);
  shippingStatusInput?.addEventListener('input', () => { shippingDateAuto = true; syncShippingDate(); });
  shippingStatusInput?.addEventListener('change', () => { shippingDateAuto = true; syncShippingDate(); });
  shippingDateInput?.addEventListener('input', () => { shippingDateAuto = false; });
  shippingDateInput?.addEventListener('change', () => { shippingDateAuto = false; });

  const fullStatus = form.elements.fullStatus;
  const fullDate = form.elements.fullDate;
  const fullDateLabel = document.getElementById('full-date-label');
  const syncFullDate = () => {
    if (!fullStatus || !fullDate || !fullDateLabel) return;
    const paid = fullStatus.value === 'paid';
    fullDateLabel.textContent = paid ? '实付日期' : '应付日期';
    if (!fullDate.value) {
      fullDate.value = (purchaseTypeInput?.value === 'instock' && orderDateInput?.value) || todayStr();
    }
    syncShippingDate();
  };
  fullStatus?.addEventListener('change', syncFullDate);
  syncFullDate();

  form.onsubmit = async (event) => {
    event.preventDefault();
    const data = {
      name: form.elements.name.value.trim(),
      ip: form.elements.ip.value.trim(),
      brand: form.elements.brand.value.trim(),
      category: form.elements.category.value.trim(),
      scale: form.elements.scale.value.trim(),
      qty: Math.max(1, Math.round(num(form.elements.qty.value))),
      officialPrice: num(priceInput.value),
      officialCurrency: currencySelect.value,
      channel: form.elements.channel.value.trim(),
      orderNo: form.elements.orderNo.value.trim(),
      preorderDate: form.elements.preorderDate.value,
      releaseDate: form.elements.releaseDate.value,
      actualShipDate: form.elements.actualShipDate.value,
      arrivalDate: form.elements.arrivalDate.value,
      status: form.elements.status.value,
      purchaseType: form.elements.purchaseType.value,
      note: form.elements.note.value.trim(),
      tags: form.elements.tags.value.trim(),
    };
    if (!data.name) { toast('名称不能为空', 'error'); return; }
    const button = form.querySelector('button[type="submit"]');
    button.disabled = true;
    button.textContent = '保存中…';
    try {
      if (id) {
        await api('/api/items/' + id, { method: 'PUT', body: data });
        toast('已保存');
        location.hash = '#/items/' + id;
      } else {
        const created = await api('/api/items', { method: 'POST', body: data });
        state.itemDraft = null;
        const createdParts = [];
        let warning = '';
        try {
          if (data.purchaseType === 'instock') {
            const fullAmount = num(form.elements.fullAmount?.value);
            if (fullAmount > 0) {
              const fullStatusValue = form.elements.fullStatus?.value || 'paid';
              const fullCurrency = form.elements.fullCurrency?.value || 'CNY';
              const fullDateValue = form.elements.fullDate?.value || form.elements.preorderDate?.value || todayStr();
              const fullNote = (form.elements.fullNote?.value || '').trim();
              await api(`/api/items/${created.id}/payments`, {
                method: 'POST',
                body: {
                  kind: 'balance',
                  label: '全款',
                  amount: fullAmount,
                  currency: fullCurrency,
                  status: fullStatusValue,
                  dueDate: fullStatusValue === 'unpaid' ? fullDateValue : '',
                  paidDate: fullStatusValue === 'paid' ? fullDateValue : '',
                  note: fullNote,
                },
              });
              createdParts.push('全款');
            }
          } else {
            const deposit = num(form.elements.depositAmount?.value);
            const balance = num(form.elements.balanceAmount?.value);
            const paymentCurrency = form.elements.paymentCurrency?.value || 'CNY';
            const balanceDueDate = balanceDueAuto
              ? autoBalanceDueDate()
              : (form.elements.balanceDueDate?.value || '');
            const balanceStatusValue = form.elements.balanceStatus?.value || 'unpaid';
            const balancePaidDate = balancePaidAuto
              ? autoBalancePaidDate()
              : (form.elements.balancePaidDate?.value || '');
            const depositPaidDate = form.elements.preorderDate?.value || todayStr();
            const paymentNote = (form.elements.paymentNote?.value || '').trim();
            if (deposit > 0) {
              await api(`/api/items/${created.id}/payments`, {
                method: 'POST',
                body: { kind: 'deposit', label: '定金', amount: deposit, currency: paymentCurrency, status: 'paid', paidDate: depositPaidDate, note: paymentNote },
              });
              createdParts.push('定金');
            }
            if (balance > 0) {
              await api(`/api/items/${created.id}/payments`, {
                method: 'POST',
                body: {
                  kind: 'balance',
                  label: deposit > 0 ? '尾款' : '尾款（全款）',
                  amount: balance,
                  currency: paymentCurrency,
                  status: balanceStatusValue,
                  dueDate: balanceStatusValue === 'unpaid' ? balanceDueDate : '',
                  paidDate: balanceStatusValue === 'paid' ? balancePaidDate : '',
                  note: paymentNote,
                },
              });
              createdParts.push('尾款');
            }
          }
          const shippingAmount = num(form.elements.shippingAmount?.value);
          if (shippingAmount > 0) {
            const shippingStatusValue = form.elements.shippingStatus?.value || 'unpaid';
            const shippingCurrency = data.purchaseType === 'instock'
              ? (form.elements.fullCurrency?.value || 'CNY')
              : (form.elements.paymentCurrency?.value || 'CNY');
            const shippingDateValue = shippingDateAuto
              ? autoShippingDate()
              : (form.elements.shippingDate?.value || '');
            await api(`/api/items/${created.id}/payments`, {
              method: 'POST',
              body: {
                kind: 'shipping',
                label: '邮费',
                amount: shippingAmount,
                currency: shippingCurrency,
                status: shippingStatusValue,
                dueDate: shippingStatusValue === 'unpaid' ? shippingDateValue : '',
                paidDate: shippingStatusValue === 'paid' ? shippingDateValue : '',
                note: '',
              },
            });
            createdParts.push('邮费');
          }
        } catch (payErr) {
          warning = payErr.message;
        }
        if (warning) toast('收藏品已创建，但首笔款项录入失败：' + warning, 'error');
        else if (createdParts.length) toast(`收藏品已创建，${createdParts.join('、')}已记录`);
        else toast('收藏品已创建，可以继续添加图片和款项');
        location.hash = '#/items/' + created.id;
      }
      updateSidebar();
    } catch (err) {
      toast(err.message, 'error');
      button.disabled = false;
      button.textContent = id ? '保存修改' : '创建收藏品';
    }
  };

  if (!id) {
    const saveDraft = () => {
      const next = collectItemDraft(form);
      next.fullDateAuto = fullDateAuto;
      next.balanceDueAuto = balanceDueAuto;
      next.balancePaidAuto = balancePaidAuto;
      next.shippingDateAuto = shippingDateAuto;
      state.itemDraft = next;
    };
    form.addEventListener('input', saveDraft);
    form.addEventListener('change', saveDraft);

    const clearButton = document.getElementById('clear-item-form');
    if (clearButton) {
      clearButton.onclick = async () => {
        if (!await askConfirm('清空表单', '确定清空所有已填写的信息吗？')) return;
        state.itemDraft = null;
        await renderItemForm(null);
        window.scrollTo(0, 0);
      };
    }
  }
}

/* ------------------------------------------------------------------ *
 * settings
 * ------------------------------------------------------------------ */

async function renderSettings(options = {}) {
  const scrollY = window.scrollY;
  const silent = !!(options && options.silent);
  if (!silent) loading();
  try {
    const [settings, currencyData, backupData] = await Promise.all([
      api('/api/settings'),
      api('/api/currencies'),
      api('/api/backups'),
    ]);
    state.settings = settings;
    const currencies = currencyData.currencies || [];
    const backups = backupData.backups || [];
    const rateMode = settings.rateMode || 'current';

    const currencyRows = currencies.map((c) => `<tr>
      <td><strong>${h(c.code)}</strong>${c.isBase ? ' <span class="badge badge-plain">基准</span>' : ''}</td>
      <td>${h(c.name)}</td>
      <td class="small muted">${h(c.symbol)}</td>
      <td class="num"><input data-code="${h(c.code)}" type="number" step="0.000001" min="0" value="${c.rateToCny}" ${c.isBase ? 'disabled' : ''}></td>
      <td class="small muted nowrap">${h((c.updatedAt || '').toString().slice(0, 16) || '—')}</td>
      <td class="num">${c.isBase ? '' : `<button class="btn btn-danger btn-sm" onclick="deleteCurrency('${h(c.code)}')">删除</button>`}</td>
    </tr>`).join('');

    view.innerHTML = `
      <div class="page-head">
        <div>
          <div class="eyebrow">Preferences</div>
          <h1 class="page-title">设置</h1>
          <p class="page-sub">汇率、局域网访问与数据备份</p>
        </div>
      </div>

      <div class="settings-grid">
        <div class="stack">
          <section class="panel">
            <div class="panel-head"><div><h2 class="panel-title">汇率与计算方式</h2><p class="panel-sub">已付款项按录入快照，未付款项按下述方式折算</p></div></div>
            <div class="panel-body">
              <div class="radio-row">
                <label><input type="radio" name="rate-mode" value="current" ${rateMode === 'current' ? 'checked' : ''}> 未付款按当前汇率</label>
                <label><input type="radio" name="rate-mode" value="snapshot" ${rateMode === 'snapshot' ? 'checked' : ''}> 未付款按录入快照</label>
              </div>
              <div class="small muted" style="margin-top:8px">每笔款项录入时都会保存当时的汇率快照，避免汇率波动影响历史账目。</div>
              <div class="setting-row" style="margin-top:12px">
                <div><div class="setting-label">联网更新汇率</div><div class="setting-desc">数据源 open.er-api.com · 最近更新：${h(settings.ratesUpdatedAt || '从未更新')}</div></div>
                <div class="setting-control"><button class="btn btn-ghost btn-sm" id="refresh-rates">立即更新</button></div>
              </div>
              <div class="form-actions" style="padding-top:14px"><button class="btn btn-primary" id="save-general">保存设置</button></div>
            </div>
          </section>

          <section class="panel">
            <div class="panel-head"><div><h2 class="panel-title">截图方式</h2><p class="panel-sub">详情页点击「截图」时使用的捕获方式</p></div></div>
            <div class="panel-body">
              <div class="radio-row">
                <label><input type="radio" name="screenshot-mode" value="system" ${settings.screenshotMode === 'system' ? 'checked' : ''}> 系统截图</label>
                <label><input type="radio" name="screenshot-mode" value="custom" ${settings.screenshotMode !== 'system' ? 'checked' : ''}> 内置截图（推荐）</label>
              </div>
              <div class="small muted" style="margin-top:8px">
                内置截图由程序自绘冻结画面和选择框，不出现系统截图工具，默认使用；系统截图调用 Windows 截图工具，自动导入并关闭新窗口，但工具启动可能需要 1–2 秒。内置截图一次只能在一台显示器内拖选。
              </div>
              <div class="form-actions" style="padding-top:14px"><button class="btn btn-primary" id="save-screenshot-mode">保存截图方式</button></div>
            </div>
          </section>
        </div>

        <section class="panel">
          <div class="panel-head"><div><h2 class="panel-title">币种与汇率</h2><p class="panel-sub">1 单位外币折合多少人民币</p></div><button class="btn btn-ghost btn-sm" onclick="addCurrencyModal()">＋ 添加币种</button></div>
          <div class="panel-body">
            <div class="table-wrap"><table class="currency-table">
              <thead><tr><th>代码</th><th>名称</th><th>符号</th><th class="num">汇率 (CNY)</th><th>更新时间</th><th></th></tr></thead>
              <tbody>${currencyRows}</tbody>
            </table></div>
            <div class="form-actions" style="padding-top:14px"><button class="btn btn-primary" id="save-rates">保存汇率</button></div>
          </div>
        </section>
      </div>

      <section class="panel" style="margin-top:18px">
        <div class="panel-head"><div><h2 class="panel-title">局域网访问</h2><p class="panel-sub">默认关闭；开启后同一 Wi-Fi 下的手机可以查看尾款看板</p></div></div>
        <div class="panel-body">
          <div class="setting-row">
            <div><div class="setting-label">允许局域网访问</div><div class="setting-desc">程序会监听 0.0.0.0，需要输入访问码</div></div>
            <div class="setting-control"><label class="check-row"><input type="checkbox" id="lan-enabled" ${settings.lanEnabled ? 'checked' : ''}> 启用</label></div>
          </div>
          <div class="setting-row">
            <div><div class="setting-label">端口</div><div class="setting-desc">默认 8787</div></div>
            <div class="setting-control"><input type="number" id="lan-port" min="1" max="65535" value="${settings.lanPort || 8787}"></div>
          </div>
          <div class="setting-row">
            <div><div class="setting-label">访问码</div><div class="setting-desc">手机首次访问时需要输入</div></div>
            <div class="setting-control"><input type="text" id="lan-token" value="${h(settings.lanToken || '')}"><button class="btn btn-ghost btn-sm" id="regen-token">重新生成</button></div>
          </div>
          ${settings.lanError ? `<div class="code-box" style="border-color:#e9c4bf;color:var(--red);margin-top:10px"><span>启动失败：${h(settings.lanError)}</span></div>` : ''}
          ${settings.lanEnabled && settings.lanUrls && settings.lanUrls.length ? `<div class="url-list">${settings.lanUrls.map((u) => `<div class="url-pill"><code>${h(u)}</code><button class="link-btn" data-copy="${h(u)}" onclick="copyText(this.dataset.copy)">复制</button></div>`).join('')}</div>` : ''}
          <div class="form-actions" style="padding-top:14px"><button class="btn btn-primary" id="save-lan">保存并应用</button></div>
        </div>
      </section>

      <div class="settings-grid" style="margin-top:18px">
        <section class="panel">
          <div class="panel-head"><div><h2 class="panel-title">数据与备份</h2><p class="panel-sub">数据库、图片和自动备份都在此目录</p></div></div>
          <div class="panel-body">
            <div class="code-box"><code>${h(settings.dataDir)}</code><button class="link-btn" data-copy="${h(settings.dataDir)}" onclick="copyText(this.dataset.copy)">复制路径</button></div>
            <div class="setting-row" style="margin-top:10px">
              <div class="setting-label">手动备份</div>
              <div class="setting-control"><button class="btn btn-ghost btn-sm" id="backup-now">立即备份</button></div>
            </div>
            <div class="setting-row">
              <div><div class="setting-label">详细日志</div><div class="setting-desc">记录启动与截图耗时；关闭时只保留错误和自动备份日志</div></div>
              <div class="setting-control"><label class="check-row"><input type="checkbox" id="verbose-log" ${settings.verboseLog ? 'checked' : ''}> 启用</label></div>
            </div>
            <div class="form-actions" style="padding-top:14px"><button class="btn btn-primary" id="save-log">保存日志设置</button></div>
            <div class="small muted" style="margin:8px 0 4px">最近备份</div>
            ${backups.length ? backups.slice(0, 6).map((b) => `<div class="due-row" style="padding:7px 0"><div class="due-main"><div class="due-name small">${h(b)}</div></div></div>`).join('') : '<div class="small muted">还没有备份文件；程序每次启动时会自动备份</div>'}
            <div class="form-actions" style="padding-top:14px">
              <a class="btn btn-ghost" href="/api/export.csv">下载 CSV</a>
              <button class="btn btn-primary" id="export-file">导出到数据目录</button>
            </div>
          </div>
        </section>

        <section class="panel">
          <div class="panel-head"><div><h2 class="panel-title">关于</h2><p class="panel-sub">收藏品管理 · 本地单机版</p></div></div>
          <div class="panel-body">
            <div class="info-list" style="grid-template-columns:1fr">
              <div class="info-row"><div class="info-key">版本</div><div class="info-val">${h(settings.version || '1.0.0')}</div></div>
              <div class="info-row"><div class="info-key">数据存储</div><div class="info-val">SQLite 本地数据库，不联网上传</div></div>
              <div class="info-row"><div class="info-key">金额计算</div><div class="info-val">支持任意币种 + 录入时汇率快照</div></div>
              <div class="info-row"><div class="info-key">尾款统计</div><div class="info-val">按月分组、逾期提醒、30/60/90 天现金流</div></div>
              <div class="info-row"><div class="info-key">便携使用</div><div class="info-val">程序与 data 文件夹可一起拷贝到 U 盘</div></div>
            </div>
          </div>
        </section>
      </div>
    `;

    document.getElementById('refresh-rates').onclick = refreshRatesAndReload;
    document.getElementById('save-general').onclick = saveGeneralSettings;
    document.getElementById('save-screenshot-mode').onclick = saveGeneralSettings;
    document.getElementById('save-lan').onclick = saveGeneralSettings;
    document.getElementById('save-log').onclick = saveGeneralSettings;
    document.getElementById('save-rates').onclick = saveRates;
    document.getElementById('regen-token').onclick = () => {
      const bytes = new Uint8Array(3);
      crypto.getRandomValues(bytes);
      const token = Array.from(bytes).map((b) => b.toString(16).padStart(2, '0')).join('').toUpperCase();
      document.getElementById('lan-token').value = token;
    };
    document.getElementById('backup-now').onclick = async () => {
      try {
        const res = await api('/api/backup', { method: 'POST' });
        toast('备份完成：' + res.name);
        renderSettings({ silent: true });
      } catch (err) { toast(err.message, 'error'); }
    };
    document.getElementById('export-file').onclick = async () => {
      try {
        const res = await api('/api/export', { method: 'POST' });
        toast('已导出：' + res.path);
      } catch (err) { toast(err.message, 'error'); }
    };
    restoreScroll(scrollY);
  } catch (err) {
    errorView(err);
  }
}

async function saveGeneralSettings() {
  const rateMode = document.querySelector('input[name="rate-mode"]:checked')?.value || 'current';
  const screenshotMode = document.querySelector('input[name="screenshot-mode"]:checked')?.value || 'custom';
  const verboseLog = document.getElementById('verbose-log').checked;
  const lanEnabled = document.getElementById('lan-enabled').checked;
  const lanPort = Math.round(num(document.getElementById('lan-port').value)) || 8787;
  const lanToken = document.getElementById('lan-token').value.trim();
  try {
    await api('/api/settings', { method: 'PUT', body: { rateMode, screenshotMode, verboseLog, lanEnabled, lanPort, lanToken } });
    toast('设置已保存');
    renderSettings({ silent: true });
    updateSidebar();
  } catch (err) {
    toast(err.message, 'error');
  }
}

async function saveRates() {
  const inputs = Array.from(document.querySelectorAll('.currency-table input[data-code]'));
  try {
    for (const input of inputs) {
      if (input.disabled) continue;
      const current = currencyOf(input.dataset.code);
      await api('/api/currencies', {
        method: 'POST',
        body: { code: input.dataset.code, name: current.name, symbol: current.symbol, rateToCny: num(input.value) },
      });
    }
    state.meta = null;
    await ensureMeta();
    toast('汇率已保存');
    renderSettings({ silent: true });
  } catch (err) {
    toast(err.message, 'error');
  }
}

function addCurrencyModal() {
  openModal({
    title: '添加币种',
    body: `<div class="form-grid two">
      <div class="field"><label>代码</label><input name="code" type="text" placeholder="例如 JPY" maxlength="5" required></div>
      <div class="field"><label>名称</label><input name="name" type="text" placeholder="例如 日元" required></div>
      <div class="field"><label>符号</label><input name="symbol" type="text" placeholder="¥"></div>
      <div class="field"><label>汇率（1 外币 = ? CNY）</label><input name="rate" type="number" step="0.000001" min="0" value="1" required></div>
    </div>`,
    submitText: '添加',
    onSubmit: async (form) => {
      await api('/api/currencies', {
        method: 'POST',
        body: {
          code: form.elements.code.value.trim().toUpperCase(),
          name: form.elements.name.value.trim(),
          symbol: form.elements.symbol.value.trim(),
          rateToCny: num(form.elements.rate.value),
        },
      });
      state.meta = null;
      await ensureMeta();
      toast('币种已添加');
      renderSettings({ silent: true });
    },
  });
}

async function deleteCurrency(code) {
  if (!await askConfirm('删除币种', `确定删除 ${code} 吗？若该币种仍被收藏品或款项使用，将无法删除。`)) return;
  try {
    await api('/api/currencies/' + encodeURIComponent(code), { method: 'DELETE' });
    state.meta = null;
    await ensureMeta();
    toast('币种已删除');
    renderSettings({ silent: true });
  } catch (err) { toast(err.message, 'error'); }
}

/* ------------------------------------------------------------------ *
 * boot
 * ------------------------------------------------------------------ */
document.addEventListener('paste', handlePaste);
syncAmountToggleUI();
updateSidebar();
