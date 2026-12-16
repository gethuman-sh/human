// Pure seam for the Bugs pane header so its Findbugs control is unit-testable
// without a DOM (mirrors board-detail.ts / board-queue.ts). renderBugs() injects
// the returned HTML and wires the click; this module owns only the markup.

import { sinceText } from "./board-queue.js";

// ScanStatus mirrors daemon.ScanStatus: one scheduled scan's interval and runs,
// as the daemon's board route reports them.
export interface ScanStatus {
  scan: string;
  every: string;
  lastRun?: string;
  nextRun?: string;
}

// The scans that file into each row. Dependency upgrades and gardening
// findings are upkeep rather than defects, so they share the Gardening row.
export const BUGS_ROW_SCANS = ["findbugs"];
export const SECURITY_ROW_SCANS = ["security"];
export const GARDENING_ROW_SCANS = ["gardening", "deps"];

// isUpkeepScan reports a ticket filed by a scan whose tickets belong in the
// Gardening row, even though they are filed bug-typed.
export function isUpkeepScan(scan: string | undefined): boolean {
  return !!scan && GARDENING_ROW_SCANS.includes(scan);
}

// nextRunText says when a scan is next due. A scan that never ran, or whose
// time has passed, is due now: the scheduler starts it within minutes.
export function nextRunText(at: string | undefined, nowMs: number): string {
  const t = at ? Date.parse(at) : NaN;
  if (Number.isNaN(t) || t <= nowMs) return "due now";
  const mins = Math.ceil((t - nowMs) / 60000);
  if (mins < 60) return `next in ${mins}m`;
  const hours = Math.floor(mins / 60);
  if (hours < 24) return `next in ${hours}h`;
  return `next in ${Math.floor(hours / 24)}d`;
}

// scheduleHTML is the muted line a row header carries for the scheduled scans
// that file into it: interval, last start and next start. Empty when none of
// the row's scans is scheduled, so an unscheduled project's headers are
// unchanged.
export function scheduleHTML(statuses: ScanStatus[] | undefined, scans: string[], nowMs: number): string {
  const lines = (statuses ?? [])
    .filter((s) => scans.includes(s.scan))
    .map((s) => {
      const ran = sinceText(s.lastRun, nowMs);
      return [`${s.scan} ${s.every}`, ran ? `ran ${ran}` : "never ran", nextRunText(s.nextRun, nowMs)].join(" · ");
    });
  if (lines.length === 0) return "";
  const text = escapeText(lines.join("; "));
  return `<span class="scan-schedule" title="Scheduled in .humanconfig (scans:)">${text}</span>`;
}

function escapeText(s: string): string {
  return s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
}

// bugsHeaderHTML builds the Bugs column header. When a sweep is running it shows
// a spinner + "hunting…" label; otherwise it offers the Findbugs button that
// launches a project-wide sweep. The neutral "+" quick-add and the count always
// follow, so the two controls sit together to the right of the title.
export function bugsHeaderHTML(hunting: boolean, count: number, schedule = ""): string {
  const action = hunting
    ? `<span class="findbugs-hunting" title="A bug hunt is in progress…"><span class="spinner"></span> hunting…</span>`
    : `<button class="findbugs-btn" title="Sweep the project for bugs">Findbugs</button>`;
  return (
    `<div class="column-header"><span>Bugs</span>` +
    schedule +
    action +
    `<button class="add-card" title="File a bug">+</button>` +
    `<span class="column-count">${count}</span></div>`
  );
}

// securityHeaderHTML builds the Security half's header — the counterpart to
// bugsHeaderHTML. When a sweep is running it shows a spinner + "scanning…";
// otherwise it offers the Find Security button that launches the project-wide
// human-security scan. The neutral "+" quick-add and the count always follow.
export function securityHeaderHTML(hunting: boolean, count: number, schedule = ""): string {
  const action = hunting
    ? `<span class="findsecurity-hunting" title="A security scan is in progress…"><span class="spinner"></span> scanning…</span>`
    : `<button class="findsecurity-btn" title="Scan the project for vulnerabilities">Find Security</button>`;
  return (
    `<div class="column-header"><span>Security</span>` +
    schedule +
    action +
    `<button class="add-card" title="File a security issue">+</button>` +
    `<span class="column-count">${count}</span></div>`
  );
}

// gardeningHeaderHTML builds the Gardening row's header. Unlike the Bugs and
// Security headers it carries no sweep control and no quick-add (SC-1638): its
// tickets come from the scheduled gardening and dependency runs, so the header
// shows only the title, their schedule and the count. Kept here beside its
// siblings so the three row headers share one pure, DOM-free seam.
export function gardeningHeaderHTML(count: number, schedule = ""): string {
  return (
    `<div class="column-header"><span>Gardening</span>` +
    schedule +
    `<span class="column-count">${count}</span></div>`
  );
}
