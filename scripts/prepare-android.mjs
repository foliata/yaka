import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
execFileSync('go', ['run', './cmd/site'], { cwd: ROOT, stdio: 'inherit' });
const out = path.join(ROOT, 'android-www');
fs.rmSync(out, { recursive: true, force: true });
fs.cpSync(path.join(ROOT, 'dist'), out, {
  recursive: true,
  filter: file => !['sources', 'sw.js'].includes(path.basename(file)) && (!file.endsWith('.html') || path.basename(file) === 'index.html')
});
// 版本戳：versionName = web current，versionCode = major*10000+minor*100+patch（单调递增）
try {
  const verSrc = fs.readFileSync(path.join(ROOT, 'data/versions.js'), 'utf8');
  const m = verSrc.match(/"current"\s*:\s*"(\d+)\.(\d+)\.(\d+)"/);
  const bgPath = path.join(ROOT, 'android/app/build.gradle');
  if (m && fs.existsSync(bgPath)) {
    const code = (+m[1]) * 10000 + (+m[2]) * 100 + (+m[3]);
    let bg = fs.readFileSync(bgPath, 'utf8');
    bg = bg.replace(/versionCode\s+\d+/, 'versionCode ' + code);
    bg = bg.replace(/versionName\s+"[^"]*"/, 'versionName "' + m[1] + '.' + m[2] + '.' + m[3] + '"');
    fs.writeFileSync(bgPath, bg, 'utf8');
    console.log('android version stamp:', m[1] + '.' + m[2] + '.' + m[3], 'code', code);
  }
} catch (e) { console.log('version stamp skipped:', e.message); }
