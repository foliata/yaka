// The first screen: real cards, written at build time, that answer before the program
// has arrived. It keeps no logic of its own beyond turning cards. Grades are noted
// and go through the app once it runs (internal/reader/first.go).
const yakaFirst = (() => {
  const B = {{.Books}}, V = {{.Version}}, ICON = {{.Icons}};
  const box = document.getElementById('first'), loading = document.getElementById('loading');
  const read = k => { try { return JSON.parse(localStorage.getItem(k)); } catch { return null; } };
  // Each account on this device has its own record (internal/reader/profiles.go). Before the
  // app has set accounts up, the one record there was goes to the first of them.
  const accounts = () => read('yaka-profiles-v1');
  const own = name => `yaka-profile-${accounts()?.activeId || 'default'}-${name}`;
  const history = () => read(own('study-v2')) || (accounts() ? null : read('yaka-study-v2'));
  const KEY = own('early-v1');
  const state = history(), prefs = state?.prefs || {};
  const early = Object.assign({path: '', index: 0, shown: false, sheet: '', grades: []}, read(KEY));
  const old = !state && ['yaka-', 'ru-zh-'].some(p => { try { return Object.keys(localStorage).some(k => k.startsWith(p) && !/version|early|migrated/.test(k)); } catch { return false; } });
  const progress = {...state?.progress};
  const covers = {3: 'moscow', 2: 'neva', 1: 'birches'}, names = {words: '单词', phrases: '词组', translation: '翻译', grammar: '语法'};
  let lesson, closed = false, asked = false, undone;
  const note = () => { try { localStorage.setItem(KEY, JSON.stringify(early)); } catch {} };
  const esc = s => s.replace(/[&<>"]/g, c => `&#${c.charCodeAt(0)};`);
  const file = path => 'first/{{.Rev}}/' + path.slice(6).replaceAll('/', '-') + '.json';
  // Offline, only a lesson kept earlier can be shown.
  const load = async url => navigator.onLine || !window.caches || await caches.match(url) ? fetch(url) : Promise.reject('offline');
  const get = path => load(file(path)).then(r => r.ok ? r.json() : Promise.reject(r.status));
  const bar = (left, title, tabs = '') => `<div class="bar">${left}${title}${tabs}<button class="sq dots" data-sheet="更多" aria-label="更多"><b></b></button></div>`;
  const show = (cls, body) => { box.className = cls; box.innerHTML = body; box.hidden = false; loading.hidden = true; };
  // Anything the learner set up differently is left to the app, which knows how.
  const plain = !old && !prefs.mode && !prefs.trans && !prefs.scope && !prefs.shuffle && !prefs.tap;
  const known = path => /^\/book\/[123]\/(words|phrases|translation|grammar)\/\d+$/.test(path) && plain &&
    !(path.includes('/phrases/') && (state?.decks?.length || Object.keys(state?.deleted || {}).length));

  function home() {
    const last = state?.last?.Path;
    const shelf = `<div class="shelf">${[3, 2, 1].map(i => `<button data-go="/book/${i}"><img src="icons/scenes/${covers[i]}.webp" alt="">大学俄语 ${i}</button>`).join('')}</div>`;
    const top = bar('<span class="sq" style="display:grid;place-items:center"><img src="icons/logo.webp" width="32" height="32" alt=""></span>', '<span class="title" style="text-align:center">Yaka</span>');
    const news = state && state.seenVersion !== V ? `<div class="news"><button data-go="/changelog" style="flex:1;justify-content:start">已更新至 v${V}，看看改了什么</button></div>` : '';
    if (!last) return show('', top + `<div class="page">${news}<h1>选一册</h1>${shelf}</div>`), true;
    if (!known(last)) return false;
    const [, , b, m] = last.split('/');
    return get(last).then(l => !closed && show('', top + `<div class="page">${news}<img class="hero" src="icons/scenes/${covers[b]}.webp" alt=""><div class="again"><h2>${esc(l.t)}</h2><p class="mute" style="font-size:14px">大学俄语 ${b} · ${names[m]}</p><button class="main" data-go="${last}">继续学习</button></div><p class="mute" style="margin-bottom:16px;font-size:14px">换一册</p>${shelf}</div>`));
  }
  function book(id) {
    show('', bar(back, `<button class="title" data-sheet="切换课本"><span>大学俄语 ${id}</span>${ICON.down}</button>`) +
      `<div class="page mods">${B[id].map(([name, sample, path]) => `<button data-module="${path}"><span>${name}</span><span class="ru">${sample}</span></button>`).join('')}</div>`);
    return true;
  }
  const back = `<button class="sq back" data-go="/" aria-label="返回">${ICON.back}</button>`;
  const tabs = path => `<nav class="tabs"><button data-go="/">首页</button>${B[path[6]].filter(m => m[2]).map(([name, , first]) =>
    `<button data-module="${first}"${first.split('/')[3] === path.split('/')[3] ? ' aria-current="page"' : ''}>${name}</button>`).join('')}</nav>`;
  function card() {
    const {path, index, shown} = early, c = lesson.c[index], n = lesson.c.length, g = progress[c.id]?.g;
    const say = c.f && (shown || !c.w && !c.id.startsWith('tr:')) ? `<button class="say" aria-label="朗读">${ICON.sound}</button>` : '';
    show('study' + (prefs.hideLeft ? '' : ' left') + (prefs.hideRight ? '' : ' right'), bar(back + '<button class="brand" data-go="/"><img src="icons/logo.webp" alt="">Yaka</button>', `<button class="title" data-sheet="选择课次"><span>${esc(innerWidth < 960 && c.t || lesson.t)}</span>${ICON.down}</button>`, tabs(path)) +
      `<div class="stage"><main class="card"><div class="bar3" style="width:${100 * (index + 1) / n}%"></div><div class="ask"><div>${say}${shown && c.w ? c.b : c.f + (shown ? '<div class="gap"></div>' + c.b : '')}</div></div>` +
      `<div class="acts"><div class="turn"><button data-turn="-1" aria-label="上一页"${index ? '' : ' disabled'}>${ICON.back}</button><span>${index + 1} / ${n}</span><button data-turn="1" aria-label="下一页">${ICON.next}</button>${undone ? '<button class="undo" data-undo>撤销</button>' : ''}</div>` +
      (shown ? `<div class="rate">${['忘了', '模糊', '记得', '轻松'].map((t, i) => `<button data-rate="${i + 1}" aria-pressed="${g === i + 1}">${t}<kbd>${i + 1}</kbd></button>`).join('')}</div>` : '<button class="main" data-show>显示答案</button>') +
      `</div><div class="refs${shown && path.includes('/phrases/') ? ' on' : ''}"></div></main></div>`);
  }
  function study(path, index, shown) {
    if (!known(path)) return false;
    return get(path).then(l => {
      if (closed) return;
      lesson = l;
      if (early.path !== path) { early.path = path; early.index = index ?? state?.positions?.[path]?.Index ?? 0; early.shown = !!shown; undone = null; }
      early.index = Math.max(0, Math.min(early.index, l.c.length - 1));
      if (state?.gaps?.[l.c[early.index].id]) throw 0;
      card();
    });
  }
  function open(path) {
    if (path === '/') return home();
    const m = path.match(/^\/book\/([123])$/);
    return m ? book(m[1]) : study(path);
  }
  function go(path) {
    location.hash = '#' + path;
    if (path !== early.path) lesson = null;
    if (!open(path)) wait();
  }
  function wait(el) { asked = true; (el || box).setAttribute('aria-busy', 'true'); }
  function turn(by) {
    const to = early.index + by;
    if (to < 0) return;
    if (to >= lesson.c.length) early.sheet = '本课完成'; else { early.index = to; early.shown = false; undone = null; if (state?.gaps?.[lesson.c[to].id]) wait(); }
    note(); card();
  }
  // The card stays until the learner turns it (App.rate).
  function rate(g) {
    const {path, index} = early, id = lesson.c[index].id, rec = progress[id];
    early.grades.push({p: path, i: index, g});
    if (path.includes('/phrases/') && rec?.g === g && rec.due > Date.now()) { delete progress[id]; early.shown = true; undone = null; }
    else { progress[id] = {g, due: Date.now() + [0, 6e5, 864e5, 2592e5, 12096e5][g]}; undone = {id, rec}; }
    note(); card();
  }
  function undo() {
    early.grades.pop();
    if (undone.rec) progress[undone.id] = undone.rec; else delete progress[undone.id];
    undone = null; early.shown = true;
    note(); card();
  }
  function reveal() { early.shown = !early.shown; note(); card(); }
  function say() {
    const c = lesson.c[early.index], voice = () => { const u = new SpeechSynthesisUtterance(c.s); u.lang = 'ru-RU'; speechSynthesis.speak(u); };
    c.a ? new Audio(c.a).play().catch(voice) : voice();
  }
  box.addEventListener('mousedown', e => e.preventDefault());
  box.addEventListener('click', e => {
    const el = e.target.closest('button');
    if (!el || closed) return;
    const d = el.dataset;
    if (d.go) go(d.go);
    else if (d.module !== undefined) { // back to where this module was left
      const base = d.module.replace(/\/\d+$/, ''), pos = state?.positions?.[base]?.Path;
      d.module ? go(pos || d.module) : (location.hash = '#' + '/book/' + location.hash.split('/')[2] + '/texts', wait(el));
    } else if (d.sheet) { early.sheet = d.sheet; note(); wait(el); }
    else if (d.turn) turn(+d.turn);
    else if (d.rate) rate(+d.rate);
    else if ('show' in d) reveal();
    else if ('undo' in d) undo();
    else if (el.className === 'say') say();
  });
  const keys = e => {
    if (closed || !lesson || e.ctrlKey || e.metaKey || e.altKey) return;
    if (e.key === ' ') reveal(); else if (e.key === 'ArrowRight') turn(1); else if (e.key === 'ArrowLeft') turn(-1);
    else if (/^[1-4]$/.test(e.key)) rate(+e.key); else return;
    e.preventDefault();
  };
  addEventListener('keydown', keys);
  let x0, y0;
  box.addEventListener('touchstart', e => { x0 = e.touches[0].clientX; y0 = e.touches[0].clientY; }, {passive: true});
  box.addEventListener('touchend', e => {
    const t = e.changedTouches[0], dx = t.clientX - x0;
    if (lesson && !closed && Math.abs(t.clientY - y0) < 42 && Math.abs(dx) > 52) turn(dx < 0 ? 1 : -1);
  }, {passive: true});

  // The same addresses as App.bookmark, for the pages that have a first screen.
  function start() {
    const q = new URLSearchParams(location.search), page = location.pathname.split('/').pop().replace('.html', '');
    if (location.hash.startsWith('#/')) return open(location.hash.slice(1));
    const app = window.Capacitor || matchMedia('(display-mode: standalone)').matches;
    if (!page && !location.search && !app || page === 'brand') {
      const tall = innerWidth < innerHeight * .8;
      show('film', '');
      box.style.backgroundImage = `url(icons/film/${matchMedia('(prefers-reduced-motion: reduce)').matches ? 'table' : 'first'}-${tall ? 'tall' : 'wide'}.webp)`;
      return true;
    }
    const other = ['quiz', 'review', 'mode', 'word', 'scope'].some(k => q.has(k));
    if (other) return false;
    const deck = q.get('deck')?.match(/^(?:(b1|b2)-|lesson)(\d+)$/);
    if (deck && (page === 'index' || !page || page === 'study')) return study(`/book/${deck[1]?.[1] || 3}/phrases/${deck[2]}`, (q.get('card') || 1) - 1, q.get('reveal') === '1');
    const module = {words: 'words', grammar: 'grammar', translations: 'translation'}[page];
    if (module && q.get('lesson')) return study(`/book/${module === 'translation' ? 3 : q.get('book')?.slice(1) || state?.defaultBook || 3}/${module}/${q.get('lesson')}`, +q.get('idx') || 0, q.get('reveal') === '1');
    if (['', 'study', 'home', 'hub'].includes(page) && !location.search) return state?.defaultBook && page !== 'home' && page !== 'hub' ? book(state.defaultBook) : home();
    return false;
  }
  let ready = false;
  try { ready = start(); } catch (error) { console.error(error); }
  const painted = Promise.resolve(ready).catch(() => { box.hidden = true; loading.hidden = false; });
  return {
    painted,
    live: () => !closed && !box.hidden,
    waiting: () => asked,
    home: () => !lesson && box.className === '' && !box.hidden,
    // From here on the app has read what was noted.
    close() { closed = true; removeEventListener('keydown', keys); },
    remove() { box.remove(); },
    // Keeps the lesson at hand ready for the next visit, online or not.
    keep(path) { if (known(path)) load(file(path)).catch(() => {}); },
    keepLast() { this.keep(history()?.last?.Path || ''); },
  };
})();
