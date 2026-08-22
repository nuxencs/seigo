import { describe, expect, test } from "bun:test";
import { paginationRangeLabel } from "../src/lib/pagination";

describe("paginationRangeLabel", () => {
  test("shows an exact range", () => {
    expect(paginationRangeLabel({ offset: 50, limit: 50, total: 65 })).toBe("51-65 of 65");
  });

  test("describes an empty result", () => {
    expect(paginationRangeLabel({ offset: 0, limit: 50, total: 0 })).toBe("0 results");
  });
});
