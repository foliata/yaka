// All three existing shells consume the same generated site. The PDF files
// and installers are served online, not bundled in the application.
import fs from 'node:fs';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('../', import.meta.url));
const site = path.join(root, 'dist');
export function prepareApp(target) {
  execFileSync('go', ['run', './cmd/site'], { cwd: root, stdio: 'inherit' });
  const skip = new Set(['sources', 'download', 'single.html', 'shot-home.png', 'shot-words.png']);
  if (target === 'windows') skip.add('sw.js');
  const folder = { windows: 'app-desktop/dist/Yaka/www', mac: 'mac/www', android: 'android-www' }[target];
  const out = path.join(root, folder);
  fs.rmSync(out, { recursive: true, force: true });
  fs.cpSync(site, out, { recursive: true, filter: file => !skip.has(path.basename(file)) });
  console.log('Yaka →', folder);
}

if (process.argv[1] === fileURLToPath(import.meta.url)) prepareApp(process.argv[2]);
