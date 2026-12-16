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

// UpkeepLogEntry mirrors daemon.UpkeepLogEntry.
export interface UpkeepLogEntry {
  at: string;
  area?: string;
  scan: string;
  event: string;
  key?: string;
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
  if (r.fixFailed) parts.push(`${r.fixFailed} fix failed`);
  return `${r.area}: ${parts.join(" · ")}`;
}

const RECORD_TITLE =
  "Each ticket counts once by its outcome. Not needed: the finding was gone, or there was nothing to land. " +
  "Rejected: closed without a fix, judged wrong or not worth it. Fix failed: a fix failed or could not prove itself at least once.";

// entryText says what one log entry records.
export function entryText(e: UpkeepLogEntry): string {
  const key = e.key ?? "";
  const detail = e.detail ?? "";
  switch (e.event) {
    case "run":
      return `${e.scan} ran: ${detail || "full sweep"}`;
    case "filed":
      return `${key} filed: ${e.identity ?? ""}${detail ? ` (${detail})` : ""}`;
    case "fixed":
      return `${key} fixed${detail ? ` on ${detail}` : ""}, in review`;
    case "review-passed":
      return `${key} review passed`;
    case "review-failed":
      return `${key} review failed${detail ? `: ${detail}` : ""}`;
    case "fix-failed":
      return `${key} fix failed${detail ? `: ${detail}` : ""}`;
    case "no-fix":
      return `${key} needs no fix${detail ? `: ${detail}` : ""}`;
    case "merged":
      return `${key} merged`;
    case "deploy-failed":
      return `${key} deploy failed`;
    case "closed":
      return `${key} closed`;
    default:
      return `${key} ${e.event}`.trim();
  }
}

// upkeepHTML is the log section under the pane's three rows. Empty when the
// daemon sent no log, so a project that never ran a scan shows nothing new.
export function upkeepHTML(view: UpkeepView | undefined, nowMs: number): string {
  if (!view || (!view.areas?.length && !view.log?.length)) return "";
  const records = (view.areas ?? [])
    .map((r) => `<span class="upkeep-record" title="${esc(RECORD_TITLE)}">${esc(recordText(r))}</span>`)
    .join("");
  const entries = (view.log ?? [])
    .map((e) => {
      const when = sinceText(e.at, nowMs);
      const area = e.area ? `<span class="upkeep-area">${esc(e.area)}</span>` : "";
      const title = e.event === "merged" && e.detail ? ` title="${esc(e.detail)}"` : "";
      return `<li class="upkeep-entry upkeep-${esc(e.event)}"${title}><span class="upkeep-when">${esc(when)}</span>${area}<span class="upkeep-what">${esc(entryText(e))}</span></li>`;
    })
    .join("");
  return (
    `<section class="column upkeep-log">` +
    `<div class="column-header"><span>Upkeep log</span><span class="upkeep-records">${records}</span></div>` +
    `<ol class="column-body upkeep-entries">${entries}</ol>` +
    `</section>`
  );
}
