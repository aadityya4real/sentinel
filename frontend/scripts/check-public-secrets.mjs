import { readdirSync, readFileSync, statSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const secretNames = ['SENTINEL_API_TOKEN', 'SENTINEL_ADMIN_PASSWORD', 'AI_API_KEY', 'OPENAI_API_KEY', 'DATABASE_URL', 'REDIS_PASSWORD'];
const scanRoots = ['src', 'dist', '.env', '.env.example'];
const findings = [];

function scan(relativePath) {
  const fullPath = path.join(root, relativePath);
  if (!statSync(fullPath, { throwIfNoEntry: false })) return;
  const entries = statSync(fullPath).isDirectory()
    ? readdirSync(fullPath, { withFileTypes: true }).map((entry) => path.join(relativePath, entry.name))
    : [relativePath];
  for (const entry of entries) {
    const info = statSync(path.join(root, entry), { throwIfNoEntry: false });
    if (!info) continue;
    if (info.isDirectory()) scan(entry);
    else {
      const contents = readFileSync(path.join(root, entry), 'utf8');
      for (const secretName of secretNames) {
        if (contents.includes(secretName)) findings.push(`${entry}: contains ${secretName}`);
      }
    }
  }
}

for (const relativePath of scanRoots) scan(relativePath);
if (findings.length) {
  console.error(`Public frontend secret scan failed:\n${findings.join('\n')}`);
  process.exitCode = 1;
} else {
  console.log('Public frontend source, environment examples, and build contain no backend secret names.');
}
