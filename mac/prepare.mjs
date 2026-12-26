import { prepareApp } from '../scripts/prepare-app.mjs';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, '..');
prepareApp('mac');
// 版本号跟着 data/versions.js 走（electron-updater 用它和线上比较）
const versionsSrc = fs.readFileSync(path.join(root, 'data', 'versions.js'), 'utf8');
const current = (versionsSrc.match(/"current"\s*:\s*"([^"]+)"/) || [])[1];
if (current) {
  const pkgPath = path.join(here, 'package.json');
  const pkg = JSON.parse(fs.readFileSync(pkgPath, 'utf8'));
  if (pkg.version !== current) {
    pkg.version = current;
    fs.writeFileSync(pkgPath, JSON.stringify(pkg, null, 2) + '\n', 'utf8');
    console.log('package.json 版本同步为 ' + current);
  }
}
