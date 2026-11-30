/* Страница /asn/{num}: полный сортируемый список префиксов автономной системы.
   Данные приходят от сервера в JSON-блоке #asn-data (не исполняется, CSP-чисто). */

'use strict';

const $ = (id) => document.getElementById(id);

/* Данные из сервера */
let DATA = { asn: 0, total: 0, prefixes: [], updated: '', lang: 'en' };
try {
  DATA = JSON.parse(document.getElementById('asn-data').textContent);
} catch (e) {
  document.getElementById('asn-title').textContent = 'error';
}

/* ---------- i18n (общие ключи с app.js, но страница самодостаточна) ---------- */

const I18N = {
  en: {
    title: 'AS{asn} — BGP prefixes',
    badge: 'private · noindex',
    page_label: 'Autonomous system',
    table_title: 'Announced prefixes',
    sort_hint: 'Click a column header to sort; clicking again reverses the order.',
    th_prefix: 'Prefix', th_type: 'Type', th_bits: 'Mask',
    total_n: n => (n === 1 ? '1 network' : n + ' networks'),
    updated: 'RIPEstat data from {d}',
    truncated: 'and {n} more not shown (list is capped server-side)',
    footer: 'Prefix list: RIPE NCC (RIPEstat open data), cached for 24 hours. ' +
      'The service is private and not indexed by search engines.',
  },
  ru: {
    title: 'AS{asn} — диапазоны BGP',
    badge: 'приватно · noindex',
    page_label: 'Автономная система',
    table_title: 'Анонсируемые префиксы',
    sort_hint: 'Нажмите на заголовок столбца для сортировки; повторный клик меняет направление.',
    th_prefix: 'Префикс', th_type: 'Тип', th_bits: 'Маска',
    total_n: n => ruPlural(n, '1 сеть', n + ' сети', n + ' сетей'),
    updated: 'данные RIPEstat от {d}',
    truncated: 'и ещё {n} не показано (список ограничен на сервере)',
    footer: 'Список префиксов: RIPE NCC (открытые данные RIPEstat), кэш 24 часа. ' +
      'Сервис приватный и не индексируется поисковыми системами.',
  },
};

function ruPlural(n, one, few, many) {
  const m10 = n % 10, m100 = n % 100;
  if (m10 === 1 && m100 !== 11) return one;
  if (m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14)) return few;
  return many;
}

const t = (key, vars) => {
  let s = (I18N[LANG] && I18N[LANG][key]) || I18N.en[key] || key;
  if (vars) for (const [k, v] of Object.entries(vars)) s = s.replaceAll('{' + k + '}', v);
  return s;
};

let LANG = 'en';

function el(tag, cls, text) {
  const n = document.createElement(tag);
  if (cls) n.className = cls;
  if (text !== undefined) n.textContent = text;
  return n;
}

function applyStatic() {
  document.documentElement.lang = LANG;
  document.title = t('title', { asn: DATA.asn });
  document.querySelectorAll('[data-i18n]').forEach((n) => { n.textContent = t(n.dataset.i18n); });
  document.querySelectorAll('.lang-btn').forEach((b) => {
    b.classList.toggle('active', b.dataset.lang === LANG);
  });
}

/* ---------- разбор префиксов для умной сортировки ---------- */

// "176.192.19.0/24" → { fam: 4, bytes: [176,192,19,0], bits: 24 }
// "2400:cb00::/32"  → { fam: 6, bytes: [16 байт по числам], bits: 32 }
function parsePrefix(p) {
  const [addr, bitsStr] = p.split('/');
  const bits = parseInt(bitsStr, 10) || 0;
  if (addr.includes(':')) {
    // Разворачиваем :: и группы — современный браузер умеет через URL? Нет,
    // парсим вручную: IPv6 до 8 групп по 16 бит.
    const groups = new Array(8).fill(0);
    let parts = addr.split('::');
    let head = parts[0] ? parts[0].split(':').filter(Boolean) : [];
    let tail = parts.length > 1 && parts[1] ? parts[1].split(':').filter(Boolean) : [];
    if (parts.length === 1) tail = [];
    const gap = 8 - head.length - tail.length;
    for (let i = 0; i < head.length; i++) groups[i] = parseInt(head[i], 16) || 0;
    for (let i = 0; i < tail.length; i++) groups[8 - tail.length + i] = parseInt(tail[i], 16) || 0;
    void gap;
    const bytes = [];
    for (const g of groups) bytes.push((g >> 8) & 0xff, g & 0xff);
    return { fam: 6, bytes, bits };
  }
  const bytes = addr.split('.').map((x) => parseInt(x, 10) || 0);
  while (bytes.length < 4) bytes.push(0);
  return { fam: 4, bytes, bits };
}

// Сравнение: IPv4 раньше IPv6, затем по адресу попиктно, при равенстве — по маске
function cmpPrefix(a, b) {
  const pa = parsePrefix(a), pb = parsePrefix(b);
  if (pa.fam !== pb.fam) return pa.fam - pb.fam;
  const len = Math.max(pa.bytes.length, pb.bytes.length);
  for (let i = 0; i < len; i++) {
    const d = (pa.bytes[i] || 0) - (pb.bytes[i] || 0);
    if (d !== 0) return d;
  }
  return pa.bits - pb.bits;
}

/* ---------- состояние таблицы ---------- */

let sortKey = 'prefix';
let sortDir = 1; // 1 = по возрастанию

function sortedRows() {
  const rows = DATA.prefixes.map((p) => {
    const pp = parsePrefix(p);
    return { prefix: p, type: pp.fam === 4 ? 'IPv4' : 'IPv6', bits: pp.bits };
  });
  const cmpText = (a, b, k) => String(a[k]).localeCompare(String(b[k]));
  rows.sort((a, b) => {
    let r = 0;
    if (sortKey === 'prefix') r = cmpPrefix(a.prefix, b.prefix);
    else if (sortKey === 'type') r = cmpText(a, b, 'type');
    else r = a.bits - b.bits;
    return r * sortDir;
  });
  return rows;
}

function renderTable() {
  const tbody = $('tbl').querySelector('tbody');
  tbody.replaceChildren();
  for (const row of sortedRows()) {
    const tr = el('tr');
    tr.append(el('td', 'mono', row.prefix));
    tr.append(el('td', null, row.type));
    tr.append(el('td', 'mono', '/' + row.bits));
    tbody.append(tr);
  }
  // Индикатор направления в заголовке
  document.querySelectorAll('#tbl thead th').forEach((th) => {
    const base = t('th_' + th.dataset.key);
    th.textContent = base + (th.dataset.key === sortKey ? (sortDir > 0 ? ' ↑' : ' ↓') : '');
  });
  // Отметка об усечении списка на сервере (крупные AS > 10000 префиксов)
  const cut = DATA.total - DATA.prefixes.length;
  const note = $('truncated');
  if (cut > 0) {
    note.hidden = false;
    note.textContent = t('truncated', { n: cut });
  } else {
    note.hidden = true;
  }
}

function bindSort() {
  document.querySelectorAll('#tbl thead th').forEach((th) => {
    th.addEventListener('click', () => {
      const key = th.dataset.key;
      if (sortKey === key) sortDir = -sortDir;
      else { sortKey = key; sortDir = 1; }
      renderTable();
    });
  });
}

function bindLangButtons() {
  document.querySelectorAll('.lang-btn').forEach((b) => {
    b.addEventListener('click', () => {
      LANG = b.dataset.lang;
      try { localStorage.setItem('ipwhois.lang', LANG); } catch { /* приватный режим */ }
      applyStatic();
      renderStaticDynamic();
    });
  });
}

// Части, зависящие от языка (кроме заголовков таблицы — их перерисовывает renderTable)
function renderStaticDynamic() {
  $('asn-title').textContent = 'AS' + DATA.asn;
  $('asn-total').textContent = I18N[LANG].total_n(DATA.total);
  if (DATA.updated) {
    $('asn-updated').textContent = t('updated', {
      d: new Date(DATA.updated).toLocaleString(LANG === 'ru' ? 'ru-RU' : 'en-US', { dateStyle: 'short', timeStyle: 'short' }),
    });
  }
  renderTable();
}

function main() {
  // Язык: выбор пользователя > подсказка сервера (по стране из GeoIP) > en
  let saved = null;
  try { saved = localStorage.getItem('ipwhois.lang'); } catch { /* нет доступа */ }
  LANG = saved || DATA.lang || 'en';
  bindLangButtons();
  bindSort();
  applyStatic();
  renderStaticDynamic();
}

main();
