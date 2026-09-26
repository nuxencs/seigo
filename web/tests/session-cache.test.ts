import { afterEach, describe, expect, test } from "bun:test";
import { QueryClient, QueryObserver } from "@tanstack/react-query";
import type { Bootstrap } from "../src/lib/api";
import { clearSession } from "../src/lib/session-cache";

const queryClient = new QueryClient();
const authenticated: Bootstrap = { setup_required: false, authenticated: true, username: "admin" };

afterEach(() => queryClient.clear());

describe("clearSession", () => {
  test("updates the mounted login-state observer and removes private data", async () => {
    queryClient.setQueryData(["bootstrap"], authenticated);
    queryClient.setQueryData(["overview"], { people: ["Private name"] });
    const observer = new QueryObserver<Bootstrap>(queryClient, { queryKey: ["bootstrap"], enabled: false });
    const unsubscribe = observer.subscribe(() => {});

    try {
      await clearSession(queryClient);

      expect(observer.getCurrentResult().data).toEqual({ setup_required: false, authenticated: false, username: "" });
      expect(queryClient.getQueryData(["overview"])).toBeUndefined();

      queryClient.setQueryData(["bootstrap"], authenticated);
      expect(observer.getCurrentResult().data).toEqual(authenticated);
    } finally {
      unsubscribe();
    }
  });

  test("prevents an in-flight bootstrap request from restoring the old session", async () => {
    queryClient.setQueryData(["bootstrap"], authenticated);
    let finishRequest!: (value: Bootstrap) => void;
    const pending = queryClient.fetchQuery({
      queryKey: ["bootstrap"],
      queryFn: () => new Promise<Bootstrap>((resolve) => { finishRequest = resolve; }),
    }).catch(() => undefined);
    const observer = new QueryObserver<Bootstrap>(queryClient, { queryKey: ["bootstrap"], enabled: false });
    const unsubscribe = observer.subscribe(() => {});

    try {
      await clearSession(queryClient);
      finishRequest(authenticated);
      await pending;

      expect(observer.getCurrentResult().data?.authenticated).toBe(false);
      expect(queryClient.getQueryData<Bootstrap>(["bootstrap"])?.authenticated).toBe(false);
    } finally {
      unsubscribe();
    }
  });
});
