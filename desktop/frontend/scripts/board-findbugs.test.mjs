import { test } from "node:test";
import assert from "node:assert/strict";
import { bugsHeaderHTML, securityHeaderHTML, gardeningHeaderHTML } from "../build/board-findbugs.js";

// 1087: when no sweep is running the header offers the Findbugs button (and the
// neutral quick-add + count still follow), never the hunting spinner.
test("idle header renders the Findbugs button, no hunting spinner", () => {
  const html = bugsHeaderHTML(false, 3);
  assert.match(html, /class="findbugs-btn"/);
  assert.doesNotMatch(html, /class="findbugs-hunting"/);
  assert.match(html, /class="add-card"/);
  assert.match(html, /class="column-count">3</);
});

// 1087: while a sweep runs the button is replaced by a spinner + "hunting…"
// label so the pane shows the hunt is in progress.
test("hunting header renders the spinner label, no Findbugs button", () => {
  const html = bugsHeaderHTML(true, 0);
  assert.match(html, /class="findbugs-hunting"/);
  assert.match(html, /class="spinner"/);
  assert.match(html, /hunting…/);
  assert.doesNotMatch(html, /class="findbugs-btn"/);
  assert.match(html, /class="column-count">0</);
});

// The Security header mirrors the Bugs header: an idle Find Security button that
// launches the human-security scan, swapped for a scanning spinner while a sweep
// runs, with the neutral quick-add and count always following the title.
test("idle security header renders the Find Security button, no spinner", () => {
  const html = securityHeaderHTML(false, 2);
  assert.match(html, /<span>Security<\/span>/);
  assert.match(html, /class="findsecurity-btn"/);
  assert.doesNotMatch(html, /class="findsecurity-hunting"/);
  assert.match(html, /class="add-card"/);
  assert.match(html, /class="column-count">2</);
});

test("scanning security header renders the spinner label, no button", () => {
  const html = securityHeaderHTML(true, 0);
  assert.match(html, /class="findsecurity-hunting"/);
  assert.match(html, /class="spinner"/);
  assert.match(html, /scanning…/);
  assert.doesNotMatch(html, /class="findsecurity-btn"/);
  assert.match(html, /class="column-count">0</);
});

// SC-1638: the Gardening header has no sweep control or quick-add — it shows only the
// title and a count, never a sweep control or a quick-add button.
test("gardening header renders title and count, no sweep or quick-add", () => {
  const html = gardeningHeaderHTML(0);
  assert.match(html, /<span>Gardening<\/span>/);
  assert.match(html, /class="column-count">0</);
  assert.doesNotMatch(html, /class="add-card"/);
  assert.doesNotMatch(html, /findbugs-btn/);
  assert.doesNotMatch(html, /findsecurity-btn/);
});

// The scheduled scans that file into a row show in its header: interval, last
// start and next start. A row whose scans are not scheduled shows nothing.
test("scheduleHTML names interval, last run and next run of the row's scans", async () => {
  const { scheduleHTML } = await import("../build/board-findbugs.js");
  const now = Date.parse("2026-12-16T09:00:00Z");
  const statuses = [
    { scan: "deps", every: "daily", lastRun: "2026-12-16T06:00:00Z", nextRun: "2026-12-17T06:00:00Z" },
    { scan: "gardening", every: "weekly" },
    { scan: "findbugs", every: "12h", lastRun: "2026-12-15T09:00:00Z", nextRun: "2026-12-15T21:00:00Z" },
  ];
  const gardening = scheduleHTML(statuses, ["gardening", "deps"], now);
  assert.match(gardening, /class="scan-schedule"/);
  assert.match(gardening, /deps daily · ran 3h ago · next in 21h/);
  assert.match(gardening, /gardening weekly · never ran · due now/);
  assert.match(scheduleHTML(statuses, ["findbugs"], now), /findbugs 12h · ran 1d ago · due now/);
  assert.equal(scheduleHTML(statuses, ["security"], now), "");
  assert.equal(scheduleHTML(undefined, ["security"], now), "");
});

test("headers carry the schedule line after the title", async () => {
  const { bugsHeaderHTML, gardeningHeaderHTML } = await import("../build/board-findbugs.js");
  const line = `<span class="scan-schedule">findbugs daily</span>`;
  assert.match(bugsHeaderHTML(false, 1, line), /<span>Bugs<\/span><span class="scan-schedule">/);
  assert.match(gardeningHeaderHTML(2, line), /<span>Gardening<\/span><span class="scan-schedule">/);
  assert.doesNotMatch(bugsHeaderHTML(false, 1), /scan-schedule/);
});

test("dependency and gardening tickets belong in the Gardening row", async () => {
  const { isUpkeepScan } = await import("../build/board-findbugs.js");
  assert.equal(isUpkeepScan("deps"), true);
  assert.equal(isUpkeepScan("gardening"), true);
  assert.equal(isUpkeepScan("findbugs"), false);
  assert.equal(isUpkeepScan(undefined), false);
});
