import { spawn } from "node:child_process";
import { createServer } from "node:net";
import {
  closeSync,
  mkdirSync,
  openSync,
  readFileSync,
  writeFileSync,
} from "node:fs";
import { fileURLToPath } from "node:url";
import path from "node:path";

const root = fileURLToPath(new URL("../", import.meta.url));
const data = path.join(root, "testdata", "e2e-" + Date.now());
mkdirSync(data, { recursive: true });

function run(command, args, options = {}) {
  return new Promise((resolve, reject) => {
    const child = spawn(command, args, {
      cwd: root,
      windowsHide: true,
      stdio: "inherit",
      ...options,
    });
    child.once("error", reject);
    child.once("exit", (code, signal) => resolve({ code, signal }));
  });
}

// npm run test:browser builds the frontend first. Compile that exact bundle
// into a disposable backend, so an old bin/medodpi cannot mask source changes.
const binary = path.join(
  data,
  process.platform === "win32" ? "medodpi.exe" : "medodpi",
);
const build = await run("go", [
  "build",
  "-buildvcs=false",
  "-o",
  binary,
  "./cmd/medodpi",
]);
if (build.code !== 0)
  throw Error(`Test backend build failed (${build.signal || build.code})`);

const port = await new Promise((resolve, reject) => {
  const listener = createServer();
  listener.once("error", reject);
  listener.listen(0, "127.0.0.1", () => {
    const port = listener.address().port;
    listener.close(() => resolve(port));
  });
});
const base = "http://127.0.0.1:" + port;
const logPath = path.join(data, "server.log");
const log = openSync(logPath, "w");
const app = spawn(
  binary,
  ["--open=false", "--listen=127.0.0.1:" + port, "--data=" + data],
  {
    cwd: root,
    windowsHide: true,
    stdio: ["ignore", log, log],
  },
);
closeSync(log);
let exited = false;
let startupError;
const appDone = new Promise((resolve) => {
  app.once("error", (error) => {
    startupError = error;
    exited = true;
    resolve();
  });
  app.once("exit", () => {
    exited = true;
    resolve();
  });
});
try {
  let ready = false;
  for (let i = 0; i < 100; i++) {
    if (exited)
      throw (
        startupError ||
        Error(
          "Test backend exited before startup:\n" +
            readFileSync(logPath, "utf8"),
        )
      );
    try {
      const response = await fetch(base + "/api/v1/health", {
        signal: AbortSignal.timeout(1000),
      });
      await response.body?.cancel();
      if (response.ok) {
        ready = true;
        break;
      }
    } catch {
      /* Retry while the owned backend starts. */
    }
    await new Promise((resolve) => setTimeout(resolve, 100));
  }
  if (!ready) throw Error("Test backend startup timeout");
  const cli = path.join(
    root,
    "frontend",
    "node_modules",
    "@playwright",
    "test",
    "cli.js",
  );
  const result = await run(
    process.execPath,
    [cli, "test", ...process.argv.slice(2)],
    {
      cwd: path.join(root, "frontend"),
      env: { ...process.env, MEDODPI_TEST_URL: base },
    },
  );
  // A process terminated by a signal has a null exit code and must fail the run.
  process.exitCode = result.code ?? 1;
  writeFileSync(
    path.join(root, "docs", "browser-test-context.json"),
    JSON.stringify(
      {
        BaseURL: base,
        DataDirectory: data,
        ExitCode: process.exitCode,
        Signal: result.signal,
        Scope: "Dedicated loopback test services; no VPN lifecycle operations",
      },
      null,
      2,
    ),
  );
} finally {
  // Terminate only the disposable backend spawned by this script.
  if (!exited) {
    app.kill("SIGTERM");
    let timer;
    await Promise.race([
      appDone,
      new Promise((resolve) => {
        timer = setTimeout(resolve, 3000);
      }),
    ]);
    clearTimeout(timer);
    if (!exited) {
      app.kill("SIGKILL");
      await appDone;
    }
  }
}
