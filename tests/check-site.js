const fs = require('fs');
const vm = require('vm');
const path = require('path');

const base = path.resolve(__dirname, '..');
let failures = 0;
function check(name, condition, detail) {
  if (condition) { console.log('PASS ' + name); }
  else { failures++; console.log('FAIL ' + name + (detail ? ' — ' + detail : '')); }
}
function load(file, name) {
  const sandbox = { window: {} };
  vm.createContext(sandbox);
  vm.runInContext(fs.readFileSync(path.join(base, file), 'utf8'), sandbox, { filename: file });
  return sandbox.window[name];
}

// The lock records counts for the content revision independently of search updates.
const { inventory } = require('../korpus.lock.json');
const LESSONS = Array.from({ length: 10 }, (_, i) => {
  const n = i + 1;
  const file = n === 4 ? 'deck.js' : 'lesson' + n + '.js';
  const key = n === 4 ? 'RU_ZH_DECK' : 'RU_ZH_LESSON' + n;
  return { id: 'lesson' + n, file: 'data/' + file, key, cards: inventory.lessonCards[file] };
});
for (const [file, count] of Object.entries(inventory.lessonCards)) {
  const name = file.slice(0, -3).toUpperCase();
  if (!LESSONS.some(item => item.file === 'data/' + file)) {
    check(file + ' ' + count + ' 张', load('data/' + file, 'RU_ZH_' + name).cards.length === count);
  }
}

const decks = [];
LESSONS.forEach(function (item) {
  const data = load(item.file, item.key);
  check(item.id + ' 可加载', !!data && Array.isArray(data.cards), item.file);
  if (data && Array.isArray(data.cards)) {
    data.id = item.id;
    decks.push(data);
    check(item.id + ' ' + item.cards + ' 张', data.cards.length === item.cards, String(data.cards.length));
    check(item.id + ' 有标题', !!String(data.title || '').trim(), item.file);
  }
});

const expectedTotal = LESSONS.reduce(function (n, item) { return n + item.cards; }, 0);
const total = decks.reduce(function (sum, deck) { return sum + deck.cards.length; }, 0);
check('课程数 ' + LESSONS.length, decks.length === LESSONS.length, String(decks.length));
check('总卡数 ' + expectedTotal, total === expectedTotal, String(total));
check('没有 plan 课程', decks.every(function (deck) { return deck.id !== 'plan'; }));
check('课程 id 不重复', new Set(decks.map(function (d) { return d.id; })).size === decks.length);
check('每张卡有 ru 和 zh', decks.every(function (deck) {
  return deck.cards.every(function (card) { return String(card.ru || '').trim() && String(card.zh || '').trim(); });
}));
check('同义卡已合并', decks.reduce(function (n, deck) {
  return n + deck.cards.filter(function (card) { return Array.isArray(card.ruVariants) && card.ruVariants.length; }).length;
}, 0) >= 4);


const GUARD_DATA = ['data/deck.js', 'data/lesson1.js', 'data/lesson2.js', 'data/lesson3.js', 'data/lesson5.js',
  'data/lesson6.js', 'data/lesson7.js', 'data/lesson8.js', 'data/lesson9.js', 'data/lesson10.js', 'data/sources.js', 'data/lemmas.js', 'data/versions.js', 'data/extra-texts.js', 'data/text-search.js', 'data/text-search-b1.js', 'data/text-search-b2.js', 'data/usage-forms.js', 'data/words-data.js', 'data/words-b1-data.js', 'data/words-b2-data.js', 'data/word-forms.js', 'data/grammar-data.js', 'data/grammar-b2-data.js', 'data/grammar-b1-data.js'];
GUARD_DATA.forEach(function (file) {
  const source = fs.readFileSync(path.join(base, file), 'utf8');
  check(file + ' 未被写坏', source.length > 200 && source.indexOf('window.') !== -1, source.length + 'B');
});

const sourceSandbox = { window: {} };
vm.createContext(sourceSandbox);
vm.runInContext(fs.readFileSync(path.join(base, 'data/sources.js'), 'utf8'), sourceSandbox, { filename: 'data/sources.js' });
const sources = sourceSandbox.window.RU_ZH_SOURCES || {};
const sourceTexts = sourceSandbox.window.RU_ZH_SOURCE_TEXTS || {};
const sourceKeys = Object.keys(sources);
check('来源至少 150 个键', sourceKeys.length >= 150, String(sourceKeys.length));
check('15 篇全文各存一份', Object.keys(sourceTexts).length === 15, String(Object.keys(sourceTexts).length));
check('来源全文无 Привёт', !JSON.stringify(sourceTexts).includes('Привёт'));
check('来源全文无 хотёл', !JSON.stringify(sourceTexts).includes('хотёл'));
check('来源全文无 °®©™• 等符号', !/[°®©™•|]/.test(JSON.stringify(sourceTexts)));
check('来源引文无 °®©™• 等符号', !/[°®©™•|]/.test(JSON.stringify(sources)));

const sections = {};
Object.values(sources).forEach(function (list) {
  (list || []).forEach(function (source) {
    sections[[source.unit, source.kind, source.number].join('|')] = source;
  });
});
check('15 篇对话/课文（至少 14 篇有卡片来源）', Object.keys(sections).length >= 14, String(Object.keys(sections).length));

const extraSandbox = { window: {} };
vm.createContext(extraSandbox);
vm.runInContext(fs.readFileSync(path.join(base, 'data/extra-texts.js'), 'utf8'), extraSandbox, { filename: 'data/extra-texts.js' });
const extra = extraSandbox.window.RU_ZH_EXTRA_TEXTS || {};
const extraSections = Array.isArray(extra.sections) ? extra.sections : [];
const extraTexts = extra.texts || {};
check('第 6–12 课文本 21 篇', extraSections.length === 21, String(extraSections.length));
check('新增文本都有正文', extraSections.every(function (s) {
  return String(extraTexts[s.id] || '').trim().length > 100;
}));
check('对话文本每行以 — 开头', extraSections.filter(function (s) { return s.kind === '对话'; }).every(function (s) {
  return String(extraTexts[s.id] || '').split('\n').filter(Boolean).every(function (line) {
    return line.trim().indexOf('—') === 0;
  });
}));
const baseSections = Array.isArray(sourceSandbox.window.RU_ZH_SOURCE_SECTIONS) ? sourceSandbox.window.RU_ZH_SOURCE_SECTIONS : [];
check('原文区块 15 篇', baseSections.length === 15, String(baseSections.length));
check('文本库总篇数 36', baseSections.length + extraSections.length === 36,
  String(baseSections.length + extraSections.length));

for (const book of [1, 2, 3]) {
  const suffix = book === 3 ? '' : '-b' + book;
  const index = load('data/text-search' + suffix + '.js', 'RU_ZH_TEXT_SEARCH' + (book === 3 ? '' : '_B' + book));
  const passages = book === 3 ? baseSections.concat(extraSections) : load('data/texts-b' + book + '-data.js', 'RU_ZH_TEXTS_B' + book + '_SECTIONS');
  const ids = new Set(index.sections.map(s => s.id));
  check('书' + book + ' 搜索索引覆盖全部课文', ids.size === passages.length && passages.every(s => ids.has(s.id)));
  check('书' + book + ' 搜索索引含中文释义', index.sections.some(s => s.zh.length > 0));
  check('书' + book + ' 词形还原', index.forms['шел'].includes('идти.VERB') && index.sections.every(s => Array.isArray(s.lemmas)));
}

const versionsSandbox = { window: {} };
vm.createContext(versionsSandbox);
vm.runInContext(fs.readFileSync(path.join(base, 'data/versions.js'), 'utf8'), versionsSandbox, { filename: 'data/versions.js' });
const versions = versionsSandbox.window.RU_ZH_VERSIONS || {};
check('版本数据有 current', !!versions.current, String(versions.current));
check('版本数据至少 3 个版本', Array.isArray(versions.versions) && versions.versions.length >= 3);
check('版本条目都有 items', (versions.versions || []).every(function (v) {
  return Array.isArray(v.items) && v.items.length > 0;
}));

const capitalStress = fs.readdirSync(path.join(base, 'data')).filter(f => f.endsWith('.js') &&
  /(?<![А-Яа-яЁё\u0301])[А-ЯЁ]\u0301(?![А-ЯЁ])/.test(fs.readFileSync(path.join(base, 'data', f), 'utf8')));
check('词首大写字母不标重音', !capitalStress.length, capitalStress.join());

// ---- 大学俄语 2 接入 ----
const B2 = Array.from({ length: 12 }, (_, i) => `data/b2lesson${i + 1}.js`);
check('书2 的 12 个课程数据文件齐全', B2.every((f) => fs.existsSync(path.join(base, f))));

const b2Total = B2.reduce((sum, f) => {
  const src = fs.readFileSync(path.join(base, f), 'utf8');
  const m = src.match(/"cards":\s*\[/);
  const n = (src.match(/"ru":/g) || []).length;
  return sum + (m ? n : 0);
}, 0);
check('书2 词组卡只保留词组表内容（308 条）', b2Total === 308);
check('书2 卡片 ru 字段无残留组合重音符', B2.every((f) => fs.readFileSync(path.join(base, f), 'utf8').split(String.fromCharCode(10)).filter((l) => l.indexOf('"ru":') !== -1).every((l) => l.indexOf(String.fromCharCode(769)) === -1)));

check('词形原型数据含动词体对和词形', (function () {
  const w = {}; try { vm.runInNewContext(fs.readFileSync(path.join(base, 'data/usage-forms.js'), 'utf8'), { window: w }); } catch (e) { return false; }
  const F = w.RU_ZH_USAGE_FORMS && w.RU_ZH_USAGE_FORMS.forms;
  if (!F) return false;
  const hasVerb = Object.values(F).some(list => list.some(x => x.pos === 'VERB' && x.lemma && x.aspect && x.partner));
  return Object.keys(F).length > 500 && !!F['заниматься'] && !!F['страдает'] && hasVerb && (w.RU_ZH_USAGE_FORMS.meta.phraseCards >= 700);
})());

const wordsBook = load('data/words-data.js', 'RU_WORDS_BOOK');
check('单词数据 1019 词', !!wordsBook && Array.isArray(wordsBook.items) && wordsBook.items.length === 1019, wordsBook && wordsBook.items ? String(wordsBook.items.length) : 'none');
check('三本单词 id 全局唯一', [wordsBook, load('data/words-b1-data.js', 'RU_WORDS_B1_BOOK'), load('data/words-b2-data.js', 'RU_WORDS_B2_BOOK')].every(function (b) {
  if (!b || !Array.isArray(b.items)) return false;
  const ids = b.items.map(function (i) { return i.id; });
  return new Set(ids).size === ids.length;
}));
const wordsB1 = load('data/words-b1-data.js', 'RU_WORDS_B1_BOOK');
check('书1单词数据 711 词·17课', !!wordsB1 && Array.isArray(wordsB1.items) && wordsB1.items.length === 711 && Array.isArray(wordsB1.lessons) && wordsB1.lessons.length === 17, wordsB1 && wordsB1.items ? String(wordsB1.items.length) : 'none');
check('书1单词例句库 892 条', !!wordsB1 && wordsB1.items.filter(function (i) { return Array.isArray(i.ex) && i.ex.length; }).length === 706 && Array.isArray(wordsB1.bank) && wordsB1.bank.length === 892);

const wordsB2 = load('data/words-b2-data.js', 'RU_WORDS_B2_BOOK');
check('书2单词数据 858 词·12课', !!wordsB2 && Array.isArray(wordsB2.items) && wordsB2.items.length === 858 && Array.isArray(wordsB2.lessons) && wordsB2.lessons.length === 12, wordsB2 && wordsB2.items ? String(wordsB2.items.length) : 'none');

const grammarBook = load('data/grammar-data.js', 'GRAMMAR_BOOK');
let grammarTotal = 0;
if (grammarBook && Array.isArray(grammarBook.units)) grammarBook.units.forEach(function (u) { grammarTotal += (u.cards || []).length; });
check('语法数据 345 题', grammarTotal === 345, String(grammarTotal));
const grammarB2 = load('data/grammar-b2-data.js', 'GRAMMAR_B2_BOOK');
let grammarB2Total = 0;
if (grammarB2 && Array.isArray(grammarB2.units)) grammarB2.units.forEach(function (u) { grammarB2Total += (u.cards || []).length; });
check('书2语法数据 86 题', grammarB2Total === 86, String(grammarB2Total));
const grammarB1 = load('data/grammar-b1-data.js', 'GRAMMAR_B1_BOOK');
let grammarB1Total = 0;
if (grammarB1 && Array.isArray(grammarB1.units)) grammarB1.units.forEach(function (u) { grammarB1Total += (u.cards || []).length; });
check('书1语法数据 162 题', grammarB1Total === 162, String(grammarB1Total));

const textData = (function () {
  const sandbox = { window: {} };
  vm.runInNewContext(fs.readFileSync(path.join(base, 'data/sources.js'), 'utf8'), sandbox);
  vm.runInNewContext(fs.readFileSync(path.join(base, 'data/extra-texts.js'), 'utf8'), sandbox);
  return {
    main: sandbox.window.RU_ZH_SOURCE_SECTIONS || [],
    extra: (sandbox.window.RU_ZH_EXTRA_TEXTS && sandbox.window.RU_ZH_EXTRA_TEXTS.sections) || []
  };
})();
const seenId = {};
const mergedTexts = textData.main.concat(textData.extra).filter(function (x) {
  if (!x || !x.id || seenId[x.id]) return false;
  seenId[x.id] = 1;
  return true;
});
const textUnits = [];
mergedTexts.forEach(function (x) { if (x.unit && textUnits.indexOf(x.unit) === -1) textUnits.push(x.unit); });

check('三本书文本数据齐全', (function () {
  const b2 = load('data/texts-b2-data.js', 'RU_ZH_TEXTS_B2_SECTIONS');
  const b1 = load('data/texts-b1-data.js', 'RU_ZH_TEXTS_B1_SECTIONS');
  return Array.isArray(b2) && b2.length === 123 && b2.every(function (s) { return s.unit && s.kind && s.text && s.text.length > 10; }) &&
    Array.isArray(b1) && b1.length === 31 && b1.every(function (s) { return s.unit && s.kind && s.text && s.text.length > 10; });
})());

check('词组来源映射与同步版本一致', (function () {
  const m = load('data/phrase-sources.js', 'RU_PHRASE_SOURCES_EXTRA');
  return !!m && Object.keys(m).length === inventory.phraseSourceKeys;
})());

check('书1书2单词变形表', (function () {
  const f1 = load('data/words-b1-forms.js', 'RU_WORDS_B1_FORMS');
  const f2 = load('data/words-b2-forms.js', 'RU_WORDS_B2_FORMS');
  return !!f1 && Object.keys(f1).length === 508 && !!f2 && Object.keys(f2).length === 714;
})());
check('动词变位表完整性：人称与过去时格非空、重音至多一处、不定式与词条lemma一致', (function () {
  const strip = s => String(s).replace(/\u0301/g, '');
  const pairs = [['data/words-b1-data.js', 'RU_WORDS_B1_BOOK', 'data/words-b1-forms.js', 'RU_WORDS_B1_FORMS'], ['data/words-b2-data.js', 'RU_WORDS_B2_BOOK', 'data/words-b2-forms.js', 'RU_WORDS_B2_FORMS']];
  let bad = 0, verbs = 0;
  pairs.forEach(([bf, bk, ff, fk]) => {
    const book = load(bf, bk), fm = load(ff, fk);
    if (!book || !fm) return;
    book.items.forEach(it => {
      const f = fm[it.id]; if (!f || f.k !== 'v') return;
      verbs++;
      const cells = [];
      (f.r || []).forEach(r => cells.push(r[1], r[2]));
      ((f.p && f.p.r) || []).forEach(r => cells.push(r[1]));
      if (cells.some(c => !c || !String(c).trim())) bad++;
      if (cells.some(c => (String(c).match(/\u0301/g) || []).length > 1)) bad++;
      const lem = strip(it.ru).replace(/[\[\]]/g, '').toLowerCase().split('//')[0].trim();
      if (!f.i || strip(f.i).toLowerCase() !== lem) bad++;
    });
  });
  return verbs >= 100 && bad === 0;
})());
check('deploy 预计算计数与数据一致', (function () {
  const dep = load('data/deploy.js', 'RU_ZH_DEPLOY');
  if (!dep || !dep.counts) return false;
  const w1 = load('data/words-b1-data.js', 'RU_WORDS_B1_BOOK'), w2 = load('data/words-b2-data.js', 'RU_WORDS_B2_BOOK'), w3 = load('data/words-data.js', 'RU_WORDS_BOOK');
  const gsum = (B) => B && Array.isArray(B.units) ? B.units.reduce(function (s, u) { return s + ((u.cards || []).length); }, 0) : 0;
  const gw = ((w1 && w1.items || []).length) + ((w2 && w2.items || []).length) + ((w3 && w3.items || []).length);
  const gg = gsum(load('data/grammar-b1-data.js', 'GRAMMAR_B1_BOOK')) + gsum(load('data/grammar-b2-data.js', 'GRAMMAR_B2_BOOK')) + gsum(load('data/grammar-data.js', 'GRAMMAR_BOOK'));
  return dep.counts.words === gw && dep.counts.grammar === gg;
})());
check('变形表伪形零检：主格==lemma、形容词阳性四格∈{主格,二格}、形容词无-яго、颚音阳性二格非-я、动画样本四格=二格', (function () {
  const strip = s => String(s).replace(/\u0301/g, '');
  const plain = s => strip(s).replace(/[\[\]]/g, '').toLowerCase();
  const pairs = [['data/words-b1-data.js', 'RU_WORDS_B1_BOOK', 'data/words-b1-forms.js', 'RU_WORDS_B1_FORMS'], ['data/words-b2-data.js', 'RU_WORDS_B2_BOOK', 'data/words-b2-forms.js', 'RU_WORDS_B2_FORMS']];
  let yago = 0, velarJa = 0, animChecked = 0, animBad = 0, nomBad = 0, accBad = 0;
  const animWords = ['студент', 'друг', 'человек', 'отец', 'учитель', 'мальчик', 'мужчина', 'ребёнок'];
  pairs.forEach(([bf, bk, ff, fk]) => {
    const book = load(bf, bk), fm = load(ff, fk);
    if (!book || !fm) return;
    book.items.forEach(it => {
      const f = fm[it.id]; if (!f) return;
      if (f.k === 'v') return; // 动词变位表走下方专属完整性断言
      const pl = plain(it.ru);
      if (f.k === 'a') {
        if (!f.r[0].slice(1).some(c => strip(c).toLowerCase() === pl)) nomBad++;
      } else if (f.k === 'n') {
        const nomCells = f.r[0].slice(1).map(c => strip(c).toLowerCase());
        if (nomCells.every(c => c !== pl)) nomBad++;
      } else {
        if (strip(f.r[0][1]).toLowerCase() !== pl) nomBad++;
      }
      if (f.k === 'a') { const _acc = strip(f.r[3][1]).toLowerCase(); if (_acc !== strip(f.r[0][1]).toLowerCase() && _acc !== strip(f.r[1][1]).toLowerCase()) accBad++; }
      if (f.k === 'a' && strip(JSON.stringify(f.r)).includes('яго')) yago++;
      if (f.k === 'n' && /[гкх]$/.test(pl) && strip(f.r[1][1]).endsWith('я')) velarJa++;
      if (animWords.some(w => pl === w || pl === w.replace(/ё/g, 'е'))) {
        animChecked++;
        const accSg = strip(f.r[3][1]), genSg = strip(f.r[1][1]), accPl = strip(f.r[3][2]), genPl = strip(f.r[1][2]);
        const aStemOk = /[ая]$/.test(pl); // -a词干阳性（мужчина）单数四格用-у形，复数须=二格
        const inCell = (x, cell) => String(cell || '').split('/').map(s => s.trim()).indexOf(x) !== -1;
        if (!inCell(accPl, genPl) || (!aStemOk && !inCell(accSg, genSg))) animBad++;
      }
    });
  });
  return nomBad === 0 && accBad === 0 && yago === 0 && velarJa === 0 && animBad === 0 && animChecked >= 6;
})());

check('翻译卡书3数据 283 题', (function () {
  const T = load('data/translations-b3-data.js', 'RU_TRANSLATIONS_B3');
  if (!T || !Array.isArray(T.items) || T.items.length !== 283) return false;
  const ids = new Set(T.items.map(function (i) { return i.id; }));
  if (ids.size !== 283) return false;
  if (!T.items.every(function (i) { return i.ru && i.zh && i.l >= 1 && i.l <= 12; })) return false;
  const lessons = new Set(T.items.map(function (i) { return i.l; }));
  if (lessons.size !== 12) return false;
  const teacher = T.items.filter(function (i) { return i.src === 'teacher'; }).length;
  const order = T.items.filter(function (i) { return i.type === 'order'; }).length;
  return teacher === 93 && order === 47;
})());

check('单词数据带真人录音地址', (function () {
  let total = 0, withAudio = 0, bad = 0;
  [['data/words-data.js', 'RU_WORDS_BOOK'], ['data/words-b1-data.js', 'RU_WORDS_B1_BOOK'], ['data/words-b2-data.js', 'RU_WORDS_B2_BOOK']].forEach(function (pair) {
    const b = load(pair[0], pair[1]);
    b.items.forEach(function (it) {
      total++;
      if (it.audio) {
        withAudio++;
        if (!/^https:\/\/upload\.wikimedia\.org\//.test(it.audio)) bad++;
      }
    });
  });
  return withAudio >= 2000 && withAudio < total && bad === 0;
})());

const dist = path.join(base, 'dist');
const launcher = fs.readFileSync(path.join(dist, 'index.html'), 'utf8');
const wasm = fs.readFileSync(path.join(dist, 'yaka.wasm'));
check('MyGo WASM', WebAssembly.validate(wasm) && launcher.includes('yaka.wasm'));
check('所有旧书签只加载同一份 MyGo 应用', fs.readdirSync(dist).filter(f => f.endsWith('.html')).every(f =>
  fs.readFileSync(path.join(dist, f), 'utf8') === launcher));
check('站点只部署运行时脚本', fs.readdirSync(dist).filter(f => f.endsWith('.js')).sort().join() === 'sw.js,tango-audio.js,wasm_exec.js');
check('教材及索引已打包，站点只附版本和授权', fs.readdirSync(path.join(dist, 'data')).sort().join() === 'fonts,versions.js');
check('PWA 从学习首页启动', JSON.parse(fs.readFileSync(path.join(dist, 'manifest.webmanifest'))).start_url === './study');
check('应用与更新记录版本一致', versions.current === require('../mygo.json').version && versions.current === require('../package.json').version);
check('品牌录屏', ['mp4','webp'].every(ext => fs.statSync(path.join(base,'docs/brand/yaka.' + ext)).size > 0));
console.log(failures ? ('FAILED: ' + failures) : 'ALL PASS');
process.exit(failures ? 1 : 0);
