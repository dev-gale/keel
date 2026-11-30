const fs = require('node:fs');
const path = require('node:path');
const ts = require('typescript');

async function loadPayloadTransport() {
  const source = fs.readFileSync(path.join(__dirname, '../../src/services/request.ts'), 'utf8');
  const { outputText } = ts.transpileModule(source, {
    compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext },
  });
  const { createPayloadTransport } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`);
  return createPayloadTransport;
}

module.exports = { loadPayloadTransport };
