const readline = require('node:readline');
const { spawn } = require('node:child_process');

const [command, ...args] = process.argv.slice(2);
const MAX_LINE_BYTES = 1024 * 1024;
const MAX_QUEUED_MESSAGES = 64;
const MAX_QUEUED_BYTES = 1024 * 1024;
const SHUTDOWN_TIMEOUT_MS = 5000;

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
let clientInputClosed = false;
let queuedBytes = 0;
let clientFrame = Buffer.alloc(0);
const queuedClientMessages = [];
let shutdownTimer;
let forceKillTimer;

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
  if (!child.stdin.write(`${line}\n`)) {
    process.stdin.pause();
  }
}

function queueClientMessage(line) {
  const lineBytes = Buffer.byteLength(line, 'utf8');
  if (
    lineBytes > MAX_LINE_BYTES ||
    queuedClientMessages.length >= MAX_QUEUED_MESSAGES ||
    queuedBytes + lineBytes > MAX_QUEUED_BYTES
  ) {
    child.kill('SIGTERM');
    finishChild(2, 'KBDB MCP shim pre-initialization queue limit exceeded');
    return false;
  }
  queuedClientMessages.push(line);
  queuedBytes += lineBytes;
  return true;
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
  if (!initializeResponseSeen) {
    return;
  }

  if (initializedPending || queuedClientMessages.length > 0) {
    sendInitialized();
    initializedPending = false;
    for (const line of queuedClientMessages.splice(0)) {
      writeToChild(line);
    }
    queuedBytes = 0;
  }
  endChildInputWhenReady();
}

function armShutdownTimer() {
  if (shutdownTimer) {
    return;
  }
  shutdownTimer = setTimeout(() => {
    if (!childClosed) {
      child.kill('SIGKILL');
    }
  }, SHUTDOWN_TIMEOUT_MS);
  shutdownTimer.unref();
}

function endChildInputWhenReady() {
  if (
    !clientInputClosed ||
    childClosed ||
    !initializeResponseSeen ||
    initializedPending ||
    queuedClientMessages.length > 0 ||
    child.stdin.destroyed
  ) {
    return;
  }
  child.stdin.end();
  armShutdownTimer();
}

function handleClientLine(line) {
  if (Buffer.byteLength(line, 'utf8') > MAX_LINE_BYTES) {
    child.kill('SIGTERM');
    finishChild(2, 'KBDB MCP shim input line exceeds the 1 MiB limit');
    return;
  }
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

  if (
    initializeId !== undefined &&
    !initializeResponseSeen &&
    Object.hasOwn(message ?? {}, 'method')
  ) {
    queueClientMessage(line);
    return;
  }

  if (initializeResponseSeen) {
    sendInitialized();
  }

  writeToChild(line);
}

process.stdin.on('data', (chunk) => {
  let offset = 0;
  for (;;) {
    const newline = chunk.indexOf(0x0a, offset);
    const segmentEnd = newline === -1 ? chunk.length : newline;
    const segment = chunk.subarray(offset, segmentEnd);
    if (clientFrame.length + segment.length > MAX_LINE_BYTES) {
      process.exitCode = 2;
      forwardShutdownSignal(
        'SIGTERM',
        2,
      );
      console.error('KBDB MCP shim input frame exceeds the 1 MiB limit');
      return;
    }
    clientFrame = Buffer.concat([clientFrame, segment]);
    if (newline === -1) {
      return;
    }
    const line = clientFrame
      .subarray(
        0,
        clientFrame.length > 0 && clientFrame[clientFrame.length - 1] === 0x0d
          ? clientFrame.length - 1
          : clientFrame.length,
      )
      .toString('utf8');
    clientFrame = Buffer.alloc(0);
    handleClientLine(line);
    offset = newline + 1;
  }
});

process.stdin.on('end', () => {
  if (clientFrame.length > 0) {
    handleClientLine(clientFrame.toString('utf8'));
    clientFrame = Buffer.alloc(0);
  }
  clientInputClosed = true;
  armShutdownTimer();
  endChildInputWhenReady();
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

  if (!process.stdout.write(`${line}\n`)) {
    serverLines.pause();
  }
  flushQueuedClientMessages();
});

child.stderr.pipe(process.stderr);

process.stdout.on('drain', () => {
  serverLines.resume();
});

process.stdout.on('error', (error) => {
  if (!childClosed) {
    serverLines.close();
    forwardShutdownSignal(
      'SIGTERM',
      2,
    );
    console.error(`Failed to write to the MCP client: ${error.message}`);
  }
});

child.stdin.on('drain', () => {
  process.stdin.resume();
});

child.stdin.on('error', (error) => {
  if (!childClosed) {
    console.error(`Failed to write to kbdb MCP server: ${error.message}`);
    process.exitCode = 2;
    child.kill('SIGTERM');
  }
});

function finishChild(code, message) {
  if (childClosed) {
    return;
  }
  childClosed = true;
  if (shutdownTimer) {
    clearTimeout(shutdownTimer);
  }
  if (forceKillTimer) {
    clearTimeout(forceKillTimer);
  }
  process.exitCode = code;
  if (message) {
    console.error(message);
  }
  process.stdin.destroy();
}

child.on('error', (error) => {
  finishChild(2, `Failed to launch kbdb MCP server: ${error.message}`);
});

function forwardShutdownSignal(signal, exitCode) {
  process.exitCode = exitCode;
  if (!childClosed) {
    if (shutdownTimer) {
      clearTimeout(shutdownTimer);
      shutdownTimer = undefined;
    }
    child.kill(signal);
    if (!forceKillTimer) {
      forceKillTimer = setTimeout(() => {
        if (!childClosed) {
          child.kill('SIGKILL');
        }
      }, SHUTDOWN_TIMEOUT_MS);
      forceKillTimer.unref();
    }
  }
}

process.once('SIGINT', () => {
  forwardShutdownSignal('SIGINT', 130);
});
process.once('SIGTERM', () => {
  forwardShutdownSignal('SIGTERM', 143);
});

child.on('close', (code, signal) => {
  if (signal) {
    if (process.exitCode === 0) {
      finishChild(2, `kbdb MCP server terminated by signal ${signal}`);
    } else if (process.exitCode == null) {
      finishChild(2, `kbdb MCP server terminated by signal ${signal}`);
    } else {
      finishChild(process.exitCode);
    }
  } else {
    finishChild(process.exitCode ?? (code ?? 0));
  }
});
