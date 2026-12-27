'use strict';
const SIGNED_OUT = '로그인이 풀렸어요';
// 로그인이 풀리면 첫 화면으로 가서 연결 버튼을 빨갛게 보여 준다. 적던 노래 정보(drafts)는 남아 있다.
const api = new Proxy({}, { get: (_, name) => async (...a) => {
  try { return await window.go.core.Service[name](...a); } catch (e) {
    if (msg(e).startsWith(SIGNED_OUT) && view !== 'connect' && view !== 'load') {
      setLink(false);
      if (view !== 'home') { $('#layer').innerHTML = ''; home(); toast(msg(e)); }
    }
    throw e;
  }
} });
const $ = (s, r = document) => r.querySelector(s);
const esc = s => String(s ?? '').replace(/[&<>"']/g, c => `&#${c.charCodeAt(0)};`);
const msg = e => typeof e === 'string' ? e : e?.message || String(e);
const wait = ms => new Promise(r => setTimeout(r, ms));

const CHARTS = [['melon_top', '멜론 TOP100'], ['melon_hot', '멜론 HOT100'], ['genie', '지니'], ['bugs', '벅스'], ['flo', '플로'], ['vibe', '바이브']];
const COLORS = [['#ff4f7b', '분홍'], ['#e5303f', '빨강'], ['#ff8a3c', '주황'], ['#ffd63d', '노랑'], ['#8edb4b', '연두'], ['#17b890', '초록'], ['#35c3f0', '하늘'], ['#3d6bff', '파랑'], ['#8b6cf0', '보라'], ['#c9b8ff', '연보라']];
// 봇(index.py)의 HEARTS와 같다. 연두와 연보라는 같은 색 하트가 없어 가장 가까운 것을 쓴다.
const HEARTS = { '#ff4f7b': '🩷', '#e5303f': '❤️', '#ff8a3c': '🧡', '#ffd63d': '💛', '#8edb4b': '💚', '#17b890': '💚', '#35c3f0': '🩵', '#3d6bff': '💙', '#8b6cf0': '💜', '#c9b8ff': '💜' };
const XKEYS = [['x_api_key', 'API 키', '소비자 키, API Key'], ['x_api_secret', 'API 비밀 키', '소비자 키 비밀, API Key Secret'], ['x_access_token', '액세스 토큰', 'Access Token'], ['x_access_secret', '액세스 토큰 비밀 키', 'Access Token Secret']];
const ERRORS = {
  x_401: ['X 키가 맞지 않아요.', '설정에서 X 키 네 개를 다시 넣어 주세요.'],
  x_402: ['X 충전금이 부족해요.', 'X 개발자 콘솔에서 충전하면 다음 시간부터 다시 올라가요.'],
  x_403: ['X가 글쓰기를 막았어요.', '앱 권한을 "읽기와 쓰기"로 바꾸고, 액세스 토큰을 새로 만들어 넣어 주세요.'],
  x_429: ['X가 잠깐 쉬라고 했어요.', '글을 너무 자주 올렸을 때 나와요. 다음 시간에 다시 올려요.'],
  x_duplicate: ['방금 올린 글과 똑같아서 X가 받지 않았어요.', '다음 시간에는 새 글이 올라가요.'],
  x_unknown: ['X에서 답이 오지 않았어요.', '글이 올라갔는지 X에서 확인해 주세요. 두 번 올라가지 않게 다시 올리지 않았어요.'],
  charts_down: ['음원 사이트를 하나도 읽지 못했어요.', '사이트 점검일 수 있어요. 다음 시간에 다시 해 볼게요.'],
};
const errorText = code => ERRORS[code] || ['글을 올리지 못했어요.', `X가 알려 준 번호: ${String(code).replace('x_', '')}`];

const stick = (cls = '') => `<svg class="stick ${cls}" viewBox="0 0 74 128" aria-hidden="true"><rect x="28" y="66" width="18" height="60" rx="7" fill="#fff"/><rect x="28" y="80" width="18" height="6" fill="#1c213633"/><path d="M20 58h34l-5 13H25z" fill="#fff"/><circle class="dome" cx="37" cy="33" r="29" stroke-width="3"/><path class="heart" d="M37 49 23 35c-8-9 5-20 14-9 9-11 22 0 14 9z"/></svg>`;
const inkOn = hex => {
  const [r, g, b] = [1, 3, 5].map(i => parseInt(hex.slice(i, i + 2), 16) / 255).map(v => v <= .04045 ? v / 12.92 : ((v + .055) / 1.055) ** 2.4);
  const l = .2126 * r + .7152 * g + .0722 * b;
  return 1.05 / (l + .05) >= 4 ? '#fff' : '#1c2136';
};

let guard = { status: 'none', reason: '' }, linked = true;
let groups = [], view = 'home', current = '', watching = new Set();

// ---------- 공통 ----------
$('#mini').onclick = () => window.runtime.WindowMinimise();
$('#close').onclick = () => window.runtime.Quit();
let toastTimer;
function toast(t) {
  const el = $('#toast'); el.textContent = t; el.classList.add('show');
  clearTimeout(toastTimer); toastTimer = setTimeout(() => el.classList.remove('show'), 3600);
}
function openURL(u) { window.runtime.BrowserOpenURL(u); }
document.addEventListener('click', e => { const b = e.target.closest('[data-url]'); if (b) openURL(b.dataset.url); });
const urlBtn = (u, t) => `<button type="button" class="btn sm" data-url="${esc(u)}">${t}</button>`;
const header = nav => `<header class="top"><div class="brand" style="--c:#ff4f7b">${stick('lit')}차트응원봉</div><nav>${nav || ''}</nav></header>`;
function screen(name, html) { view = name; $('#app').innerHTML = html; }

function dialog(html) {
  const back = document.activeElement;
  $('#layer').innerHTML = `<div class="veil"><div class="dlg" role="dialog" aria-modal="true" tabindex="-1">${html}</div></div>`;
  const d = $('.dlg'); d.focus();
  const close = () => { $('#layer').innerHTML = ''; document.removeEventListener('keydown', key); back?.isConnected && back.focus(); };
  const key = e => {
    if (e.key === 'Escape') close();
    if (e.key === 'Tab') {
      const f = [...d.querySelectorAll('button:not(:disabled),input')];
      if (!f.length) return e.preventDefault();
      const i = f.indexOf(document.activeElement);
      if (e.shiftKey ? i <= 0 : i === f.length - 1) { e.preventDefault(); f[e.shiftKey ? f.length - 1 : 0].focus(); }
    }
  };
  document.addEventListener('keydown', key);
  d.querySelectorAll('[data-close]').forEach(b => b.onclick = close);
  return { el: d, close };
}
function ask(title, text, yes, { danger, html = '', no = '그만두기' } = {}) {
  return new Promise(done => {
    const { el, close } = dialog(`<h2>${esc(title)}</h2>${html}<p>${esc(text)}</p><div class="row" style="justify-content:flex-end"><button class="btn" id="no">${no}</button><button class="btn ${danger ? 'danger' : 'main'}" id="yes">${esc(yes)}</button></div>`);
    $('#no', el).onclick = () => { close(); done(false); };
    $('#yes', el).onclick = () => { close(); done(true); };
  });
}
async function busy(btn, label, f) {
  const old = btn.innerHTML; btn.disabled = true; btn.textContent = label;
  try { return await f(); } finally { if (btn.isConnected) { btn.disabled = false; btn.innerHTML = old; } }
}
function showErr(form, e) {
  let el = $('.err', form);
  if (!el) { el = document.createElement('p'); el.className = 'err'; el.setAttribute('role', 'alert'); form.querySelector('.row.end').before(el); }
  el.textContent = msg(e); el.scrollIntoView({ block: 'nearest' });
}

// ---------- AWS 연결 ----------
const seen = () => localStorage.getItem('connected') === '1';
async function connected() {
  linked = true;
  localStorage.setItem('connected', '1');
  await refresh(); home(); toast('AWS에 연결했어요');
}
function loginView(error) {
  screen('connect', header(groups.length ? '<button class="btn sm" id="back">돌아가기</button>' : '') + `<main><div class="sheet two tall">
  <section class="login" id="login">
    <div><h1>${seen() ? 'AWS에 다시 로그인해요' : 'AWS에 로그인해요'}</h1><p class="soft" style="margin-top:8px">${seen() ? '켜 둔 봇은 지금도 AWS에서 돌고 있어요. 바꾸거나 켜고 끌 때만 로그인하면 돼요.' : '봇은 내 AWS에서 돌아가요. 그래서 이 창이나 컴퓨터를 꺼도 글이 계속 올라가요.'}</p></div>
    <div class="go">${stick('lit')}<button class="btn main big" id="go">AWS 로그인</button><p class="small">누르면 인터넷 창이 열려요</p></div>
    ${error ? `<p class="err" role="alert">${esc(error)}</p>` : ''}
    <p class="small soft">비밀번호는 AWS 화면에만 적어요. 로그인 정보는 저장하지 않아서, 프로그램을 닫으면 로그인도 풀려요.</p>
  </section>
  <section class="help"><h2>처음이라면 이렇게 해요</h2><ol class="how">
    <li><b>AWS 계정을 만들어요.</b><br>이메일과 카드가 필요해요. 어른과 함께 해요. 이미 있으면 넘어가요.<br>${urlBtn('https://portal.aws.amazon.com/billing/signup', 'AWS 가입하기')}</li>
    <li><b>"AWS 로그인"을 눌러요.</b><br>열린 창에서 "루트 사용자"를 고르고, 가입한 이메일과 비밀번호로 로그인해요.</li>
    <li><b>이 창으로 돌아와요.</b><br>로그인이 끝나면 여기가 저절로 바뀌어요.</li>
  </ol><p class="small soft" style="margin-top:20px">AWS 무료 플랜은 6개월이 지나거나 크레딧을 다 쓰면 계정이 닫혀요. 계속 쓰려면 그 전에 유료 플랜으로 바꿔 주세요.</p>
  <p class="small soft" style="margin-top:14px">로그인이 안 되나요? <button type="button" class="link" id="bykey">AWS 키로 연결하기</button></p></section></div></main>`);
  const back = $('#back'); if (back) back.onclick = home;
  $('#bykey').onclick = () => connectView();
  $('#go').onclick = login;
}
async function login() {
  let url;
  try { url = await api.LoginStart(); } catch (e) { return loginView(msg(e)); }
  const box = $('#login');
  box.innerHTML = `<div><h1>인터넷 창에서 로그인해 주세요</h1><p class="soft" style="margin-top:8px">창이 안 보이면 "창 다시 열기"를 눌러요.</p></div>
    <div class="go busy">${stick('lit')}<div class="row"><button class="btn" id="stop">그만두기</button><button class="btn" id="again">창 다시 열기</button></div></div>`;
  $('#again').onclick = () => openURL(url);
  $('#stop').onclick = () => api.LoginCancel();
  ['#bykey', '#back'].forEach(q => $(q)?.addEventListener('click', () => api.LoginCancel()));
  openURL(url);
  const here = () => view === 'connect' && box.isConnected;
  try {
    const ok = await api.LoginWait();
    if (!ok) { if (here()) loginView(); return; }
    // 브라우저 뒤에 가려진 창을 앞으로 가져온다.
    window.runtime.WindowSetAlwaysOnTop?.(true); setTimeout(() => window.runtime.WindowSetAlwaysOnTop?.(false), 300);
    await connected();
  } catch (e) { if (here()) loginView(msg(e)); }
}
// 로그인이 막혔을 때를 위한 예비 방법
function connectView(error) {
  const IAM = 'https://console.aws.amazon.com/iam/home#';
  screen('connect', header('<button class="btn sm" id="back">로그인으로 연결하기</button>') + `<main><div class="sheet two">
  <section><form class="stack" id="f" autocomplete="off">
    <div><h1>AWS 키로 연결해요</h1><p class="soft" style="margin-top:8px">로그인이 안 될 때 쓰는 방법이에요. 한 번 넣으면 다음부터 저절로 연결돼요.</p></div>
    <label class="f">AWS 액세스 키 ID<input class="in" name="a" spellcheck="false"></label>
    <label class="f">AWS 비밀 액세스 키<small>만들 때 한 번만 보여 줘요</small><input class="in" name="s" type="password" spellcheck="false"></label>
    <p class="small soft">키는 이 컴퓨터에 암호로 잠가 저장하고, AWS에 연결할 때만 써요.</p>
    ${error ? `<p class="err" role="alert">${esc(error)}</p>` : ''}
    <div class="row end"><span></span><button class="btn main">연결하기</button></div>
  </form></section>
  <section class="help"><h2>키가 없다면 이렇게 만들어요</h2><ol class="how">
    <li><b>AWS에 로그인해요.</b><br>계정이 없으면 만들어요. 카드가 필요하니 어른과 함께 해요. <br>${urlBtn('https://console.aws.amazon.com/', 'AWS 열기')}</li>
    <li><b>권한을 만들어요.</b><br>권한을 복사하고, 열린 화면에서 JSON을 눌러 모두 지운 뒤 붙여넣어요. 이름은 chartbong으로 해요.<br><button type="button" class="btn sm" id="copy">권한 복사</button> ${urlBtn(IAM + '/policies/create', '권한 화면 열기')}</li>
    <li><b>사용자를 만들어요.</b><br>이름은 chartbong. "직접 정책 연결"을 고르고 방금 만든 chartbong에 체크해요.<br>${urlBtn(IAM + '/users/create', '사용자 화면 열기')}</li>
    <li><b>액세스 키를 만들어요.</b><br>만든 사용자를 누르고 "보안 자격 증명"에서 "액세스 키 만들기"를 눌러요. 나온 두 개를 왼쪽 칸에 붙여넣어요.<br>${urlBtn(IAM + '/users/details/chartbong?section=security_credentials', '액세스 키 화면 열기')}</li>
  </ol><p class="small soft" style="margin-top:20px">AWS 무료 플랜은 6개월이 지나거나 크레딧을 다 쓰면 계정이 닫혀요. 계속 쓰려면 그 전에 유료 플랜으로 바꿔 주세요.</p></section></div></main>`);
  $('#back').onclick = () => loginView();
  $('#copy').onclick = async () => { await window.runtime.ClipboardSetText(await api.Policy()); toast('권한을 복사했어요'); };
  $('#f').onsubmit = async e => {
    e.preventDefault(); const f = e.target;
    await busy($('.main', f), '확인하는 중', async () => {
      try { await api.Connect(f.a.value, f.s.value); await connected(); } catch (x) { showErr(f, x); }
    });
  };
}

// ---------- 처음 화면 ----------
const clock = d => `${d.getHours() < 12 ? '오전' : '오후'} ${d.getHours() % 12 || 12}시 ${String(d.getMinutes()).padStart(2, '0')}분`;
function nextTime(minute) { const d = new Date(); if (d.getMinutes() >= minute) d.setHours(d.getHours() + 1); d.setMinutes(minute, 0, 0); return clock(d); }
function lastTime(iso) {
  const d = new Date(iso), days = Math.round((new Date().setHours(0, 0, 0, 0) - new Date(d).setHours(0, 0, 0, 0)) / 864e5);
  return (days === 0 ? '오늘 ' : days === 1 ? '어제 ' : `${d.getMonth() + 1}월 ${d.getDate()}일 `) + clock(d);
}
// ---------- X 글 모양 예시 ----------
// 봇(index.py)의 build_text와 같은 모양으로 만든다.
const SAMPLE = { melon_top: [3, '(🔺2)'], melon_hot: [1, '(=)'], genie: [5, '(🔺1)'], bugs: [2, '(🔽1)'], flo: [4, '(🔺3)'], vibe: [6, '(=)'] };
const kstHour = () => new Date(Date.now() + 9 * 36e5).toISOString().slice(0, 13);
// 읽어 둔 순위 r이 지금 적힌 노래의 것인지. song이 없는 것은 예전 봇이 남긴 기록이다.
const fits = (r, c) => !!r?.ranks && Object.keys(r.ranks).length > 0 && (r.song
  ? r.song.join('\n') === [c.title.trim(), (c.artist || '').trim(), c.video_url.trim()].join('\n')
  : (r.text || '').split('\n')[0].includes(` ${c.title.trim()} `));
const fresh = r => !!r?.song && r.time.slice(0, 13) === kstHour();
const countOf = r => r.count ?? (r.text || '').match(/🎞️ (\d+)회/)?.[1];
const complete = (r, g) => CHARTS.every(([k]) => k in r.ranks) && (!g.config.video_url || !g.config.has_youtube || countOf(r) != null);
function compose(c, r, hasKey) {
  const real = fits(r, c), head = c.title.trim() || '노래 제목', at = real ? r.time : kstHour();
  const out = [`${HEARTS[c.color] || '❤️'} ${head} ${at.slice(0, 10)} ${at.slice(11, 13)}:00`, ''];
  for (const [k, n] of CHARTS) {
    const [rank, d] = real ? [r.ranks[k] ?? '확인 안 됨', r.changes?.[k] || ''] : SAMPLE[k];
    out.push(`${n.replace(' ', '')} ${rank} ${d}`.trim());
  }
  const seen = real ? countOf(r) : 12345678;
  if (c.video_url.trim() && hasKey && seen != null) out.push(`🎞️ ${seen}회`);
  if (c.hashtag.trim()) out.push('', c.hashtag.trim());
  return { text: out.join('\n'), real };
}
const icon = d => `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="${d}"/></svg>`;
const ICONS = icon('M4 11a7 7 0 0 1 7-7h2a7 7 0 0 1 0 14v3c-5-2-9-5-9-10z') + icon('M4 9l3.5-4L11 9M7.5 5v11a2 2 0 0 0 2 2H13M20 15l-3.5 4L13 15M16.500 19V8a2 2 0 0 0-2-2H11') + icon('M12 20C5 15 3 12 3 8.500A4.500 4.500 0 0 1 12 7a4.500 4.500 0 0 1 9 1.500c0 3.500-2 6.500-9 11.500z') + icon('M12 15V4M8 8l4-4 4 4M5 14v5h14v-5');
const paint = t => esc(t).replace(/❤(?!\uFE0F)/g, '❤\uFE0F').replace(/(^|\s)(#[^\s#]+)/g, '$1<span class="tag">$2</span>');
function tweet(c, text) {
  return `<div class="tweet" style="--c:${esc(c.color)};--on:${inkOn(c.color)}"><div class="ava" aria-hidden="true">${stick('lit')}</div><div class="tw"><p class="by"><b>${esc(c.name.trim() || '우리 그룹')} 차트봇</b> <span>@내계정 · 지금</span></p><p class="tx">${paint(text)}</p><div class="ic">${ICONS}</div></div></div>`;
}
function hourName(iso) {
  const h = Number(iso.slice(11, 13)), days = Math.round((Date.parse(kstHour().slice(0, 10)) - Date.parse(iso.slice(0, 10))) / 864e5);
  const day = days === 0 ? '' : days === 1 ? '어제 ' : `${Number(iso.slice(5, 7))}월 ${Number(iso.slice(8, 10))}일 `;
  return `${new Date().getTimezoneOffset() === -540 ? '' : '한국 시각 '}${day}${h < 12 ? '오전' : '오후'} ${h % 12 || 12}시`;
}
function example(c, r, hasKey) {
  const { text, real } = compose(c, r, hasKey);
  return `<p class="cap">${real ? `<b class="chip real">실제 순위</b>${hourName(r.time)} 순위예요` : '<b class="chip">예시</b>진짜 순위가 아니에요. 이런 모양으로 올라가요'}</p>${tweet(c, text)}${weight(text) > 280 ? '<p class="err" style="margin-top:10px">글이 너무 길어요. 해시태그를 줄여 주세요.</p>' : ''}`;
}

// ---------- 실제 순위: 한 번 불러오면 저장해 두고, 같은 시간에는 다시 불러오지 않는다 ----------
const loading = new Set();
const saved = id => { try { return JSON.parse(localStorage.getItem('ranks:' + id)); } catch { return null; } };
function ranksOf(g) {
  const c = draftOf(g);
  return [saved(g.id), g.last].filter(r => fits(r, c)).sort((a, b) => Date.parse(b.time) - Date.parse(a.time))[0] || null;
}
function panel(g) {
  const c = draftOf(g), r = ranksOf(g), busy = loading.has(g.id);
  const other = r && Object.entries(r.notes || {}).find(([, v]) => v.includes('가수'));
  const note = !r ? '' : other ? `${CHARTS.find(x => x[0] === other[0])?.[1]}: ${other[1]}` : complete(r, g) || !fresh(r) ? '' : '못 읽은 곳이 있어요. 한 번 더 불러올 수 있어요.';
  return `<div class="shot ${busy ? 'busy' : ''}">${example(c, r, c.has_youtube)}${busy ? `<div class="cover" role="status" style="--c:${esc(c.color)}">${stick('lit')}<b>실제 순위를 불러오는 중이에요</b><span class="small">30초쯤 걸릴 수 있어요</span></div>` : ''}</div>
    ${note ? `<p class="small soft why">${esc(note)}</p>` : ''}
    <div class="acts end"><button type="button" class="btn sm" data-act="post" ${busy || g.stopped ? 'disabled' : ''}>지금 X에 올리기</button><button type="button" class="btn main sm" data-act="load" ${busy || g.stopped ? 'disabled' : ''}>실제 순위 불러오기</button></div>`;
}
function repaint(g) { const el = view === 'home' && $(`[data-id="${g.id}"] .show`); if (el) el.innerHTML = panel(groups.find(x => x.id === g.id) || g); }
const notYet = g => dirty(g) ? '바꾼 내용을 먼저 저장해 주세요' : g.needsUpdate ? '먼저 "새 버전으로 바꾸기"를 눌러 주세요' : '';
async function load(g, _, again) {
  if (loading.has(g.id)) return null;
  if (notYet(g)) { toast(notYet(g)); return null; }
  const old = ranksOf(g);
  if (!again && fresh(old) && complete(old, g)) { toast('이번 시간 순위가 이미 나와 있어요. 정각이 지나면 새로 불러올 수 있어요'); return old; }
  loading.add(g.id); repaint(g);
  try {
    const r = await api.Preview(g.id);
    if (!Object.keys(r.ranks || {}).length) throw ERRORS.charts_down.join(' ');
    localStorage.setItem('ranks:' + g.id, JSON.stringify(r));
    return r;
  } catch (e) { toast(msg(e)); return null; } finally { loading.delete(g.id); repaint(g); }
}
// 보이는 글을 그대로 올린다. 예시나 지난 순위가 보이면 먼저 불러와 올라갈 글을 보여 준다.
async function post(g, _, again) {
  if (notYet(g)) return toast(notYet(g));
  let r = ranksOf(g), html = '';
  if (again || !fresh(r)) {
    if (!(r = await load(g, _, again))) return;
    if (view !== 'home' || current !== g.id || $('#layer').innerHTML) return toast('실제 순위를 불러왔어요');
    html = tweet(g.config, compose(g.config, r, g.config.has_youtube).text);
  }
  const { text } = compose(g.config, r, g.config.has_youtube);
  if (weight(text) > 280) return toast('글이 너무 길어요. 해시태그를 줄여 주세요');
  if (!await ask('지금 X에 올릴까요?', '누구나 볼 수 있는 진짜 글이 올라가요. X 충전금에서 약 0.015달러가 나가요.', '올리기', { html, no: '취소' })) return;
  toast('X에 올리는 중이에요');
  try {
    const p = await api.Post(g.id, { ...r, text });
    if (p.error === 'old') { toast('시간이 바뀌어서 순위를 새로 불러올게요'); return post(g, _, true); }
    toast(p.ok ? 'X에 올렸어요' : errorText(p.error).join(' '));
  } catch (e) { toast(msg(e)); }
  reload();
}

// ---------- 그룹 카드: 노래 제목, 유튜브 주소, 해시태그를 바로 고친다 ----------
const drafts = {}, MAIN = ['title', 'video_url', 'hashtag'];
const draftOf = g => ({ ...g.config, ...drafts[g.id] });
const dirty = g => !!drafts[g.id] && MAIN.some(k => drafts[g.id][k].trim() !== (g.config[k] || ''));
const keyNote = (g, d) => d.video_url.trim() && !g.config.has_youtube ? `유튜브 키가 없어서 조회수가 빠져요.<button type="button" class="link" data-act="edit">유튜브 키 넣기</button>` : '';
function card(g) {
  const ready = g.status === 'ready', on = g.on && ready && !g.stopped, l = g.last;
  const c = { title: '', video_url: '', hashtag: '', name: '그룹', color: '#8b6cf0', ...g.config }, d = { ...c, ...drafts[g.id] };
  const color = c.color || '#8b6cf0', bad = l && !l.ok ? errorText(l.error) : null;
  let body;
  if (g.status === 'undeleted') body = `<div class="fields"><div class="note bad"><b>AWS에서 다 지우지 못했어요.</b><br>남은 것이 있으니 한 번 더 지워 주세요.<button class="link" data-act="del">다시 지우기</button></div></div>`;
  else if (!ready) body = `<div class="fields">${g.status === 'broken' ? `<div class="note bad">설치가 끝나지 않았어요. 지우고 다시 만들어 주세요.<button class="link" data-act="del">이 그룹 지우기</button></div>` : `<div class="note">${g.status === 'deleting' ? '지우는 중이에요.' : 'AWS에서 준비하는 중이에요. 1~2분 걸려요.'}</div>`}</div>`;
  else body = `<form class="fields" autocomplete="off">
      ${g.stopped ? '<div class="note bad"><b>요금 제한으로 봇이 멈췄어요.</b><br>AWS 람다에서 돈이 나가기 시작해서 AWS가 멈췄어요.</div>' : bad ? `<div class="note bad"><b>${esc(bad[0])}</b><br>${esc(bad[1])}</div>` : ''}
      ${g.needsUpdate ? `<div class="note">봇의 새 버전이 있어요.<button type="button" class="link" data-act="update">새 버전으로 바꾸기</button></div>` : ''}
      <label class="f">노래 제목<input class="in" name="title" maxlength="80" value="${esc(d.title)}"></label>
      <label class="f">유튜브 링크<input class="in" name="video_url" spellcheck="false" value="${esc(d.video_url)}" placeholder="https://youtu.be/..."></label>
      <p class="small soft keynote">${keyNote(g, d)}</p>
      <label class="f">해시태그<input class="in" name="hashtag" maxlength="100" value="${esc(d.hashtag)}" placeholder="#그룹이름 #노래제목"></label>
      <div class="acts"><button class="btn main sm" data-save ${dirty(g) ? '' : 'disabled'}>저장</button><button type="button" class="btn sm" data-act="edit">키와 설정</button><button type="button" class="btn sm danger" data-act="del">그룹 지우기</button></div>
    </form><div class="show">${panel(g)}</div>`;
  return `<article class="card ${on ? 'on' : ''}" style="--c:${esc(color)};--on:${inkOn(color)}" data-id="${g.id}">
    <button class="stage" role="switch" aria-checked="${on}" aria-label="${esc(c.name)} 봇" data-act="toggle" ${ready && !g.stopped ? '' : 'disabled'}>
      <span class="who"><span class="name">${esc(c.name)}</span>
      <span><span class="switch"><i></i>${on ? '켜짐' : '꺼짐'}</span><span class="when">${g.stopped ? '요금 제한으로 멈춤' : ready ? (on ? `다음 글 ${nextTime(c.minute)}` : '눌러서 켜기') : ''}${l ? `<br>${l.ok ? '마지막 글' : '마지막 시도'} ${lastTime(l.time)}` : ''}</span></span></span>${stick()}</button>${body}</article>`;
}
async function saveMain(g) {
  const cfg = draftOf(g);
  await api.Save(g.id, cfg, readKeys(document.createElement('form')));
  MAIN.forEach(k => g.config[k] = cfg[k].trim()); delete drafts[g.id];
}
function home() {
  const n = groups.filter(g => g.on && g.status === 'ready' && !g.stopped).length;
  const cur = groups.find(g => g.id === current) || groups[0];
  current = cur?.id || '';
  const pages = Math.ceil(groups.length / 4), page = Math.floor(groups.indexOf(cur) / 4);
  const turn = (d, t, n) => `<button class="tab turn" data-turn="${d}" aria-label="${n}" ${page + d < 0 || page + d >= pages ? 'disabled' : ''}>${t}</button>`;
  const tab = g => `<button class="tab ${g.on && g.status === 'ready' && !g.stopped ? 'lit' : ''}" style="--c:${esc(g.config.color || '#8b6cf0')}" data-tab="${g.id}" aria-pressed="${g === cur}">${stick()}<span>${esc(g.config.name || '그룹')}</span>${dirty(g) ? '<i title="저장 안 한 내용이 있어요"></i>' : ''}</button>`;
  screen('home', header('<button class="btn sm link-state" id="aws"></button>') + `<main>
    <div class="lead"><h1>${!groups.length ? '첫 응원봉을 켜 볼까요?' : n ? `응원봉 ${n}개가 켜져 있어요` : '응원봉이 모두 꺼져 있어요'}</h1><p class="soft">${guard.status === 'failed' ? '요금 제한을 걸지 못했어요. 오른쪽 위 "연결됨"을 눌러 확인해 주세요.' : groups.length ? '이 창을 닫아도 글은 계속 올라가요.' : '그룹을 추가하면 한 시간마다 음원 순위를 X에 올려 줘요.'}</p></div>
    ${cur ? `<div class="tabs">${pages > 1 ? turn(-1, '‹', '앞 그룹') : ''}${groups.slice(page * 4, page * 4 + 4).map(tab).join('')}${pages > 1 ? turn(1, '›', '다음 그룹') : ''}<button class="tab plus" id="add">+ 그룹 추가</button></div>` : ''}
    <div class="cards">${cur ? card(cur) : `<button class="add" id="add" style="width:100%;min-height:300px">${stick()}그룹 추가</button>`}</div></main>`);
  document.querySelectorAll('[data-turn]').forEach(b => b.onclick = () => { current = groups[(page + Number(b.dataset.turn)) * 4].id; home(); });
  document.querySelectorAll('[data-tab]').forEach(b => b.onclick = () => { current = b.dataset.tab; home(); $(`[data-tab="${current}"]`).focus(); });
  setLink(linked);
  $('#aws').onclick = () => linked ? awsDialog() : loginView();
  $('#add').onclick = () => wizard();
  $('.cards').onclick = e => {
    const b = e.target.closest('[data-act]'); if (!b) return;
    const g = groups.find(x => x.id === b.closest('.card').dataset.id);
    ({ toggle, load, post, edit: settings, update, del })[b.dataset.act](g, b);
  };
  const find = e => groups.find(x => x.id === e.target.closest('.card').dataset.id);
  $('.cards').oninput = e => {
    const g = find(e), f = e.target.form, d = drafts[g.id] = Object.fromEntries(MAIN.map(k => [k, f.elements[k].value]));
    $('.keynote', f).innerHTML = keyNote(g, d);
    $('[data-save]', f).disabled = !dirty(g);
    f.nextElementSibling.innerHTML = panel(g);
  };
  $('.cards').onsubmit = async e => {
    e.preventDefault(); const g = find(e); if (!dirty(g)) return;
    await busy($('[data-save]', e.target), '저장 중', async () => {
      try { await saveMain(g); home(); toast('저장했어요. 다음 글부터 바뀌어요'); } catch (x) { toast(msg(x)); }
    });
  };
  groups.filter(g => g.status === 'working' || g.status === 'deleting').forEach(g => watch(g.id));
}
async function refresh() { groups = await api.Groups() || []; guard = await api.Guard(); }
function setLink(on) {
  linked = on;
  const b = view === 'home' && $('#aws'); if (!b) return;
  b.classList.toggle('off', !on); b.innerHTML = `<i></i>${on ? '연결됨' : '연결 끊어짐'}`; b.title = on ? 'AWS에 연결되어 있어요' : '눌러서 AWS에 다시 로그인해요';
}
async function pulse() {
  if (view !== 'home' || document.hidden) return;
  try { await api.Alive(); } catch { return setLink(false); }
  setLink(true);
  if (!$('#layer').innerHTML) reload();
}
async function reload() { try { await refresh(); } catch (e) { toast(msg(e)); return; } if (view === 'home' && !$('#layer').innerHTML && !document.activeElement?.closest('.fields')) home(); }

async function watch(id) {
  if (watching.has(id)) return; watching.add(id);
  const g = groups.find(x => x.id === id), name = g?.config.name || '그룹', leaving = g?.status === 'deleting';
  let p;
  try {
    for (;;) {
      await wait(4000);
      p = await api.Progress(id).catch(() => null);
      if (p && p.status !== 'working' && p.status !== 'deleting') break;
    }
  } finally { watching.delete(id); }
  if (leaving && p.status === 'gone') { localStorage.removeItem('ranks:' + id); delete drafts[id]; toast(`${name} 봇을 AWS에서 모두 지웠어요`); }
  if (leaving && p.status === 'undeleted') toast('AWS에서 다 지우지 못했어요. "다시 지우기"를 눌러 주세요');
  reload();
}

async function toggle(g) {
  const on = !g.on;
  if (on && dirty(g)) { try { await saveMain(g); } catch (e) { return toast(msg(e)); } }
  g.on = on; home();
  document.querySelector(`[data-id="${g.id}"] .stage`)?.focus();
  try { await api.Toggle(g.id, on); toast(on ? `${g.config.name} 응원봉을 켰어요. ${nextTime(g.config.minute)}에 올라가요` : `${g.config.name} 응원봉을 껐어요`); }
  catch (e) { g.on = !on; home(); toast(msg(e)); }
}

// X는 한글과 이모지를 두 글자로 센다.
const weight = t => [...t.replace(/\p{Extended_Pictographic}\uFE0F?/gu, '가')].reduce((n, ch) => { const c = ch.codePointAt(0); return n + (c <= 4351 || (c >= 8192 && c <= 8205) || (c >= 8208 && c <= 8223) || (c >= 8242 && c <= 8247) ? 1 : 2); }, 0);

async function update(g, b) {
  await busy(b, '바꾸는 중', async () => { try { await api.Update(g.id); g.status = 'working'; home(); } catch (e) { toast(msg(e)); } });
}
async function del(g) {
  if (!await ask(`${g.config.name || '이 그룹'}을 지울까요?`, 'AWS에 만든 봇, 예약, 설정, X 키가 지워져요. 이미 X에 올린 글은 그대로 있어요.', '지우기', { danger: true })) return;
  try { await api.Delete(g.id); g.status = 'deleting'; g.on = false; home(); } catch (e) { toast(msg(e)); }
}
const GUARD = {
  none: '첫 그룹을 만들면 저절로 걸려요.',
  making: '지금 거는 중이에요. 1~2분 걸려요.',
  on: '걸려 있어요. 이 프로그램이 만든 람다에서 돈이 나가기 시작하면 봇이 저절로 멈춰요.',
  failed: '걸지 못했어요. 프로그램을 다시 열면 한 번 더 걸어 봐요.',
  stopped: '람다에서 돈이 나가기 시작해서 봇이 멈춰 있어요.',
};
const COUNTING = { wait: ' 처음 이틀쯤은 AWS가 요금을 셀 준비를 해요.', no: ' 그런데 이 AWS 계정에서는 봇 요금만 따로 셀 수 없어서 멈추지 못해요.' };
function awsDialog() {
  const { el, close } = dialog(`<h2>AWS 연결</h2><p>AWS에 연결되어 있어요. 연결을 끊어도 켜 둔 봇은 AWS에서 계속 글을 올려요.</p><div class="note ${guard.status === 'failed' || guard.status === 'stopped' ? 'bad' : ''}"><b>요금 제한</b><br>${GUARD[guard.status]}${guard.status === 'on' ? COUNTING[guard.counting] || '' : ''}${guard.reason ? `<br><span class="small can-select">${esc(guard.reason.slice(0, 300))}</span>` : ''}</div><div class="row" style="justify-content:flex-end;flex-wrap:wrap"><button class="btn danger" id="off">연결 끊기</button><button class="btn" id="re">다시 로그인</button><button class="btn main" data-close>닫기</button></div>`);
  $('#off', el).onclick = async () => { close(); try { await api.Disconnect(); groups = []; loginView(); } catch (e) { toast(msg(e)); } };
  $('#re', el).onclick = () => { close(); loginView(); };
}

// ---------- 입력 칸 ----------
const groupFields = c => `<label class="f">그룹 이름<small>이 창에서만 보여요</small><input class="in" name="name" maxlength="30" value="${esc(c.name)}" placeholder="예: 우리 그룹"></label>
  <fieldset><legend>응원 색</legend><div class="pal">${COLORS.map(([h, n]) => `<label style="--c:${h}" title="${n}"><input type="radio" name="color" value="${h}" aria-label="${n}" ${h === c.color ? 'checked' : ''}></label>`).join('')}</div></fieldset>`;
const artistField = c => `<label class="f">가수 이름 (안 적어도 돼요)<small>제목이 같은 다른 노래와 헷갈리지 않게 해 줘요. 여러 개면 쉼표로 나눠요</small><input class="in" name="artist" maxlength="80" value="${esc(c.artist)}" placeholder="예: 한글 이름, English Name"></label>`;
const songFields = c => `<label class="f">노래 제목<small>음원 사이트에 나온 그대로 적어요</small><input class="in" name="title" maxlength="80" value="${esc(c.title)}"></label>
  <label class="f">유튜브 링크 (안 적어도 돼요)<small>조회수도 같이 올려요. 유튜브 키가 필요해요</small><input class="in" name="video_url" value="${esc(c.video_url)}" spellcheck="false" placeholder="https://youtu.be/..."></label>
  <label class="f">해시태그 (안 적어도 돼요)<input class="in" name="hashtag" maxlength="100" value="${esc(c.hashtag)}" placeholder="#그룹이름 #노래제목"></label>`;
const minuteField = c => `<label class="f">매시 몇 분에 올릴까요?<small>음원 사이트가 정각에 바뀌니 2분을 추천해요</small><input class="in" name="minute" type="number" min="0" max="59" value="${c.minute}"></label>`;
const keyFields = saved => [XKEYS.slice(0, 2), XKEYS.slice(2)].map(two => `<div class="pair">${two.map(([k, n, h]) => `<label class="f">${n}<small>${h}</small><input class="in" name="${k}" type="password" autocomplete="off" spellcheck="false" ${saved ? 'placeholder="저장되어 있어요"' : ''}></label>`).join('')}</div>`).join('');
const ytField = saved => `<label class="f">유튜브 API 키<small>조회수를 올릴 때만 필요해요</small><input class="in" name="youtube_key" type="password" autocomplete="off" spellcheck="false" ${saved ? 'placeholder="바꿀 때만 적어요"' : ''}></label>`;
const YT_HELP = `<li><b>유튜브 키는 구글에서 받아요.</b><br>YouTube Data API v3를 "사용"으로 켜고, "사용자 인증 정보"에서 API 키를 만들어요. 무료예요.<br>${urlBtn('https://console.cloud.google.com/apis/library/youtube.googleapis.com', '구글 화면 열기')}</li>`;
function readConfig(form, c) {
  const d = new FormData(form), out = { ...c };
  for (const k of ['name', 'color', 'title', 'artist', 'video_url', 'hashtag']) if (form.elements[k]) out[k] = d.get(k) ?? '';
  if (form.elements.minute) out.minute = Math.trunc(Number(d.get('minute')));
  return out;
}
function readKeys(form) {
  const d = new FormData(form), out = { copyFrom: d.get('copyFrom') || '' };
  for (const k of [...XKEYS.map(x => x[0]), 'youtube_key']) out[k] = (d.get(k) || '').trim();
  return out;
}

// ---------- 그룹 추가 ----------
function wizard(step = 0, c = { name: '', color: COLORS[groups.length % COLORS.length][0], title: '', artist: '', video_url: '', hashtag: '', minute: 2 }) {
  const others = groups.filter(g => g.status === 'ready');
  const bar = `<ol class="steps">${['그룹', '노래', 'X 키'].map((n, i) => `<li class="${i === step ? 'now' : i < step ? 'ok' : ''}" ${i === step ? 'aria-current="step"' : ''}><b>${i + 1}</b>${n}</li>`).join('')}</ol>`;
  const left = [
    `<h1>어떤 그룹을 응원해요?</h1>${groupFields(c)}`,
    `<h1>어떤 노래의 순위를 올릴까요?</h1>${songFields(c)}`,
    `<h1>글을 올릴 X 계정의 키를 넣어요</h1>
     ${others.length ? `<label class="f">어느 X 계정에 올려요?<select class="in" name="copyFrom"><option value="">새 X 계정 (키를 넣을게요)</option>${others.map(g => `<option value="${g.id}">${esc(g.config.name)}와 같은 계정</option>`).join('')}</select></label>` : ''}
     <div class="stack" id="xk">${keyFields()}</div>${c.video_url ? ytField() : ''}`][step];
  const right = [
    `<div class="center busy" style="--c:${c.color}">${stick('lit')}<p class="soft">그룹마다 봇이 따로 만들어져요.<br>하나를 꺼도 다른 그룹은 계속 올라가요.</p></div>`,
    `<div class="stack"><div class="show">${example(c, null, true)}</div><p class="soft">순위와 🔺🔽는 봇이 한 시간마다 알아서 채워요.</p></div>`,
    `<h2>X 키는 이렇게 받아요</h2><ol class="how">
      <li><b>글을 올릴 계정으로 로그인해요.</b><br>X 개발자 콘솔에서 앱을 하나 만들어요.<br>${urlBtn('https://console.x.com', 'X 개발자 콘솔 열기')}</li>
      <li><b>앱 권한을 "읽기와 쓰기"로 바꿔요.</b><br>영어로는 Read and write예요. 토큰을 만들기 전에 먼저 바꿔요.</li>
      <li><b>키 네 개를 만들어 붙여넣어요.</b><br>API 키와 비밀 키, 액세스 토큰과 비밀 키예요.</li>
      <li><b>X에 돈을 충전해요.</b><br>글 하나에 약 0.015달러예요. 한 시간마다 올리면 그룹 하나에 한 달 약 10.8달러가 들어요.</li>
      ${c.video_url ? YT_HELP : ''}</ol>`][step];
  screen('wizard', header('<button class="btn sm" id="quit">그만두기</button>') + `<main>${bar}<form id="f" class="sheet two" autocomplete="off"><section class="stack">${left}
    <div class="row end">${step ? '<button type="button" class="btn" id="prev">이전</button>' : '<span></span>'}<button class="btn main">${step < 2 ? '다음' : '봇 만들기'}</button></div></section><section class="help">${right}</section></form></main>`);
  const f = $('#f');
  $('#quit').onclick = home;
  if (step) $('#prev').onclick = () => wizard(step - 1, readConfig(f, c));
  f.querySelectorAll('[name=color]').forEach(r => r.onchange = () => $('.help .center').style.setProperty('--c', r.value));
  if (f.elements.copyFrom) f.elements.copyFrom.onchange = e => { $('#xk').style.display = e.target.value ? 'none' : ''; };
  if (step === 1) f.oninput = () => { $('.show', f).innerHTML = example(readConfig(f, c), null, true); };
  $('.in', f)?.focus();
  f.onsubmit = async e => {
    e.preventDefault(); c = readConfig(f, c);
    if (step === 0) return c.name.trim() ? wizard(1, c) : showErr(f, '그룹 이름을 적어 주세요.');
    if (step === 1) return !c.title.trim() ? showErr(f, '노래 제목을 적어 주세요.') : wizard(2, c);
    await busy($('.main', f), '보내는 중', async () => {
      const keys = readKeys(f);
      if (keys.copyFrom) XKEYS.forEach(([k]) => keys[k] = '');
      try { installing(await api.Create(c, keys), c); } catch (x) { showErr(f, x); }
    });
  };
}
async function installing(id, c) {
  screen('install', header('') + `<main><div class="sheet center busy" style="--c:${c.color}">${stick('lit')}<h1>${esc(c.name)} 봇을 만들고 있어요</h1><p class="soft">1~2분 걸려요. 창을 닫아도 AWS에서 계속 만들어요.</p><div class="bar" role="progressbar" aria-label="진행 정도" style="width:min(360px,100%)"><i style="width:4%"></i></div></div></main>`);
  let reason = '', p;
  for (;;) {
    await wait(2500);
    if (view !== 'install') return;
    try { p = await api.Progress(id); } catch { continue; }
    reason = p.reason || reason;
    const i = $('.bar i'); if (i) i.style.width = Math.max(4, p.done / p.total * 100) + '%';
    if (p.status !== 'working' && p.status !== 'deleting') break;
  }
  await refresh().catch(() => {});
  if (view !== 'install') return;
  current = id;
  const g = groups.find(x => x.id === id);
  if (p.status !== 'ready' || !g) {
    $('main').innerHTML = `<div class="sheet center"><h1>봇을 만들지 못했어요</h1><p>만들던 것은 AWS에서 지웠어요. 권한을 다시 확인하고 한 번 더 해 주세요.</p>${reason ? `<p class="note small can-select">${esc(reason)}</p>` : ''}<button class="btn main" id="h">처음 화면으로</button></div>`;
    $('#h').onclick = home; return;
  }
  $('main').innerHTML = `<div class="sheet center" style="--c:${c.color}">${stick('lit')}<h1>${esc(c.name)} 봇이 준비됐어요</h1><p class="soft">아직 꺼져 있어요. 실제 순위로 글을 확인하고 나서 켜 주세요.</p><div class="row"><button class="btn" id="p">실제 순위 불러오기</button><button class="btn main" id="h">처음 화면으로</button></div></div>`;
  $('#h').onclick = home; $('#p').onclick = () => { home(); load(g); };
}

// ---------- 설정 ----------
function settings(g) {
  const c = g.config, f$ = g.id;
  screen('settings', header('<button class="btn sm" id="quit">돌아가기</button>') + `<main><form id="f" class="sheet two" autocomplete="off">
    <section class="stack"><div><h1>X와 유튜브 키</h1><p class="soft" style="margin-top:6px">바꿀 칸만 적으면 돼요. 빈 칸은 지금 키를 그대로 써요.</p></div>${keyFields(true)}${ytField(c.has_youtube)}</section>
    <section class="help stack"><h2>${esc(c.name)} 설정</h2>${groupFields(c)}${artistField(c)}${minuteField(c)}
    <div class="row end"><span></span><button class="btn main">저장하기</button></div></section></form></main>`);
  $('#quit').onclick = home;
  $('#f').onsubmit = async e => {
    e.preventDefault(); const f = e.target;
    await busy($('.main', f), '저장하는 중', async () => {
      try { await api.Save(f$, readConfig(f, c), readKeys(f)); await refresh(); home(); toast('저장했어요. 다음 글부터 바뀌어요'); } catch (x) { showErr(f, x); }
    });
  };
}

// ---------- 시작 ----------
// 화면 비율은 늘 1120:780. 노트북 화면이 작으면 창과 내용을 같은 비율로 줄인다.
const W = 1120, H = 780;
const fit = () => { document.body.style.zoom = Math.min(1, innerWidth / W, innerHeight / H); };
addEventListener('resize', fit); fit();
const small = Math.min(1, window.screen.availWidth / W, window.screen.availHeight / H);
if (small < 1) { window.runtime.WindowSetSize?.(Math.floor(W * small), Math.floor(H * small)); window.runtime.WindowCenter?.(); }
(async () => {
  screen('load', header('') + `<main><div class="center busy" style="--c:#ff4f7b">${stick('lit')}<p class="soft">불러오는 중</p></div></main>`);
  try { if (!await api.Restore()) return loginView(); } catch (e) { return loginView(msg(e)); }
  try { await refresh(); home(); } catch (e) { loginView(msg(e)); }
})();
setInterval(pulse, 60000);
