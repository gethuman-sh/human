import { test } from "node:test";
import assert from "node:assert/strict";
import { upkeepHTML, recordText, entryText } from "../build/board-upkeep.js";

const now = Date.parse("2026-12-16T12:00:00Z");

test("no log sent means no section, so an unscanned project's pane is unchanged", () => {
  assert.equal(upkeepHTML(undefined, now), "");
  assert.equal(upkeepHTML({}, now), "");
  assert.equal(upkeepHTML({ areas: [], log: [] }, now), "");
});

test("an area's record leaves out the counts that are zero, but always says what it filed", () => {
  assert.equal(
    recordText({ area: "bugs", filed: 4, merged: 1, notNeeded: 0, rejected: 2, fixFailed: 1, open: 1 }),
    "bugs: 4 filed · 1 merged · 1 open · 2 rejected · 1 fix failed",
  );
  assert.equal(
    recordText({ area: "performance", filed: 0, merged: 0, notNeeded: 0, rejected: 0, fixFailed: 0, open: 0 }),
    "performance: 0 filed",
  );
});

test("each entry says what happened in words", () => {
  assert.equal(entryText({ at: "", scan: "findbugs", event: "run", detail: "changes since 0123456789ab" }), "findbugs ran: changes since 0123456789ab");
  assert.equal(entryText({ at: "", scan: "gardening", event: "filed", key: "SC-1", identity: "board::n+1 call", detail: "regression of SC-0" }), "SC-1 filed: board::n+1 call (regression of SC-0)");
  assert.equal(entryText({ at: "", scan: "gardening", event: "fixed", key: "SC-1", detail: "refactor/sc-1" }), "SC-1 fixed on refactor/sc-1, in review");
  assert.equal(entryText({ at: "", scan: "gardening", event: "fix-failed", key: "SC-1", detail: "exhausted-fix-rounds" }), "SC-1 fix failed: exhausted-fix-rounds");
  assert.equal(entryText({ at: "", scan: "findbugs", event: "no-fix", key: "SC-2", detail: "not-a-bug" }), "SC-2 needs no fix: not-a-bug");
  assert.equal(entryText({ at: "", scan: "deps", event: "merged", key: "SC-3", detail: "https://pr/3" }), "SC-3 merged");
  assert.equal(entryText({ at: "", scan: "deps", event: "closed", key: "SC-3" }), "SC-3 closed");
  assert.equal(entryText({ at: "", scan: "deps", event: "something-new", key: "SC-3" }), "SC-3 something-new", "an event this build does not know still shows");
});

test("the section carries the records and the entries, escaped, with their age and area", () => {
  const html = upkeepHTML(
    {
      areas: [{ area: "architecture", filed: 2, merged: 1, notNeeded: 0, rejected: 0, fixFailed: 0, open: 1 }],
      log: [
        { at: "2026-12-16T11:00:00Z", area: "architecture", scan: "gardening", event: "merged", key: "SC-1", detail: "https://pr/<1>" },
        { at: "2026-12-16T10:00:00Z", scan: "gardening", event: "filed", key: "SC-2", identity: "<script>" },
      ],
    },
    now,
  );
  assert.match(html, /class="column upkeep-log"/);
  assert.match(html, /architecture: 2 filed · 1 merged · 1 open/);
  assert.match(html, /<span class="upkeep-when">1h ago<\/span><span class="upkeep-area">architecture<\/span>/);
  assert.match(html, /title="https:\/\/pr\/&lt;1&gt;"/, "a merge shows its pull request on hover");
  assert.match(html, /&lt;script&gt;/);
  assert.doesNotMatch(html, /<script>/);
  assert.match(html, /class="upkeep-entry upkeep-filed"/);
});
