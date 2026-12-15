// Bug finding mode: the rail loses the feature views, a window sitting on one
// of them lands on the Bugs pane, and the header names the mode.
import { test } from "node:test";
import assert from "node:assert/strict";

import { FEATURE_VIEWS, viewHidden, landingView, boardTitle } from "../build/board-mode.js";

test("the mode hides the workflow board and the Features view", () => {
  assert.deepEqual([...FEATURE_VIEWS].sort(), ["board", "features"]);
  assert.equal(viewHidden("board", true), true);
  assert.equal(viewHidden("features", true), true);
});

// Settings must survive the mode: it is the only way to switch it off again.
test("the mode keeps Bugs, Settings and the operational views", () => {
  for (const view of ["bugs", "settings", "agents", "stats", "mockups"]) {
    assert.equal(viewHidden(view, true), false, `${view} must stay visible`);
  }
});

test("without the mode nothing is hidden", () => {
  for (const view of ["board", "features", "bugs", "settings"]) {
    assert.equal(viewHidden(view, false), false, `${view} must be visible`);
  }
});

test("a window on a hidden view lands on the Bugs pane", () => {
  assert.equal(landingView("board", true), "bugs");
  assert.equal(landingView("features", true), "bugs");
});

// Turning the mode on from Settings must not move the person out of Settings,
// and turning it off must not move anyone anywhere.
test("a window on a visible view stays where it is", () => {
  assert.equal(landingView("settings", true), "settings");
  assert.equal(landingView("bugs", true), "bugs");
  assert.equal(landingView("board", false), "board");
  assert.equal(landingView("settings", false), "settings");
});

test("the header names the mode", () => {
  assert.equal(boardTitle("cli", true), "human — bug finding · cli");
  assert.equal(boardTitle("", true), "human — bug finding");
  assert.equal(boardTitle("cli", false), "human — workflow board · cli");
  assert.equal(boardTitle("", false), "human — workflow board");
});
