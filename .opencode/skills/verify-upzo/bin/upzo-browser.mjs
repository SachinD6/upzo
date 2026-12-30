#!/usr/bin/env node
import fs from "node:fs";
import path from "node:path";
import net from "node:net";
import { spawn } from "node:child_process";
import { createRequire } from "node:module";
import { pathToFileURL } from "node:url";
import { setTimeout as sleep } from "node:timers/promises";

const stateDir =
  process.env.UPZO_VERIFY_STATE_DIR ||
  `/tmp/upzo-verify-${process.env.RUN_ID || "default"}`;
const repoRoot = process.env.UPZO_REPO_ROOT || process.cwd();
const statePath = path.join(stateDir, "browser.json");
const stateEnvPath = path.join(stateDir, "state.env");

function readEnvFile(file) {
  const out = {};
  if (!fs.existsSync(file)) return out;
  for (const line of fs.readFileSync(file, "utf8").split("\n")) {
    const idx = line.indexOf("=");
    if (idx > 0) out[line.slice(0, idx)] = line.slice(idx + 1);
  }
  return out;
}

const runEnv = readEnvFile(stateEnvPath);
const webUrl = (runEnv.WEB_URL || "http://127.0.0.1:13000").replace(/\/$/, "");

function parseArgs(argv) {
  const [cmd, ...rest] = argv;
  const opts = { _: [] };
  for (let i = 0; i < rest.length; i++) {
    const arg = rest[i];
    if (arg.startsWith("--")) {
      const eq = arg.indexOf("=");
      if (eq > 2) {
        opts[arg.slice(2, eq)] = arg.slice(eq + 1);
        continue;
      }
      const key = arg.slice(2);
      const next = rest[i + 1];
      if (next !== undefined && !next.startsWith("--")) {
        opts[key] = next;
        i++;
      } else {
        opts[key] = true;
      }
    } else {
      opts._.push(arg);
    }
  }
  return { cmd, opts };
}

function resolveRepoPath(p) {
  if (!p) throw new Error("missing --path");
  return path.isAbsolute(p) ? p : path.join(repoRoot, p);
}

async function loadPlaywright() {
  const candidates = [];
  if (process.env.UPZO_PLAYWRIGHT_MODULE) {
    candidates.push(process.env.UPZO_PLAYWRIGHT_MODULE);
  }
  try {
    const req = createRequire(path.join(repoRoot, "package.json"));
    return req("playwright");
  } catch {
    // Fall through to local archive/cache lookup.
  }
  const npxDir = path.join(process.env.HOME || "", ".npm", "_npx");
  if (fs.existsSync(npxDir)) {
    for (const entry of fs.readdirSync(npxDir).sort().reverse()) {
      const pkg = path.join(npxDir, entry, "node_modules", "playwright");
      if (fs.existsSync(path.join(pkg, "package.json"))) candidates.push(pkg);
    }
  }
  for (const dir of candidates) {
    for (const entry of ["index.mjs", "index.js"]) {
      const file = path.join(dir, entry);
      if (!fs.existsSync(file)) continue;
      try {
        const mod = await import(pathToFileURL(file).href);
        if (mod.chromium) return mod;
      } catch {
        // Try next candidate.
      }
    }
  }
  throw new Error(
    "Playwright module not found. Set UPZO_PLAYWRIGHT_MODULE to a playwright package directory.",
  );
}

function findChrome(chromium) {
  const candidates = [];
  if (process.env.UPZO_CHROME_EXECUTABLE) {
    candidates.push(process.env.UPZO_CHROME_EXECUTABLE);
  }
  try {
    candidates.push(chromium.executablePath());
  } catch {
    // Ignore missing bundled browser.
  }
  candidates.push(
    "/usr/bin/google-chrome-stable",
    "/usr/bin/chromium",
    "/usr/bin/chromium-browser",
  );
  const msDir = path.join(process.env.HOME || "", ".cache", "ms-playwright");
  if (fs.existsSync(msDir)) {
    const dirs = fs
      .readdirSync(msDir)
      .filter((name) => name.startsWith("chromium-"))
      .sort()
      .reverse();
    for (const dir of dirs) {
      candidates.push(
        path.join(msDir, dir, "chrome-linux64", "chrome"),
        path.join(msDir, dir, "chrome-linux", "chrome"),
      );
    }
  }
  for (const exe of candidates) {
    if (exe && fs.existsSync(exe)) return exe;
  }
  throw new Error(
    "No Chrome/Chromium binary found. Set UPZO_CHROME_EXECUTABLE.",
  );
}

function alive(pid) {
  try {
    process.kill(pid, 0);
    return true;
  } catch {
    return false;
  }
}

function freePort() {
  return new Promise((resolve, reject) => {
    const srv = net.createServer();
    srv.on("error", reject);
    srv.listen(0, "127.0.0.1", () => {
      const { port } = srv.address();
      srv.close(() => resolve(port));
    });
  });
}

async function connectBrowser() {
  const { chromium } = await loadPlaywright();
  let info = null;
  try {
    info = JSON.parse(fs.readFileSync(statePath, "utf8"));
  } catch {
    info = null;
  }
  if (!info || !alive(info.pid)) {
    const exe = findChrome(chromium);
    const port = await freePort();
    const profileDir = path.join(stateDir, "chrome-profile");
    fs.mkdirSync(profileDir, { recursive: true });
    const child = spawn(
      exe,
      [
        "--headless=new",
        "--no-sandbox",
        "--disable-gpu",
        "--disable-dev-shm-usage",
        `--remote-debugging-port=${port}`,
        `--user-data-dir=${profileDir}`,
        "--window-size=1440,1000",
        "--no-first-run",
        "--no-default-browser-check",
        "about:blank",
      ],
      { detached: true, stdio: "ignore" },
    );
    child.unref();
    let ready = false;
    for (let i = 0; i < 100; i++) {
      try {
        const res = await fetch(`http://127.0.0.1:${port}/json/version`);
        if (res.ok) {
          ready = true;
          break;
        }
      } catch {
        // Browser still starting.
      }
      await sleep(100);
    }
    if (!ready) {
      try {
        process.kill(-child.pid, "SIGTERM");
      } catch {
        // Ignore.
      }
      throw new Error("Chrome did not open its debugging port");
    }
    info = { pid: child.pid, port, executable: exe, profileDir };
    fs.writeFileSync(statePath, JSON.stringify(info, null, 2));
  }
  const browser = await chromium.connectOverCDP(`http://127.0.0.1:${info.port}`);
  const context = browser.contexts()[0] || (await browser.newContext());
  let page = context.pages()[0];
  if (!page) page = await context.newPage();
  page.setDefaultTimeout(15000);
  await page
    .setViewportSize({ width: 1440, height: 1000 })
    .catch(() => undefined);
  return page;
}

async function main() {
  const argv = process.argv.slice(2);
  const { cmd, opts } = parseArgs(argv);

  if (cmd === "close") {
    try {
      const info = JSON.parse(fs.readFileSync(statePath, "utf8"));
      try {
        process.kill(-info.pid, "SIGTERM");
      } catch {
        try {
          process.kill(info.pid, "SIGTERM");
        } catch {
          // Already stopped.
        }
      }
    } catch {
      // Nothing to close.
    }
    try {
      fs.rmSync(statePath, { force: true });
    } catch {
      // Ignore.
    }
    console.log("browser closed");
    return;
  }

  if (!cmd) throw new Error("usage: upzo-browser.mjs <open|click|fill|select|press|wait|snapshot|screenshot|url|close>");
  const page = await connectBrowser();
  const exact = opts.exact === true || opts.exact === "true";
  const scope = () => {
    if (opts.dialog) {
      return page.getByRole("dialog", { name: opts.dialog }).first();
    }
    if (opts.within) {
      return page.locator("article").filter({ hasText: opts.within }).first();
    }
    return page;
  };
  const byRole = (role, name) =>
    scope().getByRole(role, { name, exact }).first();
  const byPlaceholder = (text) => scope().getByPlaceholder(text, { exact }).first();

  switch (cmd) {
    case "open": {
      const target = opts._[0] || opts.url;
      if (!target) throw new Error("open needs a path or URL");
      const url = /^https?:\/\//.test(target) ? target : `${webUrl}${target}`;
      await page.goto(url, { waitUntil: "domcontentloaded" });
      await page.waitForLoadState("load", { timeout: 5000 }).catch(() => undefined);
      console.log(`URL: ${page.url()}`);
      break;
    }
    case "click": {
      const role = opts.role || "button";
      if (!opts.name) throw new Error("click needs --name");
      await byRole(role, opts.name).click();
      console.log(`URL: ${page.url()}`);
      break;
    }
    case "fill": {
      if (opts.value === undefined || opts.value === true) {
        throw new Error("fill needs --value");
      }
      if (opts.placeholder) {
        await byPlaceholder(opts.placeholder).fill(opts.value);
      } else {
        const role = opts.role || "textbox";
        if (!opts.name) throw new Error("fill needs --name or --placeholder");
        await byRole(role, opts.name).fill(opts.value);
      }
      console.log(`URL: ${page.url()}`);
      break;
    }
    case "select": {
      const role = opts.role || "combobox";
      if (!opts.name || opts.value === undefined) {
        throw new Error("select needs --name and --value");
      }
      await byRole(role, opts.name).selectOption(opts.value);
      console.log(`URL: ${page.url()}`);
      break;
    }
    case "press": {
      if (!opts.key) throw new Error("press needs --key");
      await page.keyboard.press(opts.key);
      console.log(`URL: ${page.url()}`);
      break;
    }
    case "wait": {
      if (opts.role && opts.name) {
        await byRole(opts.role, opts.name).waitFor({ state: "visible" });
      } else if (opts.text) {
        await page.getByText(opts.text, { exact }).first().waitFor({ state: "visible" });
      } else if (opts.url) {
        await page.waitForURL(opts.url);
      } else {
        throw new Error("wait needs --role/--name, --text, or --url");
      }
      console.log(`visible URL: ${page.url()}`);
      break;
    }
    case "snapshot": {
      const file = resolveRepoPath(opts.path);
      fs.mkdirSync(path.dirname(file), { recursive: true });
      const snap = await page.locator("body").ariaSnapshot();
      fs.writeFileSync(file, `${snap}\n`);
      console.log(snap);
      console.log(`saved ${file}`);
      break;
    }
    case "screenshot": {
      const file = resolveRepoPath(opts.path);
      fs.mkdirSync(path.dirname(file), { recursive: true });
      await page.screenshot({ path: file, fullPage: true });
      console.log(`saved ${file}`);
      break;
    }
    case "url": {
      console.log(`${page.url()} | ${await page.title()}`);
      break;
    }
    default:
      throw new Error(`unknown browser command: ${cmd}`);
  }
}

main()
  .then(() => process.exit(0))
  .catch((err) => {
    console.error(`browser error: ${err instanceof Error ? err.message : String(err)}`);
    process.exit(1);
  });
