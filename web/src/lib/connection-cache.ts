import type { Connection } from "./api";

export type ConnectionsCache = { connections: Connection[] };

export function withLibraryEnabled(
  current: ConnectionsCache,
  connectionID: string,
  libraryID: string,
  enabled: boolean,
): ConnectionsCache {
  return {
    connections: current.connections.map((connection) => connection.id !== connectionID ? connection : {
      ...connection,
      libraries: connection.libraries.map((library) => library.id === libraryID ? { ...library, enabled } : library),
    }),
  };
}
