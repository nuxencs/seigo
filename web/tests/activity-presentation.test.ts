import { describe, expect, test } from "bun:test";
import { plainActivityState } from "../src/lib/activity-presentation";

describe("plainActivityState", () => {
  test.each([
    ["completed", "Done"],
    ["degraded", "Problem"],
    ["blocked", "Needs attention"],
    ["observation", "Read"],
    ["write", "Synced"],
    ["failed", "Failed"],
    ["running", "Running"],
  ])("formats %s as sentence case", (state, expected) => {
    expect(plainActivityState(state)).toBe(expected);
  });
});
