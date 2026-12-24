// Bundles the TypeScript and CSS sources into flat files under
// internal/web/static so the Go binary can embed them with go:embed.
//
//   node build.mjs           minified one-off build (CI and releases)
//   node build.mjs --watch   rebuild on change, unminified with inline maps
//
// The output must stay flat: internal/web/http.go only hashes and serves files
// directly under static/.
import { build, context } from 'esbuild';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = dirname(fileURLToPath(import.meta.url));
const watch = process.argv.includes('--watch');

const options = {
  absWorkingDir: root,
  entryPoints: ['src/scene.ts', 'src/scene.css'],
  outdir: resolve(root, '../internal/web/static'),
  bundle: true,
  loader: { '.html': 'text' },
  format: 'esm',
  target: ['es2022'],
  minify: !watch,
  sourcemap: watch ? 'inline' : false,
  legalComments: 'none',
  logLevel: 'info',
};

if (watch) {
  const ctx = await context(options);
  await ctx.watch();
  console.log('watching ui/src, then run: go build -o .local/smartcar .');
} else {
  await build(options);
}
