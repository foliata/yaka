'use strict';
const http = require('http');
const fs = require('fs');
const path = require('path');
let chromium;
try { ({ chromium } = require('playwright')); }
catch (err) { ({ chromium } = require('playwright-core')); }

const root = path.resolve(__dirname, '../dist');
const mime = {
  '.html': 'text/html; charset=utf-8', '.css': 'text/css; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8', '.json': 'application/json; charset=utf-8',
  '.png': 'image/png', '.ico': 'image/x-icon', '.svg': 'image/svg+xml', '.webp': 'image/webp', '.woff2': 'font/woff2',
  '.wasm': 'application/wasm', '.mp4': 'video/mp4', '.pdf': 'application/pdf', '.webmanifest': 'application/manifest+json'
};

// 下载程序的请求记在 asked 里；feed 可以让它慢下来或中途停住
function serve(asked = [], feed) {
  return new Promise(resolve => {
    const server = http.createServer((req, res) => {
      let rel;
      try { rel = decodeURIComponent(req.url.split('?')[0]); } catch (err) { rel = '/'; }
      if (rel === '/') rel = '/index.html';
      if (rel === '/study') rel = '/study.html';
      const file = path.resolve(root, '.' + rel);
      if (!file.startsWith(root + path.sep)) { res.writeHead(403); res.end(); return; }
      fs.stat(file, (err, stat) => {
        if (err || !stat.isFile()) { res.writeHead(404); res.end('not found'); return; }
        const from = +(req.headers.range || '').match(/^bytes=(\d+)-$/)?.[1] || 0;
        const headers = { 'Content-Type': mime[path.extname(file)] || 'application/octet-stream', 'Content-Length': stat.size - from };
        if (from) headers['Content-Range'] = `bytes ${from}-${stat.size - 1}/${stat.size}`;
        res.writeHead(from ? 206 : 200, headers);
        if (rel.endsWith('.lzma')) asked.push(rel.slice(1) + ':' + from);
        if (feed && rel === '/yaka.wasm.lzma' && feed(res, file, asked)) return;
        fs.createReadStream(file, { start: from }).pipe(res);
      });
    });
    server.listen(0, '127.0.0.1', () => resolve(server));
  });
}

// 轮询直到条件成立，避免固定等待造成偶发失败
async function poll(fn, timeoutMs) {
  const limit = timeoutMs || 10000;
  const started = Date.now();
  let last;
  while (Date.now() - started < limit) {
    last = await fn();
    if (last) return last;
    await new Promise(r => setTimeout(r, 200));
  }
  return last;
}

const diagnostics = [];
function watch(target, label) {
  target.on('pageerror', err => diagnostics.push('[' + label + '] pageerror: ' + err.message));
  target.on('console', msg => {
    if (msg.type() === 'error') diagnostics.push('[' + label + '] console: ' + msg.text());
  });
}

(async () => {
  const asked = [];
  const server = await serve(asked);
  const base = 'http://127.0.0.1:' + server.address().port + '/';
  const launchOptions = { headless: true };
  if (process.env.PW_EXECUTABLE) launchOptions.executablePath = process.env.PW_EXECUTABLE;
  const browser = await chromium.launch(launchOptions);
  const results = [];
  const check = (name, ok, detail) => results.push((ok ? 'PASS ' : 'FAIL ') + name + (!ok && detail ? ' — ' + detail : ''));

  // 当前账号的学习记录
  const record = target => target.evaluate(() => {
    const idx = JSON.parse(localStorage.getItem('yaka-profiles-v1') || '{}');
    return JSON.parse(localStorage.getItem('yaka-profile-' + (idx.activeId || 'default') + '-study-v2') || 'null');
  });
  const grades = r => Object.values(r?.progress || {}).map(x => x.g).sort().join();

  try {
    const reader = await browser.newContext({ viewport: { width: 390, height: 844 }, hasTouch: true });
    const app = await reader.newPage();
    watch(app, 'MyGo');
    await app.addInitScript(() => {
      if (!localStorage.getItem('yaka-unified-progress-v1')) {
        localStorage.setItem('yaka-unified-progress-v1', JSON.stringify({
          'w:dx1-l01-001': { g: 1, seen: 2, due: 1 }, custom: { seen: 7 }
        }));
        localStorage.setItem('ru-zh-decks-v0.3', JSON.stringify([
          {id: 'mine', title: '自建', cards: [{ru: 'да', zh: '是'}]}
        ]));
      }
    });
    // MyGo commits input on the next canvas frame, including hash-only navigation.
    const rendered = () => app.evaluate(() => new Promise(resolve => {
      let frames = 4;
      function frame() { if (--frames) requestAnimationFrame(frame); else resolve(); }
      requestAnimationFrame(frame);
    }));
    const ready = async target => {
      await app.goto(base + target);
      await app.waitForSelector('#mygo canvas');
      await app.waitForFunction(() => !document.querySelector('#loading'));
      await rendered();
    };
    await ready('');
    await app.waitForFunction(() => navigator.serviceWorker.controller);
    await reader.setOffline(true);
    await ready('words.html?book=b1&lesson=1&idx=0');
    await app.reload();
    await app.waitForSelector('#mygo canvas');
    const state = () => record(app);
    await poll(state);
    check('旧进度迁入默认账号分桶', await app.evaluate(() => {
      const idx = JSON.parse(localStorage.getItem('yaka-profiles-v1') || 'null');
      return !!idx && idx.activeId === 'default' && idx.profiles.length === 1 &&
        !!localStorage.getItem('yaka-profile-default-study-v2') &&
        !!localStorage.getItem('ru-zh-decks-v0.3');
    }));
    await app.keyboard.press('Space');
    await app.keyboard.press('3');
    check('MyGo 离线评分与续学', await poll(async () => {
      const {progress, last} = await state();
      const word = progress['w:dx1-l01-001'];
      return word.g === 3 && word.seen === 3 && word.due > Date.now() && progress.custom.seen === 7 &&
        last.Path === '/book/1/words/1' && last.Index === 0;
    }));
    await ready('index.html?deck=mine&reveal=1');
    await app.keyboard.press('4');
    check('旧卡组书签与自建卡评分', await poll(async () => (await state()).progress['p:да\x01是']?.g === 4));
    await ready('learn.html#/book/3/phrases/4');
    check('离线旧地址进入 MyGo', await poll(async () => (await state()).last.Path === '/book/3/phrases/4'));
    await reader.setOffline(false);
    await ready('index.html#/book/3/phrases/1');
    await app.mouse.click(360, 30);
    await rendered();
    await app.keyboard.press('ArrowRight');
    await rendered();
    check('更多面板保留当前卡片并隔离翻页键', app.url().endsWith('#/book/3/phrases/1') && (await state()).last.Index === 0);
    await app.keyboard.press('Escape');
    await rendered();
    await app.keyboard.press('ArrowRight');
    check('关闭面板后恢复翻页', await poll(async () => (await state()).last.Index === 1));
    await app.setViewportSize({width: 360, height: 640});
    await ready('index.html#/book/3/grammar/1');
    await app.mouse.click(180, 594);
    await rendered();
    await app.mouse.click(220, 594);
    check('短屏触控揭答与评分', await poll(async () => (await state()).progress['g:1:0']?.g === 3));
    await app.setViewportSize({width: 390, height: 844});
    for (const route of ['plan','quiz','decks','import','search','sources','review','settings','profiles','download','changelog']) {
      await ready('#/' + route);
      check(route, app.url().endsWith('#/' + route));
    }
    await ready('index.html#/import');
    const selected = app.waitForEvent('filechooser', {timeout: 5000});
    await app.mouse.click(56, 94);
    await (await selected).setFiles({name:'trip.tsv', mimeType:'text/plain', buffer:Buffer.from('п[о]езд\t列车')});
    await rendered();
    await app.mouse.click(180, 800);
    await rendered();
    await app.mouse.click(180, 800);
    check('导入表格并确认预览', await poll(async () => (await state()).decks.some(d => d.cards[0].zh === '列车')));
    await ready('index.html#/import');
    const exported = app.waitForEvent('download', {timeout: 5000});
    await app.mouse.click(166, 94);
    const backup = JSON.parse(fs.readFileSync(await (await exported).path(), 'utf8'));
    check('备份包含自建卡组和练习记录', backup.version === 2 && backup.decks.length === 2 && backup.progress['p:да\x01是'].g === 4);
    // The page ways of working that a canvas has to do by itself.
    await ready('index.html?deck=lesson1');
    await rendered();
    const start = (await state()).last.Index;
    const touch = await reader.newCDPSession(app);
    const finger = (type, x) => touch.send('Input.dispatchTouchEvent', {type, touchPoints: x === null ? [] : [{x, y: 300}]});
    await finger('touchStart', 320);
    for (const x of [260, 200, 120]) await finger('touchMove', x);
    await finger('touchEnd', null);
    check('手指左滑翻到下一张', await poll(async () => (await state()).last.Index === start + 1, 3000));
    await app.keyboard.press('Space');
    await rendered();
    await app.keyboard.press('3');
    const graded = await poll(async () => (await state()).progress && (await state()).last.Index === start + 1, 3000);
    await app.keyboard.press(process.platform === 'darwin' ? 'Meta+z' : 'Control+z');
    check('评分后可以撤销', graded && await poll(async () => (await state()).last.Index === start + 1, 3000));
    await app.keyboard.press('Space');
    await app.keyboard.press('g');
    await rendered();
    await app.mouse.click(130, 385);
    await rendered();
    check('挖空记在本机', await poll(async () => Object.keys((await state()).gaps || {}).length === 1, 3000), JSON.stringify((await state()).gaps));
    await app.keyboard.press('Escape');
    await rendered();
    await app.mouse.click(360, 30);
    await rendered();
    await app.keyboard.press('Escape');
    await rendered();
    await app.keyboard.press('Space');
    await rendered();
    await app.keyboard.press('ArrowRight');
    check('关掉菜单后空格仍是揭答', await poll(async () => (await state()).last.Index === start + 2, 3000));
    await ready('index.html#/unit');
    await app.evaluate(() => { window.printed = ''; window.yakaPrint = html => { window.printed = html; }; });
    await app.mouse.click(346, 82);
    check('整课可以打印', await poll(() => app.evaluate(() => window.printed.includes('<table>') && window.printed.includes('长发')), 3000));
    const movie = app.waitForResponse(res => res.url().includes('/film/intro-tall.mp4') && res.ok());
    await ready('brand.html');
    await movie;
    check('MyGo 品牌短片', app.url().endsWith('#/about'));
    const loop = app.waitForResponse(res => res.url().includes('/film/loop-tall.mp4') && res.ok());
    await app.mouse.click(160, 376);
    await loop;
    check('跳过片头后进入书桌场景', app.url().endsWith('#/about'));
    await rendered();
    await app.mouse.click(100, 740);
    check('片头进入学习首页', await poll(() => app.url().endsWith('#/')));
    await ready('');
    check('根地址打开品牌页', app.url() === base + '#/about');
    await app.mouse.click(160, 376);
    await poll(() => app.evaluate(() => performance.getEntriesByType('resource').some(r => r.name.includes('loop-tall'))));
    await rendered();
    await app.mouse.click(100, 740);
    check('开始学习进入 /study', await poll(() => app.url() === base + 'study#/'), app.url());
    await app.reload();
    await app.waitForSelector('#mygo canvas');
    await rendered();
    check('/study 刷新后仍是学习首页', app.url() === base + 'study#/', app.url());
    await app.goBack();
    check('后退回到品牌页', await poll(() => app.url() === base + '#/about'), app.url());
    await ready('study');
    check('直接打开 /study', app.url() === base + 'study#/', app.url());
    await reader.setOffline(true);
    await ready('study');
    check('断网打开 /study', app.url() === base + 'study#/', app.url());
    await reader.setOffline(false);
    await app.emulateMedia({ reducedMotion: 'reduce' });
    const requests = [];
    app.on('request', req => { if (req.url().endsWith('.mp4')) requests.push(req.url()); });
    await ready('brand.html');
    await app.mouse.click(100, 740);
    check('减少动态时直接进入静态场景', await poll(() => app.url().endsWith('#/')) && requests.length === 0);
    await reader.close();

    // 首屏先于程序出现，上面的操作由程序接手
    const fresh = await browser.newContext({ viewport: { width: 390, height: 844 }, hasTouch: true, serviceWorkers: 'block' });
    const page = await fresh.newPage();
    watch(page, '首屏');
    let release;
    const held = new Promise(resolve => { release = resolve; });
    await page.route('**/yaka.wasm*', async route => { await held; await route.continue(); });
    await page.goto(base + 'index.html?deck=lesson1');
    await page.waitForSelector('#first .card');
    check('首屏先出第一张卡', (await page.innerText('#first .words')).replaceAll('\u0301', '').includes('волосы') && !await page.isVisible('#loading'));
    await page.click('#first [data-show]');
    check('首屏可以揭答', (await page.innerText('#first .ask')).includes('长发'));
    await page.click('#first [data-rate="3"]');
    check('首屏评分后留在这张，档位亮着', (await page.innerText('#first .turn')).includes('1 / ') &&
      await page.getAttribute('#first [data-rate="3"]', 'aria-pressed') === 'true');
    await page.keyboard.press('ArrowRight');
    await page.keyboard.press('Space');
    await page.keyboard.press('4');
    await page.click('#first [data-undo]');
    check('首屏评分可以撤销', await page.getAttribute('#first [data-rate="4"]', 'aria-pressed') === 'false' && !await page.$('#first [data-undo]'));
    await page.keyboard.press('1');
    await page.click('#first [data-turn="1"]');
    await page.click('#first [data-turn="1"]');
    await page.keyboard.press('Space');
    release();
    await page.waitForFunction(() => !document.querySelector('#first'));
    const handed = await poll(async () => { const s = await record(page); return s?.last.Index === 3 && s; });
    check('首屏的评分和位置由程序接手', handed && grades(handed) === '1,3' &&
      await page.evaluate(() => !Object.keys(localStorage).some(k => k.includes('early'))), JSON.stringify(handed && handed.progress));
    await page.keyboard.press('2');
    check('接手后继续评分', await poll(async () => grades(await record(page)) === '1,2,3'));
    await page.keyboard.press('ArrowRight');
    await page.waitForSelector('#mygo-access [aria-label="显示答案"]', { state: 'attached' });
    const spoken = () => page.evaluate(() => document.querySelector('#mygo-access').textContent);
    const before = await spoken();
    await page.dispatchEvent('#mygo-access [aria-label="显示答案"]', 'click');
    check('读屏软件能读到卡片并按下按钮', /[а-я]{3}/.test(before) && await poll(() => page.evaluate(() => !!document.querySelector('#mygo-access [aria-label="记得"]')), 3000), before.slice(0, 80));
    await page.goto(base + 'study');
    await page.waitForFunction(() => !document.querySelector('#first'));
    // 换到另一个账号：首屏用它自己的进度，打的分也只记给它
    let open;
    const shut = new Promise(resolve => { open = resolve; });
    await page.unroute('**/yaka.wasm*');
    await page.route('**/yaka.wasm*', async route => { await shut; await route.continue(); });
    await page.goto('about:blank');
    await page.goto(base + 'favicon.svg');
    await page.evaluate(() => {
      const idx = JSON.parse(localStorage.getItem('yaka-profiles-v1'));
      idx.profiles.push({ id: 'p-two', name: '小明' });
      idx.activeId = 'p-two';
      const mine = JSON.parse(localStorage.getItem('yaka-profile-default-study-v2'));
      const path = '/book/3/phrases/1';
      localStorage.setItem('yaka-profiles-v1', JSON.stringify(idx));
      localStorage.setItem('yaka-profile-p-two-study-v2', JSON.stringify({ ...mine, progress: {}, last: { Path: path, Index: 5 }, positions: { [path]: { Path: path, Index: 5 } } }));
      localStorage.setItem('yaka-profile-default-early-v1', JSON.stringify({ path, index: 7, shown: true, sheet: '', grades: [{ p: path, i: 7, g: 4 }] }));
    });
    await page.goto(base + 'study#/book/3/phrases/1');
    await page.waitForSelector('#first .card');
    check('首屏用当前账号的进度', (await page.innerText('#first .turn')).includes('6 / '), await page.innerText('#first .turn'));
    await page.keyboard.press('Space');
    await page.keyboard.press('2');
    open();
    await page.waitForFunction(() => !document.querySelector('#first'));
    const two = await poll(async () => { const r = await record(page); return grades(r) && r; });
    const one = await page.evaluate(() => JSON.parse(localStorage.getItem('yaka-profile-default-study-v2')));
    check('首屏的评分只记给当前账号', grades(two) === '2' && two.last.Index === 5 && grades(one) === '1,2,3', grades(two) + ' | ' + grades(one));
    await fresh.close();
    const custom = await browser.newContext({ viewport: { width: 390, height: 844 }, serviceWorkers: 'block' });
    const own = await custom.newPage();
    await own.addInitScript(() => localStorage.setItem('yaka-study-v2', JSON.stringify({ format: 'yaka-backup', version: 2, prefs: { mode: 1 } })));
    await own.route('**/yaka.wasm*', () => {});
    await own.goto(base + 'index.html?deck=lesson1');
    await own.waitForSelector('#loading');
    check('改过学习方式时等程序打开，不显示错的卡面', !await own.isVisible('#first'));
    await custom.close();
    // 页面刚打开就断线：两个小的启动文件自己重试，不用手动刷新
    const flaky = await browser.newContext({ viewport: { width: 390, height: 844 }, serviceWorkers: 'block' });
    const lost = [];
    for (const name of ['program.js', 'wasm_exec.js']) {
      await flaky.route('**/' + name + '*', route => lost.includes(name) ? route.continue() : (lost.push(name), route.abort()));
    }
    const shaky = await flaky.newPage();
    await shaky.goto(base + 'index.html?deck=lesson1');
    check('启动文件下载失败会自己重试', await poll(() => shaky.evaluate(() => !document.querySelector('#first') && !!document.querySelector('#mygo canvas')), 15000) && lost.length === 2, lost.join(' '));
    await flaky.close();
    // 网慢时看得到进度；下到一半关掉，再打开接着下，不从头来
    const slowly = [];
    const slow = await serve(slowly, (res, file, log) => {
      if (log.length > 1) return false;
      const start = fs.readFileSync(file).subarray(0, 1 << 20);
      let at = 0;
      const drip = setInterval(() => {
        if (at < start.length) res.write(start.subarray(at, at += 1 << 16)); else clearInterval(drip);
      }, 400);
      return true;
    });
    const far = await browser.newContext({ viewport: { width: 390, height: 844 } });
    const tab = await far.newPage();
    watch(tab, '慢网');
    const there = 'http://127.0.0.1:' + slow.address().port + '/index.html?deck=lesson1';
    await tab.goto(there);
    await tab.click('#first [data-sheet="更多"]');
    check('等程序时看得到下载进度', await poll(async () => /正在下载课本… [\d.]+ \/ [\d.]+ MB/.test(await tab.innerText('#wait')), 4000), await tab.innerText('#wait'));
    await poll(() => tab.evaluate(async () => (await Promise.all((await caches.keys()).map(async k => (await (await caches.open(k)).keys()).length))).some(n => n >= 2)), 12000);
    await tab.reload();
    await tab.waitForFunction(() => !document.querySelector('#first'));
    const resumed = +slowly[1]?.split(':')[1];
    check('断开后接着下载', resumed >= 1 << 18, slowly.join(' '));
    check('等程序时点的「更多」接手后打开', await poll(() => tab.evaluate(() => !!document.querySelector('#mygo-access [aria-label="关闭"]')), 5000));
    await poll(() => tab.evaluate(() => navigator.serviceWorker.controller), 10000);
    check('程序和其余内容各只下载一次', slowly.filter(x => x.startsWith('rest')).length === 1 && slowly.filter(x => x.startsWith('yaka')).length === 2, slowly.join(' '));
    await tab.goto(there.replace('index.html?deck=lesson1', 'study#/search'));
    await tab.waitForFunction(() => !document.querySelector('#loading') && !document.querySelector('#first'));
    await tab.mouse.click(190, 82);
    await tab.waitForTimeout(400);
    await tab.keyboard.type('книгами');
    check('词典到了以后能按变形查词', await poll(() => tab.evaluate(() => !!document.querySelector('#mygo-access [aria-label="кни́га"]')), 8000));
    await far.close();
    slow.closeAllConnections();
    slow.close();
    check('浏览器运行无异常', !diagnostics.length, diagnostics.join(' | '));
    console.log(results.join('\n'));
    if (results.some(r => r.startsWith('FAIL'))) process.exitCode = 1;
  } catch (err) {
    console.error(err, diagnostics, results);
    process.exitCode = 1;
  } finally {
    await browser.close();
    server.closeAllConnections();
    server.close();
  }
})();
