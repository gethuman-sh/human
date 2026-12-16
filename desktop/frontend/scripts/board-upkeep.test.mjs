import { test } from "node:test";
import assert from "node:assert/strict";
import { upkeepHTML, recordText } from "../build/board-upkeep.js";

const now = Date.parse("2026-12-16T12:00:00Z");

test("no log sent means no section, so an unscanned project's pane is unchanged", () => {
  assert.equal(upkeepHTML(undefined, now), "");
  assert.equal(upkeepHTML({}, now), "");
  assert.equal(upkeepHTML({ areas: [], log: [] }, now), "");
});

test("an area's record reads as a sentence and leaves out the counts that are zero", () => {
  assert.equal(
    recordText({ area: "bugs", filed: 4, merged: 1, notNeeded: 0, rejected: 2, fixFailed: 1, open: 1 }),
    "Bugs: 4 filed · 1 merged · 1 open · 2 rejected · 1 with a failed fix",
  );
  assert.equal(
    recordText({ area: "performance", filed: 0, merged: 0, notNeeded: 0, rejected: 0, fixFailed: 0, open: 0 }),
    "Performance: 0 filed",
  );
});

test("a line says when, where, what happened and to which ticket; the detail is on hover", () => {
  const html = upkeepHTML(
    {
      areas: [{ area: "architecture", filed: 2, merged: 1, notNeeded: 0, rejected: 0, fixFailed: 0, open: 1 }],
      log: [
        {
          at: "2026-12-16T11:00:00Z", area: "architecture", scan: "gardening", event: "merged", text: "Fix merged",
          key: "SC-1", title: "Move retries into one <helper>", identity: "retry::internal/jira::uneven architecture", detail: "https://pr/1",
        },
        { at: "2026-12-16T10:00:00Z", area: "bugs", scan: "findbugs", event: "run", text: "Bug scan: checked the whole codebase" },
      ],
    },
    now,
  );
  assert.match(html, /Architecture: 2 filed · 1 merged · 1 open/);
  assert.match(
    html,
    /<span class="upkeep-when">1h ago<\/span><span class="upkeep-area">architecture<\/span><span class="upkeep-what">Fix merged<\/span><span class="upkeep-ticket"><span class="upkeep-key">SC-1<\/span> Move retries into one &lt;helper&gt;<\/span>/,
  );
  assert.match(html, /title="retry::internal\/jira::uneven architecture\nhttps:\/\/pr\/1"/);
  assert.match(html, /<span class="upkeep-what">Bug scan: checked the whole codebase<\/span><\/li>/, "a run line names no ticket");
  assert.doesNotMatch(html, /<helper>/);
});

test("an entry without words from the daemon still shows its event", () => {
  const html = upkeepHTML({ log: [{ at: "2026-12-16T11:00:00Z", scan: "findbugs", event: "merged", key: "SC-1" }] }, now);
  assert.match(html, /<span class="upkeep-what">merged<\/span>/);
});
