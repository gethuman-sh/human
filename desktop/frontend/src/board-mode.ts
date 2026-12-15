// Bug finding mode (.humanconfig ui.bug_finding_mode): the board is the Bugs
// pane alone, for a project that runs only the find-and-fix half of the
// pipeline. Pure, DOM-free seam so the rules are unit-testable (mirrors
// appearance.ts / board-findbugs.ts); board.ts applies what these return.

// The views that show feature work: the workflow board features move across,
// and the FEATURE.json map. Everything else stays — Settings above all, since
// it is where the mode is switched off again.
export const FEATURE_VIEWS: readonly string[] = ["board", "features"];

// viewHidden reports whether the mode takes a rail view away.
export function viewHidden(view: string, bugFindingMode: boolean): boolean {
  return bugFindingMode && FEATURE_VIEWS.includes(view);
}

// landingView is where the window belongs once the mode is applied: a view the
// mode hides gives way to the Bugs pane, any other view is left where it is so
// switching the mode from Settings does not yank the person out of Settings.
export function landingView(active: string, bugFindingMode: boolean): string {
  return viewHidden(active, bugFindingMode) ? "bugs" : active;
}

// boardTitle names the mode in the header, so a board without its workflow
// columns reads as a chosen mode rather than as lost work.
export function boardTitle(projectName: string, bugFindingMode: boolean): string {
  const base = bugFindingMode ? "human — bug finding" : "human — workflow board";
  return projectName ? `${base} · ${projectName}` : base;
}
