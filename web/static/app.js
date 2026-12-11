/* Клиентская логика страницы ipwhois: i18n (EN/RU), отрисовка данных,
   локальные проверки. Всё локально: никаких внешних запросов и библиотек. */

'use strict';

const $ = (id) => document.getElementById(id);

/* ---------- i18n ---------- */

const I18N = {
  en: {
    title: 'My IP — address and geolocation',
    badge: 'private · noindex',
    hero_label: 'Your IP address (as the server sees it)',
    copy: 'Copy', copied: 'Copied ✓', copy_fail: 'No luck',
    ptr_label: 'PTR: ',
    ptr_none: 'no record (not set by the network owner — common for mobile and residential ranges)',
    data_fetched: 'data fetched',
    geo_none: 'no data (local address or database not loaded)',
    isp_none: 'not found in the ASN database',
    ranges_head: 'AS prefixes:',
    ranges_link: 'full list',
    ranges_more: 'and {n} more — ',
    updated: 'RIPEstat data from {d}',
    card_geo: 'Geolocation', card_net: 'Network and provider',
    card_browser: 'Browser', card_checks: 'In-browser checks',
    card_headers: 'Request headers',
    headers_summary: 'Show all request headers',
    hdr_hint: 'Via and X-Forwarded-* are added by our reverse proxy to every request — this is normal, your browser does not send them',
    raw_ua: 'Raw User-Agent',
    checks_hint: 'Local checks in your browser: comparing your environment with the server data.',
    // подписи «ключ–значение»
    l_country: 'Country', l_region: 'Region', l_city: 'City', l_postal: 'Postal code',
    l_timezone: 'Time zone', l_coords: 'Coordinates',
    l_asn: 'ASN', l_org: 'Organization', l_isp: 'ISP',
    l_browser: 'Browser', l_os: 'OS', l_device: 'Device',
    l_lang: 'Language (Accept-Language)', l_ua: 'User-Agent',
    l_unknown: 'Unknown',
    // классы адресов и источники
    cls_public: 'public', cls_private: 'private (NAT)', cls_loopback: 'loopback',
    cls_cgnat: 'carrier CGNAT', cls_reserved: 'reserved',
    src_xff: 'behind a proxy/VPN (from X-Forwarded-For)',
    src_xff_direct: 'direct connection (no proxy/VPN)', src_xreal: 'from X-Real-IP',
    src_socket: 'from the TCP connection',
    dev_desktop: 'desktop', dev_mobile: 'mobile', dev_tablet: 'tablet', dev_bot: 'bot/crawler',
    // проверки
    tz_none: 'The browser did not report a time zone',
    tz_no_geo: 'Browser time zone: {tz} (geo not detected — nothing to compare)',
    tz_unknown_zone: 'Browser time zone: {tz} (zone country unknown — comparison skipped)',
    tz_ok: 'Time zone ({tz}) matches the geo country ({cc})',
    tz_warn: 'Your time zone says {tzcc}, but geo shows {cc} — looks like VPN/proxy',
    lang_note: 'Browser language ({l}) is unusual for country ({cc}) — not an error, just a note',
    webrtc_na: 'WebRTC unavailable in this browser',
    webrtc_blocked: 'WebRTC blocked by browser settings',
    webrtc_leak: 'WebRTC exposes address {ips} bypassing your connection — possible real-IP leak',
    webrtc_local: 'WebRTC sees only local addresses ({ips}) — they do not leave the machine',
    webrtc_mdns: 'WebRTC addresses hidden by the browser (mDNS)',
    webrtc_empty: 'No WebRTC candidates gathered',
    webrtc_fail: 'Failed to gather WebRTC candidates',
    fetch_error: 'Failed to get data from the server',
    footer: 'The service is not indexed by search engines and keeps no logs of visitor IPs. ' +
      'The page itself makes no external requests; the server performs DNS and RIPEstat lookups ' +
      '(with timeouts and caching) for PTR and AS prefixes. GeoIP database: DB-IP Lite (CC BY 4.0).',
    api_ip_note: '# only the IP, plain text',
    api_info_note: '# full JSON: IP, PTR, geo, ASN, UA',
    api_health_note: '# liveness and database status',
    net_n: n => (n === 1 ? '1 network' : n + ' networks'),
    more: n => 'and ' + n + ' more — ',
  },
  ru: {
    title: 'Мой IP — адрес и геолокация',
    badge: 'приватно · noindex',
    hero_label: 'Ваш IP-адрес (как его видит сервер)',
    copy: 'Копировать', copied: 'Скопировано ✓', copy_fail: 'Не вышло',
    ptr_label: 'PTR: ',
    ptr_none: 'записи нет (не задана владельцем сети — обычное дело для мобильных и домашних диапазонов)',
    data_fetched: 'данные получены',
    geo_none: 'нет данных (локальный адрес или база не загружена)',
    isp_none: 'нет данных в базе ASN',
    ranges_head: 'Диапазоны AS:',
    ranges_link: 'полный список',
    ranges_more: 'и ещё {n} — ',
    updated: 'данные RIPEstat от {d}',
    card_geo: 'Геолокация', card_net: 'Сеть и провайдер',
    card_browser: 'Браузер', card_checks: 'Проверки в браузере',
    card_headers: 'Заголовки запроса',
    headers_summary: 'Показать все заголовки',
    hdr_hint: 'Via и X-Forwarded-* добавляет наш реверс-прокси к каждому запросу — это нормально, браузер их не отправляет',
    raw_ua: 'Сырой User-Agent',
    checks_hint: 'Локальные проверки на стороне клиента: сравнение вашего окружения с данными сервера.',
    l_country: 'Страна', l_region: 'Регион', l_city: 'Город', l_postal: 'Индекс',
    l_timezone: 'Часовой пояс', l_coords: 'Координаты',
    l_asn: 'ASN', l_org: 'Организация', l_isp: 'Провайдер',
    l_browser: 'Браузер', l_os: 'ОС', l_device: 'Устройство',
    l_lang: 'Язык (Accept-Language)', l_ua: 'User-Agent',
    l_unknown: 'Неизвестно',
    cls_public: 'публичный', cls_private: 'приватный (NAT)', cls_loopback: 'loopback',
    cls_cgnat: 'CGNAT оператора', cls_reserved: 'зарезервированный',
    src_xff: 'за прокси/VPN (из X-Forwarded-For)',
    src_xff_direct: 'прямое подключение (без прокси/VPN)', src_xreal: 'из X-Real-IP',
    src_socket: 'из TCP-соединения',
    dev_desktop: 'настольный', dev_mobile: 'мобильный', dev_tablet: 'планшет', dev_bot: 'робот/краулер',
    tz_none: 'Браузер не сообщил часовой пояс',
    tz_no_geo: 'Часовой пояс браузера: {tz} (гео не определено — сравнить не с чем)',
    tz_unknown_zone: 'Часовой пояс браузера: {tz} (страна зоны неизвестна — сравнение пропущено)',
    tz_ok: 'Часовой пояс ({tz}) соответствует стране гео ({cc})',
    tz_warn: 'По часовому поясу вы в {tzcc}, а гео-база показывает {cc} — похоже на VPN/прокси',
    lang_note: 'Язык браузера ({l}) необычен для страны ({cc}) — не ошибка, просто заметка',
    webrtc_na: 'WebRTC недоступен в этом браузере',
    webrtc_blocked: 'WebRTC заблокирован настройками браузера',
    webrtc_leak: 'WebRTC показывает адрес {ips} в обход вашего соединения — возможна утечка реального IP',
    webrtc_local: 'WebRTC видит только локальные адреса ({ips}) — наружу они не идут',
    webrtc_mdns: 'WebRTC-адреса скрыты браузером (mDNS)',
    webrtc_empty: 'WebRTC-кандидаты не собраны',
    webrtc_fail: 'Не удалось собрать WebRTC-кандидаты',
    fetch_error: 'Не удалось получить данные с сервера',
    footer: 'Сервис не индексируется поисковыми системами и не ведёт журналы с IP посетителей. ' +
      'Страница не обращается к внешним ресурсам; для PTR и диапазонов AS сервер выполняет ' +
      'DNS- и RIPEstat-запросы (с таймаутами и кэшем). База геолокации: DB-IP Lite (CC BY 4.0).',
    api_ip_note: '# только IP, текстом',
    api_info_note: '# полный JSON: IP, PTR, гео, ASN, UA',
    api_health_note: '# живость и состояние баз',
    net_n: n => ruPlural(n, '1 сеть', n + ' сети', n + ' сетей'),
    more: n => 'и ещё ' + n + ' — ',
  },
};

// 1 сеть / 2 сети / 5 сетей
function ruPlural(n, one, few, many) {
  const m10 = n % 10, m100 = n % 100;
  if (m10 === 1 && m100 !== 11) return one;
  if (m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14)) return few;
  return many;
}

let LANG = 'en';
let LAST = null; // последний ответ /api/v1/info — для перерисовки при смене языка

const t = (key, vars) => {
  let s = (I18N[LANG] && I18N[LANG][key]) || I18N.en[key] || key;
  if (vars) for (const [k, v] of Object.entries(vars)) s = s.replaceAll('{' + k + '}', v);
  return s;
};

// Применяем словарь к статическим элементам (data-i18n) и <title>/<html lang>
function applyStatic() {
  document.documentElement.lang = LANG;
  document.title = t('title');
  document.querySelectorAll('[data-i18n]').forEach((n) => { n.textContent = t(n.dataset.i18n); });
  document.querySelectorAll('.lang-btn').forEach((b) => {
    b.classList.toggle('active', b.dataset.lang === LANG);
  });
}

function setLang(lang, { save = false, rerender = true } = {}) {
  LANG = I18N[lang] ? lang : 'en';
  if (save) { try { localStorage.setItem('ipwhois.lang', LANG); } catch { /* приватный режим */ } }
  applyStatic();
  if (rerender && LAST) renderAll(LAST);
}

// Выбор языка: явный выбор пользователя > страна гео (RU → русский) > English
function autoLang(geoCC) {
  const saved = (() => { try { return localStorage.getItem('ipwhois.lang'); } catch { return null; } })();
  return saved || (geoCC === 'RU' ? 'ru' : 'en');
}

// ---------- вспомогательные элементы ----------

function el(tag, cls, text) {
  const n = document.createElement(tag);
  if (cls) n.className = cls;
  if (text !== undefined) n.textContent = text;
  return n;
}

function kv(dl, key, value, mono) {
  if (value === undefined || value === null || value === '') return;
  dl.append(el('dt', null, key));
  const dd = el('dd', mono ? 'mono' : null, String(value));
  dl.append(dd);
}

function check(list, kind, text) {
  const marks = { ok: '✓', warn: '!', bad: '✗', info: 'i' };
  const li = el('li', kind);
  li.append(el('span', 'mark', marks[kind] || '·'));
  li.append(el('span', null, text));
  list.append(li);
}

// ---------- отрисовка данных сервера ----------

function renderHero(d) {
  $('ip').textContent = d.ip;
  $('ip-type').textContent = d.ip_type;
  $('ip-class').textContent = t('cls_' + d.ip_class) || d.ip_class;
  $('ip-source').textContent =
    d.ip_source === 'x-forwarded-for' ? t(d.ip_behind_proxy ? 'src_xff' : 'src_xff_direct')
      : d.ip_source === 'x-real-ip' ? t('src_xreal') : t('src_socket');
  if (d.server_time) {
    $('time').textContent = t('data_fetched') + ' ' +
      new Date(d.server_time).toLocaleTimeString(LANG === 'ru' ? 'ru-RU' : 'en-US');
  }
  renderPtr(d);
}

// Обратное DNS-имя под IP: вторичная информация, серым цветом.
// Нет записи — пишем это явно: у мобильных/домашних диапазонов PTR часто не задан.
function renderPtr(d) {
  const box = $('ptr');
  box.replaceChildren();
  if (d.ptr && d.ptr.length) {
    box.hidden = false;
    box.append(el('span', 'ptr-label', t('ptr_label')));
    box.append(d.ptr.join(', '));
  } else if (d.ptr_missing) {
    box.hidden = false;
    box.append(el('span', 'ptr-label', t('ptr_label')));
    box.append(t('ptr_none'));
  } else {
    box.hidden = true; // локальный адрес или PTR выключен — строку не показываем
  }
}

function renderGeo(d) {
  const dl = $('geo');
  dl.replaceChildren();
  if (!d.geo || !d.geo.found) {
    dl.append(el('dt', null, t('l_country')));
    dl.append(el('dd', null, t('geo_none')));
    return;
  }
  const g = d.geo;
  if (g.country) {
    dl.append(el('dt', null, t('l_country')));
    dl.append(el('dd', null, (g.country_flag ? g.country_flag + ' ' : '') + g.country));
  }
  kv(dl, t('l_region'), g.region);
  kv(dl, t('l_city'), g.city);
  kv(dl, t('l_postal'), g.postal);
  kv(dl, t('l_timezone'), g.timezone);
  if (g.latitude !== undefined && g.latitude !== 0 || g.longitude) {
    kv(dl, t('l_coords'), `${(+g.latitude).toFixed(2)}, ${(+g.longitude).toFixed(2)}` +
      (g.accuracy_km ? ` (±${g.accuracy_km} km)` : ''), true);
  }
}

function renderNet(d) {
  const dl = $('net');
  dl.replaceChildren();
  const g = d.geo;
  if (!g || !g.asn) {
    dl.append(el('dt', null, t('l_isp')));
    dl.append(el('dd', null, t('isp_none')));
    $('asn-ranges').replaceChildren();
    return;
  }
  kv(dl, t('l_asn'), 'AS' + g.asn, true);
  kv(dl, t('l_org'), g.asn_org);
  renderRanges(d);
}

// Диапазоны AS: на главной только первые 5 (уже отсортированы сервером:
// IPv4 → IPv6, по возрастанию адреса), полный список — на странице /asn/{num}.
const RANGE_INLINE = 5;

function renderRanges(d) {
  const box = $('asn-ranges');
  box.replaceChildren();
  const r = d.asn_ranges;
  if (!r || !r.prefixes || !r.prefixes.length) return;

  const wrap = el('div', 'ranges');
  const head = el('div', 'ranges-head');
  head.append(t('ranges_head') + ' ');
  head.append(el('b', null, I18N[LANG].net_n(r.total)));
  wrap.append(head);

  wrap.append(el('code', 'range-list', r.prefixes.slice(0, RANGE_INLINE).join('\n')));

  if (r.total > RANGE_INLINE) {
    const p = el('p', 'ranges-more');
    p.append(I18N[LANG].more(r.total - RANGE_INLINE));
    const a = el('a', 'ranges-link', t('ranges_link'));
    a.href = '/asn/' + d.geo.asn + '?lang=' + LANG;
    p.append(a);
    wrap.append(p);
  }
  if (r.updated_at) {
    wrap.append(el('div', 'ranges-more', t('updated',
      { d: new Date(r.updated_at).toLocaleString(LANG === 'ru' ? 'ru-RU' : 'en-US', { dateStyle: 'short', timeStyle: 'short' }) })));
  }
  box.append(wrap);
}

function renderBrowser(d) {
  const dl = $('browser');
  dl.replaceChildren();
  kv(dl, t('l_browser'), [d.ua.browser, d.ua.version].filter(Boolean).join(' '));
  kv(dl, t('l_os'), d.ua.os);
  kv(dl, t('l_device'), t('dev_' + d.ua.device) || d.ua.device);
  kv(dl, t('l_lang'), d.lang);
  kv(dl, t('l_ua'), d.ua.raw ? d.ua.raw.slice(0, 60) + (d.ua.raw.length > 60 ? '…' : '') : '—');
  $('raw-ua').textContent = d.ua.raw || '(empty)';
}

// Заголовки, которые реверс-прокси добавляет к каждому запросу сам —
// подсвечиваем, чтобы не путать их с заголовками браузера посетителя.
const PROXY_HEADERS = new Set(['via', 'x-forwarded-for', 'x-forwarded-host', 'x-forwarded-proto', 'x-real-ip']);

function renderHeaders(d) {
  const table = $('headers');
  table.replaceChildren();
  const keys = Object.keys(d.headers || {}).sort();
  for (const k of keys) {
    const tr = el('tr', PROXY_HEADERS.has(k.toLowerCase()) ? 'proxied' : null);
    tr.append(el('th', null, k));
    tr.append(el('td', null, d.headers[k].join(', ')));
    table.append(tr);
  }
}

function renderAll(d) {
  renderHero(d);
  renderGeo(d);
  renderNet(d);
  renderBrowser(d);
  renderHeaders(d);
  renderChecks(d);
}

// Проверки: пересобираются при каждой смене языка
function renderChecks(d) {
  const list = $('checks');
  list.replaceChildren();
  checkTimezone(d, list);
  checkLanguage(d, list);
  checkWebRTC(d, list);
}

// ---------- Клиентские проверки ----------

// IANA-зона → страна. База DB-IP Lite не содержит time_zone города, поэтому
// сравниваем страну часового пояса браузера со страной из гео-базы.
const TZ_COUNTRY = {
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
  'Asia/Baku': 'AZ', 'Asia/Almaty': 'KZ', 'Asia/Atyrau': 'KZ', 'Asia/Qostanay': 'KZ',
  'Asia/Aqtobe': 'KZ', 'Asia/Oral': 'KZ', 'Asia/Tashkent': 'UZ',
  'Asia/Bishkek': 'KG', 'Asia/Dushanbe': 'TJ', 'Asia/Ashgabat': 'TM',
  'Asia/Tehran': 'IR', 'Asia/Baghdad': 'IQ', 'Asia/Beirut': 'LB',
  'Asia/Damascus': 'SY', 'Asia/Amman': 'JO', 'Asia/Jerusalem': 'IL',
  'Asia/Riyadh': 'SA', 'Asia/Dubai': 'AE', 'Asia/Qatar': 'QA',
  'Asia/Kuwait': 'KW', 'Asia/Bahrain': 'BH', 'Asia/Muscat': 'OM',
  'Asia/Aden': 'YE', 'Asia/Karachi': 'PK', 'Asia/Kolkata': 'IN',
  'Asia/Colombo': 'LK', 'Asia/Kathmandu': 'NP', 'Asia/Dhaka': 'BD',
  'Asia/Thimphu': 'BT', 'Asia/Yangon': 'MM',
  'Asia/Bangkok': 'TH', 'Asia/Ho_Chi_Minh': 'VN', 'Asia/Phnom_Penh': 'KH',
  'Asia/Vientiane': 'LA', 'Asia/Kuala_Lumpur': 'MY', 'Asia/Singapore': 'SG',
  'Asia/Jakarta': 'ID', 'Asia/Manila': 'PH', 'Asia/Shanghai': 'CN',
  'Asia/Hong_Kong': 'HK', 'Asia/Macau': 'MO', 'Asia/Taipei': 'TW',
  'Asia/Seoul': 'KR', 'Asia/Tokyo': 'JP', 'Asia/Ulaanbaatar': 'MN',
  'America/New_York': 'US', 'America/Chicago': 'US', 'America/Denver': 'US',
  'America/Los_Angeles': 'US', 'America/Phoenix': 'US', 'America/Anchorage': 'US',
  'America/Toronto': 'CA', 'America/Vancouver': 'CA', 'America/Edmonton': 'CA',
  'America/Winnipeg': 'CA', 'America/Halifax': 'CA', 'America/Mexico_City': 'MX',
  'America/Sao_Paulo': 'BR', 'America/Bogota': 'CO', 'America/Lima': 'PE',
  'America/Santiago': 'CL', 'America/Buenos_Aires': 'AR',
  'Australia/Sydney': 'AU', 'Australia/Melbourne': 'AU',
  'Australia/Brisbane': 'AU', 'Australia/Perth': 'AU', 'Australia/Adelaide': 'AU',
  'Pacific/Auckland': 'NZ',
  'Africa/Cairo': 'EG', 'Africa/Johannesburg': 'ZA', 'Africa/Lagos': 'NG',
  'Africa/Nairobi': 'KE', 'Africa/Casablanca': 'MA', 'Africa/Algiers': 'DZ',
  'Africa/Tunis': 'TN',
};

function checkTimezone(d, list) {
  let tz;
  try { tz = Intl.DateTimeFormat().resolvedOptions().timeZone; } catch { tz = null; }
  if (!tz) { check(list, 'info', t('tz_none')); return; }
  if (!d.geo || !d.geo.country_code) {
    check(list, 'info', t('tz_no_geo', { tz }));
    return;
  }
  const tzCountry = TZ_COUNTRY[tz];
  if (!tzCountry) { check(list, 'info', t('tz_unknown_zone', { tz })); return; }
  if (tzCountry === d.geo.country_code) {
    check(list, 'ok', t('tz_ok', { tz, cc: d.geo.country_code }));
  } else {
    check(list, 'warn', t('tz_warn', { tzcc: tzCountry, cc: d.geo.country_code }));
  }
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
    check(list, 'info', t('lang_note', { l: langPrefix, cc: d.geo.country_code }));
  }
}

// WebRTC: какие адреса видит браузер через ICE-кандидаты (STUN не используется,
// запросы наружу не делаются — только локальное перечисление)
function checkWebRTC(d, list) {
  if (typeof RTCPeerConnection === 'undefined') {
    check(list, 'info', t('webrtc_na'));
    return;
  }
  let pc;
  try { pc = new RTCPeerConnection({ iceServers: [] }); } catch {
    check(list, 'info', t('webrtc_blocked'));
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
    check(list, 'info', t('webrtc_fail'));
  });

  const report = () => {
    const leaked = [...found].filter((ip) => ip !== d.ip);
    if (leaked.some((ip) => !/^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.|127\.|::1|fc|fd)/.test(ip))) {
      check(list, 'bad', t('webrtc_leak', { ips: leaked.join(', ') }));
    } else if (leaked.length) {
      check(list, 'info', t('webrtc_local', { ips: leaked.join(', ') }));
    } else if (mdns) {
      check(list, 'ok', t('webrtc_mdns'));
    } else {
      check(list, 'ok', t('webrtc_empty'));
    }
  };
}

// ---------- Копирование, язык и запуск ----------

function bindCopy() {
  const btn = $('copy');
  btn.addEventListener('click', async () => {
    try {
      await navigator.clipboard.writeText($('ip').textContent);
      btn.textContent = t('copied');
      btn.classList.add('ok');
      setTimeout(() => { btn.textContent = t('copy'); btn.classList.remove('ok'); }, 1500);
    } catch {
      btn.textContent = t('copy_fail');
      setTimeout(() => { btn.textContent = t('copy'); }, 1500);
    }
  });
}

// Подставляем реальный хост в примеры API (репозиторий публикуется без
// упоминания боевого домена — страница показывает его сама).
function fillHostExamples() {
  const host = window.location.host || 'ip.example.org';
  document.querySelectorAll('.host-name').forEach((n) => { n.textContent = host; });
}

function bindLangButtons() {
  document.querySelectorAll('.lang-btn').forEach((b) => {
    b.addEventListener('click', () => setLang(b.dataset.lang, { save: true }));
  });
}

async function main() {
  fillHostExamples();
  bindCopy();
  bindLangButtons();
  // Стартовый язык: сохранённый выбор, иначе English (после получения гео
  // для посетителей из РФ переключится на русский автоматически).
  LANG = (() => { try { return localStorage.getItem('ipwhois.lang'); } catch { return null; } })() || 'en';
  applyStatic();

  try {
    const resp = await fetch('/api/v1/info', { headers: { Accept: 'application/json' } });
    if (!resp.ok) throw new Error('HTTP ' + resp.status);
    const d = await resp.json();
    LAST = d;

    // Автовыбор языка по стране (если пользователь не выбирал вручную).
    const wanted = autoLang(d.geo && d.geo.country_code);
    if (wanted !== LANG) { LANG = wanted; applyStatic(); }

    renderAll(d);
  } catch (err) {
    $('ip').textContent = '—';
    check($('checks'), 'bad', t('fetch_error') + ': ' + err.message);
  }
}

main();
