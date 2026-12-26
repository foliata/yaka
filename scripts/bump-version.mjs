#!/usr/bin/env node
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const args = process.argv.slice(2);
const get = (k) => { const i = args.indexOf(k); return i >= 0 ? args[i + 1] : null; };
const VER = get('--version');
const ENTRY = get('--entry-file');
const DRY = args.includes('--dry');
if (!VER || !/^\d+\.\d+\.\d+$/.test(VER) || !ENTRY) {
  console.error('用法: node scripts/bump-version.mjs --version X.Y.Z --entry-file <txt> [--dry]');
  process.exit(2);
}
const versionsSrc = fs.readFileSync(path.join(ROOT, 'data/versions.js'), 'utf8');
const CUR = (versionsSrc.match(/"current"\s*:\s*"([\d.]+)"/) || [])[1];
if (!CUR) { console.error('无法从 data/versions.js 读当前版本'); process.exit(2); }
if (VER.localeCompare(CUR, 'en', {numeric:true}) <= 0) throw new Error('版本号必须递增');
const [title, ...items] = fs.readFileSync(ENTRY, 'utf8').split(/\r?\n/).map(s => s.trim()).filter(Boolean);
if (!items.length) throw new Error('条目文件需要标题和至少一条更新内容');
const history = JSON.parse(versionsSrc.slice(versionsSrc.indexOf('{'), versionsSrc.lastIndexOf('}') + 1));
history.current = VER;
history.versions.unshift({version: VER, label:'Beta v' + VER, title, date:new Date().toISOString().slice(0,10), items});
const changes = new Map([['data/versions.js', 'window.RU_ZH_VERSIONS = ' + JSON.stringify(history, null, 2) + ';\n']]);
for (const file of ['package.json', 'mygo.json']) {
  const manifest = JSON.parse(fs.readFileSync(path.join(ROOT, file), 'utf8'));
  manifest.version = VER;
  changes.set(file, JSON.stringify(manifest, null, 2) + '\n');
}
for (const [file, data] of changes) {
  if (!DRY) fs.writeFileSync(path.join(ROOT, file), data);
  console.log(file, CUR, '→', VER);
}
