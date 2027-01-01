// scripts/screens.mjs — save preview images + a layout report for the
// running web client. With the dev server up (./test-serve.sh), run:
//   npm run screens
// Writes support/previews/{theme-390,forum-390,theme-1440}.png and
// support/previews/report.json (five phone-layout checks, measured).
import { chromium } from "playwright";
import { mkdir, writeFile } from "node:fs/promises";
import path from "node:path";

const BASE = process.env.PEERMOOR_URL || "http://127.0.0.1:8080/";
const OUT = path.resolve("support/previews");
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

async function main() {
  await mkdir(OUT, { recursive: true });
  const browser = await chromium.launch();
  const page = await browser.newPage({ viewport: { width: 390, height: 844 } });
  page.on("pageerror", (e) => console.error("page error:", e.message));

  await page.goto(BASE, { waitUntil: "domcontentloaded" });
  await page.waitForSelector("#login-name", { timeout: 15000 });

  // Fresh local account (auto-creates a same-named character).
  const who = "preview-" + Date.now().toString(36);
  await page.fill("#login-name", who);
  await sleep(600); // debounced name probe reveals the confirm field
  await page.fill("#login-password", "preview-pass-1");
  await page.fill("#login-confirm", "preview-pass-1");
  await page.click(".login-submit");
  await page.waitForSelector("#composer", { state: "visible", timeout: 15000 });
  await sleep(1000);

  const send = async (line) => {
    await page.fill("#input", line);
    await page.press("#input", "Enter");
    await sleep(700);
  };
  await send("look");
  await sleep(400);

  // --- five phone-layout checks (measured at 390x844) ---
  const report = { account: who, viewport: "390x844", checks: {} };

  const m1 = await page.evaluate(() => {
    const chips = document.querySelector("#chips");
    const map = document.querySelector("#map-panel");
    const c = chips.getBoundingClientRect();
    const mapVisible = map && !map.hidden && map.getBoundingClientRect().height > 0;
    let mapBeside = false;
    if (mapVisible) {
      const r = map.getBoundingClientRect();
      mapBeside = Math.abs(r.top - c.top) < 12 && r.left >= c.right - 8;
    }
    return { chipsWidth: Math.round(c.width), windowWidth: window.innerWidth, mapVisible, mapBeside };
  });
  report.checks["chips_full_width_map_not_beside"] = {
    measured: m1,
    // "full width" = the full content column (side padding allowed);
    // a map squeezed beside the chips would drop this well below 90%.
    pass: m1.chipsWidth >= m1.windowWidth * 0.9 && !m1.mapBeside,
  };

  const m2 = await page.evaluate(() => {
    const t = document.querySelector("#transcript");
    const chips = document.querySelector("#chips");
    const lines = t.querySelectorAll("p");
    const last = lines[lines.length - 1];
    if (!last) return { gap: null };
    const gap = Math.round(chips.getBoundingClientRect().top - last.getBoundingClientRect().bottom);
    return { gap };
  });
  report.checks["short_log_bottom_anchored_16px"] = { measured: m2, pass: m2.gap !== null && m2.gap <= 16 };

  const m4 = await page.evaluate(() => {
    const rows = ["#chips", "#chips-2"].map((sel) => {
      const el = document.querySelector(sel);
      if (!el) return null;
      const btn = el.querySelector("button");
      const unit = btn ? btn.getBoundingClientRect().height : 44;
      const h = el.getBoundingClientRect().height;
      return { rows: Math.round(h / unit), verticalScroll: el.scrollHeight > el.clientHeight + 2 };
    });
    return { rows };
  });
  report.checks["chips_max_2_rows_no_wrap"] = {
    measured: m4,
    pass: m4.rows.every((r) => r && r.rows <= 2 && !r.verticalScroll),
  };

  const m5 = await page.evaluate(() => {
    const c = document.querySelector("#composer").getBoundingClientRect();
    return { visible: c.height > 0 && c.top < window.innerHeight, height: Math.round(c.height) };
  });
  report.checks["composer_visible"] = { measured: m5, pass: m5.visible };

  // check 3: map toggle + state survives reload (account has a resume token)
  await page.click("#map-toggle");
  await sleep(400);
  const openAfterClick = await page.evaluate(() => !document.querySelector("#map-panel").hidden);
  await page.reload({ waitUntil: "domcontentloaded" });
  await page.waitForSelector("#composer", { state: "visible", timeout: 15000 });
  await sleep(900);
  const openAfterReload = await page.evaluate(() => !document.querySelector("#map-panel").hidden);
  report.checks["map_toggle_persists_reload"] = {
    measured: { openAfterClick, openAfterReload },
    pass: openAfterClick && openAfterReload,
  };
  if (openAfterReload) {
    await page.click("#map-toggle"); // close for the clean phone shot
    await sleep(400);
  }

  // --- reference images ---
  // Steer by #room-title before each shot (133): the old fixed 4×north
  // overshot Forum Square (landed on The Next Corner) and left the wide
  // shot off The Exchange. Same three output paths; report logic below
  // untouched.
  const roomTitle = async () => (await page.textContent("#room-title")).trim();
  const steer = async (dir, target, cap = 6) => {
    for (let i = 0; i < cap; i++) {
      const t = await roomTitle();
      if (t === target) return t;
      await send(`go ${dir}`);
    }
    const t = await roomTitle();
    if (t !== target) {
      throw new Error(`steer ${dir} for "${target}" missed after ${cap} moves (at "${t}")`);
    }
    return t;
  };

  const titles = {};
  // shot 1: fresh spawn is The Exchange (create.go sets Room "exchange");
  // no direction to steer, so frame only if the title already matches.
  titles["theme-390"] = await roomTitle();
  if (titles["theme-390"] !== "The Exchange") {
    throw new Error(`shot 1 expected "The Exchange", saw "${titles["theme-390"]}"`);
  }
  await page.screenshot({ path: path.join(OUT, "theme-390.png") }); // The Exchange, map closed
  titles["forum-390"] = await steer("north", "Forum Square"); // 3 norths from The Exchange, stop on match
  await sleep(500);
  await page.screenshot({ path: path.join(OUT, "forum-390.png") });

  await page.setViewportSize({ width: 1440, height: 900 });
  titles["theme-1440"] = await steer("south", "The Exchange"); // back down, cap 6
  await send("look");
  await sleep(500);
  await page.screenshot({ path: path.join(OUT, "theme-1440.png") });
  console.log("room titles by shot:", JSON.stringify(titles));

  report.allPass = Object.values(report.checks).every((c) => c.pass);
  await writeFile(path.join(OUT, "report.json"), JSON.stringify(report, null, 2) + "\n");
  console.log(JSON.stringify(report, null, 2));
  console.log("saved: theme-390.png, forum-390.png, theme-1440.png, report.json in " + OUT);

  await browser.close();
}

main().catch((e) => {
  console.error("screens failed:", e.message);
  process.exit(1);
});
