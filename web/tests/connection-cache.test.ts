import { describe, expect, test } from "bun:test";
import type { Connection } from "../src/lib/api";
import { withLibraryEnabled } from "../src/lib/connection-cache";

const connection = {
  id: "connection-1",
  name: "Plex",
  libraries: [
    { id: "library-1", name: "Movies", enabled: true },
    { id: "library-2", name: "Shows", enabled: true },
  ],
} as Connection;

describe("withLibraryEnabled", () => {
  test("updates only the selected library without mutating cached data", () => {
    const current = { connections: [connection] };
    const updated = withLibraryEnabled(current, "connection-1", "library-1", false);

    expect(updated.connections[0].libraries.map((library) => library.enabled)).toEqual([false, true]);
    expect(current.connections[0].libraries.map((library) => library.enabled)).toEqual([true, true]);
  });

  test("keeps unrelated connections stable", () => {
    const other = { ...connection, id: "connection-2" };
    const updated = withLibraryEnabled({ connections: [connection, other] }, "connection-1", "library-1", false);

    expect(updated.connections[1]).toBe(other);
  });
});
