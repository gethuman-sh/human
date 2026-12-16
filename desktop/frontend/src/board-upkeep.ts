// Pure seam for the Bugs pane's upkeep log: each area's record of what became
// of the tickets the scans filed, and the newest entries of the log. DOM-free
// so it is unit-testable; renderBugs() injects the returned markup.

import { sinceText } from "./board-queue.js";

// UpkeepAreaRecord mirrors daemon.UpkeepAreaRecord.
export interface UpkeepAreaRecord {
  area: string;
  filed: number;
  merged: number;
  notNeeded: number;
  rejected: number;
  fixFailed: number;
  open: number;
}

// UpkeepLogEntry mirrors daemon.UpkeepLogEntry. text is what happened in
// plain words, composed by the daemon; title names the ticket it happened to.
export interface UpkeepLogEntry {
  at: string;
  area?: string;
  scan: string;
  event: string;
  text?: string;
  key?: string;
  title?: string;
  identity?: string;
  detail?: string;
}

// UpkeepView mirrors daemon.UpkeepView.
export interface UpkeepView {
  areas?: UpkeepAreaRecord[];
  log?: UpkeepLogEntry[];
}

function esc(s: string): string {
  return s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
}

// recordText is one area's record in words. Counts that are zero are left out,
// except filed, so a quiet area still says it filed nothing that went wrong.
export function recordText(r: UpkeepAreaRecord): string {
  const parts = [`${r.filed} filed`];
  if (r.merged) parts.push(`${r.merged} merged`);
  if (r.open) parts.push(`${r.open} open`);
  if (r.notNeeded) parts.push(`${r.notNeeded} not needed`);
  if (r.rejected) parts.push(`${r.rejected} rejected`);
  if (r.fixFailed) parts.push(`${r.fixFailed} with a failed fix`);
  return `${capitalize(r.area)}: ${parts.join(" · ")}`;
}

function capitalize(s: string): string {
  return s ? s[0].toUpperCase() + s.slice(1) : s;
}

const RECORD_TITLE =
  "Each ticket counts once by its outcome. Not needed: the problem was already gone, or there was nothing to apply. " +
  "Rejected: closed without a fix. With a failed fix: a fix failed at least once, whatever happened next.";

// hoverText is the detail behind a line, for a reader who wants it: the
// finding's identity and, for a merge, the pull request.
function hoverText(e: UpkeepLogEntry): string {
  const parts: string[] = [];
  if (e.identity) parts.push(e.identity);
  if (e.event === "merged" && e.detail) parts.push(e.detail);
  return parts.join("\n");
}

// upkeepHTML is the log section under the pane's three rows. Empty when the
// daemon sent no log, so a project that never ran a scan shows nothing new.
// Each line reads: when, area, what happened, and the ticket it happened to.
export function upkeepHTML(view: UpkeepView | undefined, nowMs: number): string {
  if (!view || (!view.areas?.length && !view.log?.length)) return "";
  const records = (view.areas ?? [])
    .map((r) => `<span class="upkeep-record" title="${esc(RECORD_TITLE)}">${esc(recordText(r))}</span>`)
    .join("");
  const entries = (view.log ?? [])
    .map((e) => {
      const when = sinceText(e.at, nowMs);
      const area = `<span class="upkeep-area">${esc(e.area ?? "")}</span>`;
      const ticket = e.key
        ? `<span class="upkeep-ticket"><span class="upkeep-key">${esc(e.key)}</span> ${esc(e.title ?? "")}</span>`
        : "";
      const hover = hoverText(e);
      const title = hover ? ` title="${esc(hover)}"` : "";
      return (
        `<li class="upkeep-entry upkeep-${esc(e.event)}"${title}>` +
        `<span class="upkeep-when">${esc(when)}</span>${area}` +
        `<span class="upkeep-what">${esc(e.text || e.event)}</span>${ticket}</li>`
      );
    })
    .join("");
  return (
    `<section class="column upkeep-log">` +
    `<div class="column-header"><span>Upkeep log</span><span class="upkeep-records">${records}</span></div>` +
    `<ol class="column-body upkeep-entries">${entries}</ol>` +
    `</section>`
  );
}
