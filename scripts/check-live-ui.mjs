// Source-level React smoke checks; no native bundler or browser is required.
import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import { createRequire, registerHooks } from 'node:module';
import { fileURLToPath } from 'node:url';
const require = createRequire(new URL('../frontend/package.json', import.meta.url));
const ts = require('typescript');
registerHooks({
  resolve(specifier, context, next) {
    try { return next(specifier, context); }
    catch (error) {
      if (specifier.startsWith('.') && context.parentURL) {
        for (const suffix of ['.ts', '.tsx']) {
          const candidate = new URL(specifier + suffix, context.parentURL);
          if (existsSync(candidate)) return next(candidate.href, context);
        }
      }
      throw error;
    }
  },
  load(url, context, next) {
    if (/\.tsx?$/.test(url)) return {
      format: 'module', shortCircuit: true,
      source: ts.transpileModule(readFileSync(fileURLToPath(url), 'utf8'), {
        compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022, jsx: ts.JsxEmit.ReactJSX },
      }).outputText,
    };
    return next(url, context);
  },
});
const React = require('react');
const { renderToStaticMarkup } = require('react-dom/server');
const { LiveProfile, LiveReport, StopLiveButton } = await import('../frontend/src/features/research/LiveSession.tsx');
const noop = () => {};
const report = {
  Live: {
    Status: 'COMPLETED', Interface: 'lo', Target: '127.0.0.1:12345',
    Started: '2026-12-05T00:00:00Z', Ended: '2026-12-05T00:00:01Z',
    CaptureCoverage: 'Client capture only',
    Outcome: { Executed: 'EXECUTED', Transmitted: 'OBSERVED_AT_CLIENT', Received: 'NOT_MEASURED', Validated: 'UNVALIDATED', ProtocolDesynchronization: 'NOT_MEASURED' },
    Captures: ['original', 'result'].map((Phase, i) => ({ Phase, FileID: `capture-${i}`, FileName: `${Phase}.pcap`, Packets: i + 2, Bytes: 100, Filter: 'tcp and host 127.0.0.1 and port 12345', PacketDetails: [] })),
  },
};
const html = renderToStaticMarkup(React.createElement(LiveReport, { result: report, onAnalyze: noop, onError: noop }));
for (const text of ['UNVALIDATED', 'NOT_MEASURED', 'Original traffic', 'Result traffic', 'Wireshark', '/api/v1/files/capture-0?channel=primary', '/api/v1/files/capture-1?channel=primary']) assert.ok(html.includes(text), text);
assert.ok(!html.includes('DPI accepted'));
report.Live.Status = 'MISSING REQUIREMENTS';
report.Live.MissingRequirements = ['server response-path agent unavailable'];
report.Live.Captures = [];
const blocked = renderToStaticMarkup(React.createElement(LiveReport, { result: report, onAnalyze: noop, onError: noop }));
assert.ok(blocked.includes('server response-path agent unavailable'));
assert.ok(!blocked.includes('open in Wireshark'));
assert.ok(renderToStaticMarkup(React.createElement(LiveProfile)).includes('lo'));
assert.ok(renderToStaticMarkup(React.createElement(StopLiveButton, { onError: noop })).includes('STOP experiment'));
console.log('Live UI smoke checks passed: separate outcomes, original/result capture links, blocked requirements, controlled profile and STOP.');
