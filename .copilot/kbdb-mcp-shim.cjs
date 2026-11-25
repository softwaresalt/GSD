const readline = require('node:readline');
const { spawn } = require('node:child_process');

const [command, ...args] = process.argv.slice(2);

if (!command) {
  console.error('Usage: node kbdb-mcp-shim.cjs <command> [args...]');
  process.exit(2);
}

const child = spawn(command, args, {
  env: process.env,
  stdio: ['pipe', 'pipe', 'pipe'],
});

let initializeId;
let initializeResponseSeen = false;
let initializedSent = false;
let initializedPending = false;
let childClosed = false;
const queuedClientMessages = [];

function parseMessage(line) {
  try {
    return JSON.parse(line);
  } catch {
    return undefined;
  }
}

function writeToChild(line) {
  if (childClosed || child.stdin.destroyed || !child.stdin.writable) {
    return;
  }
  child.stdin.write(`${line}\n`);
}

function sendInitialized() {
  if (initializedSent) {
    return;
  }

  writeToChild(
    JSON.stringify({
      jsonrpc: '2.0',
      method: 'notifications/initialized',
      params: {},
    }),
  );
  initializedSent = true;
}

function flushQueuedClientMessages() {
  if (
    !initializeResponseSeen ||
    (queuedClientMessages.length === 0 && !initializedPending)
  ) {
    return;
  }

  sendInitialized();
  initializedPending = false;
  for (const line of queuedClientMessages.splice(0)) {
    writeToChild(line);
  }
}

const clientLines = readline.createInterface({
  input: process.stdin,
  crlfDelay: Infinity,
});

clientLines.on('line', (line) => {
  const message = parseMessage(line);

  if (message?.method === 'server/discover') {
    process.stdout.write(
      `${JSON.stringify({
        jsonrpc: '2.0',
        id: message.id,
        result: {},
      })}\n`,
    );
    return;
  }

  if (message?.method === 'initialize') {
    initializeId = message.id;
    writeToChild(line);
    return;
  }

  if (message?.method === 'notifications/initialized') {
    if (initializeId !== undefined && !initializeResponseSeen) {
      initializedPending = true;
      return;
    }
    if (!initializedSent) {
      sendInitialized();
    }
    return;
  }

  if (initializeId !== undefined && !initializeResponseSeen) {
    queuedClientMessages.push(line);
    return;
  }

  if (initializeResponseSeen) {
    sendInitialized();
  }

  writeToChild(line);
});

clientLines.on('close', () => {
  if (!childClosed && !child.stdin.destroyed) {
    child.stdin.end();
  }
});

const serverLines = readline.createInterface({
  input: child.stdout,
  crlfDelay: Infinity,
});

serverLines.on('line', (line) => {
  const message = parseMessage(line);

  if (message?.id === initializeId && message.result) {
    initializeResponseSeen = true;
  }

  process.stdout.write(`${line}\n`);
  flushQueuedClientMessages();
});

child.stderr.pipe(process.stderr);

child.stdin.on('error', (error) => {
  if (!childClosed) {
    console.error(`Failed to write to kbdb MCP server: ${error.message}`);
    process.exitCode = 2;
  }
});

function finishChild(code, message) {
  if (childClosed) {
    return;
  }
  childClosed = true;
  process.exitCode = code;
  if (message) {
    console.error(message);
  }
  clientLines.close();
  process.stdin.destroy();
}

child.on('error', (error) => {
  finishChild(2, `Failed to launch kbdb MCP server: ${error.message}`);
});

child.on('close', (code, signal) => {
  if (signal) {
    finishChild(2, `kbdb MCP server terminated by signal ${signal}`);
  } else {
    finishChild(code ?? 0);
  }
});
