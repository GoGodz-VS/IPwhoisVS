/* Клиентская логика страницы ipwhois.
   Всё локально: никаких внешних запросов, аналитики и библиотек. */

'use strict';

const $ = (id) => document.getElementById(id);

// Человеческие подписи для значений из API
const IP_SOURCE_RU = {
  'x-forwarded-for': 'из X-Forwarded-For (за Caddy)',
  'x-real-ip': 'из X-Real-IP',
  socket: 'из TCP-соединения',
};
const DEVICE_RU = {
  desktop: 'настольный',
  mobile: 'мобильный',
  tablet: 'планшет',
  bot: 'робот/краулер',
};
const CLASS_RU = {
  public: 'публичный',
  private: 'приватный (NAT)',
  loopback: 'loopback',
  cgnat: 'CGNAT оператора',
  reserved: 'зарезервированный',
};

function el(tag, cls, text) {
  const n = document.createElement(tag);
  if (cls) n.className = cls;
  if (text !== undefined) n.textContent = text;
  return n;
}

// Пара «ключ–значение» в <dl>
function kv(dl, key, value, mono) {
  if (value === undefined || value === null || value === '') return;
  dl.append(el('dt', null, key));
  const dd = el('dd', mono ? 'mono' : null, String(value));
  dl.append(dd);
}

// Результат проверки в списке
function check(list, kind, text) {
  const marks = { ok: '✓', warn: '!', bad: '✗', info: 'i' };
  const li = el('li', kind);
  li.append(el('span', 'mark', marks[kind] || '·'));
  li.append(el('span', null, text));
  list.append(li);
}

// ---------- Отрисовка данных сервера ----------

function renderHero(d) {
  $('ip').textContent = d.ip;
  $('ip-type').textContent = d.ip_type;
  $('ip-class').textContent = CLASS_RU[d.ip_class] || d.ip_class;
  $('ip-source').textContent = IP_SOURCE_RU[d.ip_source] || d.ip_source;
  if (d.server_time) {
    $('time').textContent = 'данные получены ' +
      new Date(d.server_time).toLocaleTimeString('ru-RU');
  }
  renderPtr(d);
}

// Обратное DNS-имя под IP: вторичная информация, серым цветом.
function renderPtr(d) {
  const box = $('ptr');
  box.replaceChildren();
  if (!d.ptr || !d.ptr.length) return; // нет PTR — строку не показываем вовсе
  box.hidden = false;
  box.append(el('span', 'ptr-label', 'PTR: '));
  box.append(d.ptr.join(', '));
}

function renderGeo(d) {
  const dl = $('geo');
  dl.replaceChildren();
  if (!d.geo || !d.geo.found) {
    dl.append(el('dt', null, 'Страна'));
    dl.append(el('dd', null, 'нет данных (локальный адрес или база не загружена)'));
    return;
  }
  const g = d.geo;
  if (g.country) {
    dl.append(el('dt', null, 'Страна'));
    dl.append(el('dd', null, (g.country_flag ? g.country_flag + ' ' : '') + g.country));
  }
  kv(dl, 'Регион', g.region);
  kv(dl, 'Город', g.city);
  kv(dl, 'Индекс', g.postal);
  kv(dl, 'Часовой пояс', g.timezone);
  if (g.latitude !== undefined && g.latitude !== 0 || g.longitude) {
    kv(dl, 'Координаты', `${(+g.latitude).toFixed(2)}, ${(+g.longitude).toFixed(2)}` +
      (g.accuracy_km ? ` (±${g.accuracy_km} км)` : ''), true);
  }
}

function renderNet(d) {
  const dl = $('net');
  dl.replaceChildren();
  const g = d.geo;
  if (!g || !g.asn) {
    dl.append(el('dt', null, 'Провайдер'));
    dl.append(el('dd', null, 'нет данных в базе ASN'));
    $('asn-ranges').replaceChildren();
    return;
  }
  kv(dl, 'ASN', 'AS' + g.asn, true);
  kv(dl, 'Организация', g.asn_org);
  renderRanges(d);
}

// Диапазоны AS: ≤5 показываем сразу, больше — свёрнуто (<details>),
// в списке не более 300 строк, остальное считаем в подписи.
const RANGE_INLINE_LIMIT = 5;
const RANGE_DISPLAY_MAX = 300;

function renderRanges(d) {
  const box = $('asn-ranges');
  box.replaceChildren();
  const r = d.asn_ranges;
  if (!r || !r.prefixes || !r.prefixes.length) return;

  const wrap = el('div', 'ranges');
  const head = el('div', 'ranges-head');
  head.append('Диапазоны AS: ');
  head.append(el('b', null, r.total + ' ' + plural(r.total, 'сеть', 'сети', 'сетей')));
  wrap.append(head);

  const shown = r.prefixes.slice(0, RANGE_DISPLAY_MAX);
  const text = shown.join('\n');

  if (r.total <= RANGE_INLINE_LIMIT) {
    wrap.append(el('code', 'range-list', text));
  } else {
    const det = el('details');
    det.append(el('summary', null, 'Показать список'));
    det.append(el('code', 'range-list', text));
    wrap.append(det);
  }

  if (r.total > shown.length) {
    wrap.append(el('div', 'ranges-more',
      `…и ещё ${(r.total - shown.length).toLocaleString('ru-RU')} (показаны первые ${shown.length})`));
  }
  if (r.updated_at) {
    wrap.append(el('div', 'ranges-more',
      'Данные RIPEstat от ' + new Date(r.updated_at).toLocaleString('ru-RU', { dateStyle: 'short', timeStyle: 'short' })));
  }
  box.append(wrap);
}

// 1 сеть / 2 сети / 5 сетей
function plural(n, one, few, many) {
  const m10 = n % 10, m100 = n % 100;
  if (m10 === 1 && m100 !== 11) return one;
  if (m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14)) return few;
  return many;
}

function renderBrowser(d) {
  const dl = $('browser');
  dl.replaceChildren();
  kv(dl, 'Браузер', [d.ua.browser, d.ua.version].filter(Boolean).join(' '));
  kv(dl, 'ОС', d.ua.os);
  kv(dl, 'Устройство', DEVICE_RU[d.ua.device] || d.ua.device);
  kv(dl, 'Язык (Accept-Language)', d.lang);
  kv(dl, 'User-Agent', d.ua.raw ? d.ua.raw.slice(0, 60) + (d.ua.raw.length > 60 ? '…' : '') : '—');
  $('raw-ua').textContent = d.ua.raw || '(пусто)';
}

function renderHeaders(d) {
  const t = $('headers');
  t.replaceChildren();
  const keys = Object.keys(d.headers || {}).sort();
  for (const k of keys) {
    const tr = el('tr');
    tr.append(el('th', null, k));
    tr.append(el('td', null, d.headers[k].join(', ')));
    t.append(tr);
  }
}

// ---------- Клиентские проверки ----------

// IANA-зона → страна. База DB-IP Lite не содержит time_zone города, поэтому
// сравниваем страну часового пояса браузера со страной из гео-базы.
// Список покрывает большинство реальных пользователей; неизвестная зона —
// проверка просто пропускается.
const TZ_COUNTRY = {
  // Россия (все 11 зон + реформы 2016)
  'Europe/Kaliningrad': 'RU', 'Europe/Moscow': 'RU', 'Europe/Simferopol': 'RU',
  'Europe/Kirov': 'RU', 'Europe/Astrakhan': 'RU', 'Europe/Saratov': 'RU',
  'Europe/Volgograd': 'RU', 'Europe/Ulyanovsk': 'RU', 'Europe/Samara': 'RU',
  'Asia/Yekaterinburg': 'RU', 'Asia/Tobolsk': 'RU', 'Asia/Tyumen': 'RU',
  'Asia/Omsk': 'RU', 'Asia/Novosibirsk': 'RU', 'Asia/Barnaul': 'RU',
  'Asia/Tomsk': 'RU', 'Asia/Novokuznetsk': 'RU', 'Asia/Krasnoyarsk': 'RU',
  'Asia/Irkutsk': 'RU', 'Asia/Chita': 'RU', 'Asia/Yakutsk': 'RU',
  'Asia/Srednekolymsk': 'RU', 'Asia/Magadan': 'RU', 'Asia/Sakhalin': 'RU',
  'Asia/Vladivostok': 'RU', 'Asia/Ust-Nera': 'RU', 'Asia/Kamchatka': 'RU',
  'Asia/Anadyr': 'RU',
  // Европа
  'Europe/Kyiv': 'UA', 'Europe/Uzhgorod': 'UA', 'Europe/Zaporozhye': 'UA',
  'Europe/Minsk': 'BY', 'Europe/Kishinev': 'MD', 'Europe/Riga': 'LV',
  'Europe/Tallinn': 'EE', 'Europe/Vilnius': 'LT', 'Europe/Warsaw': 'PL',
  'Europe/Berlin': 'DE', 'Europe/Paris': 'FR', 'Europe/London': 'GB',
  'Europe/Madrid': 'ES', 'Europe/Rome': 'IT', 'Europe/Prague': 'CZ',
  'Europe/Amsterdam': 'NL', 'Europe/Zurich': 'CH', 'Europe/Vienna': 'AT',
  'Europe/Stockholm': 'SE', 'Europe/Oslo': 'NO', 'Europe/Copenhagen': 'DK',
  'Europe/Helsinki': 'FI', 'Europe/Bucharest': 'RO', 'Europe/Sofia': 'BG',
  'Europe/Budapest': 'HU', 'Europe/Athens': 'GR', 'Europe/Lisbon': 'PT',
  'Europe/Brussels': 'BE', 'Europe/Dublin': 'IE', 'Europe/Bratislava': 'SK',
  'Europe/Ljubljana': 'SI', 'Europe/Zagreb': 'HR', 'Europe/Belgrade': 'RS',
  'Europe/Skopje': 'MK', 'Europe/Sarajevo': 'BA', 'Europe/Tirane': 'AL',
  'Europe/Luxembourg': 'LU', 'Europe/Istanbul': 'TR', 'Europe/Tbilisi': 'GE',
  'Europe/Yerevan': 'AM', 'Europe/Nicosia': 'CY', 'Europe/Monaco': 'MC',
  'Europe/Andorra': 'AD', 'Europe/Malta': 'MT', 'Europe/Gibraltar': 'GI',
  // Кавказ и Центральная Азия
  'Asia/Baku': 'AZ', 'Asia/Tbilisi': 'GE', 'Asia/Yerevan': 'AM',
  'Asia/Almaty': 'KZ', 'Asia/Atyrau': 'KZ', 'Asia/Qostanay': 'KZ',
  'Asia/Aqtobe': 'KZ', 'Asia/Oral': 'KZ', 'Asia/Tashkent': 'UZ',
  'Asia/Bishkek': 'KG', 'Asia/Dushanbe': 'TJ', 'Asia/Ashgabat': 'TM',
  // Ближний Восток и Южная Азия
  'Asia/Tehran': 'IR', 'Asia/Baghdad': 'IQ', 'Asia/Beirut': 'LB',
  'Asia/Damascus': 'SY', 'Asia/Amman': 'JO', 'Asia/Jerusalem': 'IL',
  'Asia/Riyadh': 'SA', 'Asia/Dubai': 'AE', 'Asia/Qatar': 'QA',
  'Asia/Kuwait': 'KW', 'Asia/Bahrain': 'BH', 'Asia/Muscat': 'OM',
  'Asia/Aden': 'YE', 'Asia/Karachi': 'PK', 'Asia/Kolkata': 'IN',
  'Asia/Colombo': 'LK', 'Asia/Kathmandu': 'NP', 'Asia/Dhaka': 'BD',
  'Asia/Thimphu': 'BT', 'Asia/Yangon': 'MM',
  // Восточная и Юго-Восточная Азия
  'Asia/Bangkok': 'TH', 'Asia/Ho_Chi_Minh': 'VN', 'Asia/Phnom_Penh': 'KH',
  'Asia/Vientiane': 'LA', 'Asia/Kuala_Lumpur': 'MY', 'Asia/Singapore': 'SG',
  'Asia/Jakarta': 'ID', 'Asia/Manila': 'PH', 'Asia/Shanghai': 'CN',
  'Asia/Hong_Kong': 'HK', 'Asia/Macau': 'MO', 'Asia/Taipei': 'TW',
  'Asia/Seoul': 'KR', 'Asia/Tokyo': 'JP', 'Asia/Ulaanbaatar': 'MN',
  // Америка и Океания
  'America/New_York': 'US', 'America/Chicago': 'US', 'America/Denver': 'US',
  'America/Los_Angeles': 'US', 'America/Phoenix': 'US', 'America/Anchorage': 'US',
  'America/Toronto': 'CA', 'America/Vancouver': 'CA', 'America/Edmonton': 'CA',
  'America/Winnipeg': 'CA', 'America/Halifax': 'CA', 'America/Mexico_City': 'MX',
  'America/Sao_Paulo': 'BR', 'America/Bogota': 'CO', 'America/Lima': 'PE',
  'America/Santiago': 'CL', 'America/Buenos_Aires': 'AR',
  'Australia/Sydney': 'AU', 'Australia/Melbourne': 'AU',
  'Australia/Brisbane': 'AU', 'Australia/Perth': 'AU', 'Australia/Adelaide': 'AU',
  'Pacific/Auckland': 'NZ',
  // Африка
  'Africa/Cairo': 'EG', 'Africa/Johannesburg': 'ZA', 'Africa/Lagos': 'NG',
  'Africa/Nairobi': 'KE', 'Africa/Casablanca': 'MA', 'Africa/Algiers': 'DZ',
  'Africa/Tunis': 'TN',
};

// Сравнение страны часового пояса браузера со страной из гео-базы
function checkTimezone(d, list) {
  let tz;
  try { tz = Intl.DateTimeFormat().resolvedOptions().timeZone; } catch { tz = null; }
  if (!tz) { check(list, 'info', 'Браузер не сообщил часовой пояс'); return; }
  if (!d.geo || !d.geo.country_code) {
    check(list, 'info', `Часовой пояс браузера: ${tz} (гео не определено — сравнить не с чем)`);
    return;
  }
  const tzCountry = TZ_COUNTRY[tz];
  if (!tzCountry) {
    check(list, 'info', `Часовой пояс браузера: ${tz} (страна зоны неизвестна — сравнение пропущено)`);
    return;
  }
  if (tzCountry === d.geo.country_code) {
    check(list, 'ok', `Часовой пояс (${tz}) соответствует стране гео (${d.geo.country_code})`);
  } else {
    check(list, 'warn', `По часовому поясу вы в ${tzCountry}, а гео-база показывает ${d.geo.country_code} — похоже на VPN/прокси`);
  }
}

// WebRTC: какие адреса видит браузер через ICE-кандидаты (STUN не используется,
// запросы наружу не делаются — только локальное перечисление)
function checkWebRTC(d, list) {
  if (typeof RTCPeerConnection === 'undefined') {
    check(list, 'info', 'WebRTC недоступен в этом браузере');
    return;
  }
  let pc;
  try { pc = new RTCPeerConnection({ iceServers: [] }); } catch {
    check(list, 'info', 'WebRTC заблокирован настройками браузера');
    return;
  }
  const found = new Set();
  let mdns = false;
  pc.createDataChannel('probe');
  pc.onicecandidate = (e) => {
    if (!e.candidate) {
      pc.close();
      report();
      return;
    }
    // Формат SDP: "candidate:<foundation> <component> <proto> <priority> <address> <port> typ ..."
    const parts = e.candidate.candidate.trim().split(/\s+/);
    if (parts.length < 6 || !parts[0].startsWith('candidate:')) return;
    const ip = parts[4];
    if (ip.endsWith('.local')) { mdns = true; return; } // браузер скрыл адрес через mDNS
    found.add(ip);
  };
  pc.createOffer().then((o) => pc.setLocalDescription(o)).catch(() => {
    check(list, 'info', 'Не удалось собрать WebRTC-кандидаты');
  });

  const report = () => {
    const leaked = [...found].filter((ip) => ip !== d.ip);
    if (leaked.some((ip) => !/^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.|127\.|::1|fc|fd)/.test(ip))) {
      check(list, 'bad', `WebRTC показывает адрес ${leaked.join(', ')} в обход вашего соединения — возможна утечка реального IP`);
    } else if (leaked.length) {
      check(list, 'info', `WebRTC видит только локальные адреса (${leaked.join(', ')}) — наружу они не идут`);
    } else if (mdns) {
      check(list, 'ok', 'WebRTC-адреса скрыты браузером (mDNS)');
    } else {
      check(list, 'ok', 'WebRTC-кандидаты не обнаружены');
    }
  };
}

// Язык браузера против страны гео — просто заметка, не ошибка
function checkLanguage(d, list) {
  const lang = d.lang || navigator.language || '';
  if (!d.geo || !d.geo.country_code || !lang) return;
  const langPrefix = lang.slice(0, 2).toLowerCase();
  const cc = d.geo.country_code.toLowerCase();
  const ccToLang = { ru: 'ru', de: 'de', fr: 'fr', es: 'es', it: 'it', pl: 'pl', ua: 'uk', jp: 'ja', cn: 'zh', br: 'pt', us: 'en', gb: 'en' };
  const expected = ccToLang[cc];
  if (expected && expected !== langPrefix) {
    check(list, 'info', `Язык браузера (${langPrefix}) необычен для страны (${d.geo.country_code}) — не ошибка, просто заметка`);
  }
}

// ---------- Копирование и запуск ----------

function bindCopy() {
  const btn = $('copy');
  btn.addEventListener('click', async () => {
    try {
      await navigator.clipboard.writeText($('ip').textContent);
      btn.textContent = 'Скопировано ✓';
      btn.classList.add('ok');
      setTimeout(() => { btn.textContent = 'Копировать'; btn.classList.remove('ok'); }, 1500);
    } catch {
      btn.textContent = 'Не вышло';
      setTimeout(() => { btn.textContent = 'Копировать'; }, 1500);
    }
  });
}

// Подставляем реальный хост в примеры API (репозиторий публикуется без
// упоминания боевого домена — страница показывает его сама).
function fillHostExamples() {
  const host = window.location.host || 'ip.example.org';
  document.querySelectorAll('.host-name').forEach((n) => { n.textContent = host; });
}

async function main() {
  fillHostExamples();
  bindCopy();
  try {
    const resp = await fetch('/api/v1/info', { headers: { Accept: 'application/json' } });
    if (!resp.ok) throw new Error('HTTP ' + resp.status);
    const d = await resp.json();
    renderHero(d);
    renderGeo(d);
    renderNet(d);
    renderBrowser(d);
    renderHeaders(d);

    const list = $('checks');
    checkTimezone(d, list);
    checkLanguage(d, list);
    checkWebRTC(d, list);
  } catch (err) {
    $('ip').textContent = '—';
    const list = $('checks');
    check(list, 'bad', 'Не удалось получить данные с сервера: ' + err.message);
  }
}

main();
