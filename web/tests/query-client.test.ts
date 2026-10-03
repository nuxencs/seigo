import { describe, expect, test } from "bun:test";
import { ApiError, type Bootstrap } from "../src/lib/api";
import { createQueryClient } from "../src/lib/query-client";

const authenticated: Bootstrap = { setup_required: false, authenticated: true, username: "admin" };
const expired = new ApiError(401, { code: "authentication_required", message: "The session is missing or expired." });

describe("createQueryClient", () => {
  test("signs out when a query finds the session expired", async () => {
    const queryClient = createQueryClient();
    queryClient.setQueryData(["bootstrap"], authenticated);
    queryClient.setQueryData(["overview"], { people: ["Private name"] });
    let attempts = 0;

    await queryClient.fetchQuery({ queryKey: ["activity"], queryFn: () => { attempts += 1; throw expired; } }).catch(() => undefined);
    await Bun.sleep(0);

    expect(attempts).toBe(1);
    expect(queryClient.getQueryData<Bootstrap>(["bootstrap"])?.authenticated).toBe(false);
    expect(queryClient.getQueryData(["overview"])).toBeUndefined();
  });

  test("signs out when a mutation finds the session expired", async () => {
    const queryClient = createQueryClient();
    queryClient.setQueryData(["bootstrap"], authenticated);
    const mutation = queryClient.getMutationCache().build(queryClient, { mutationFn: () => Promise.reject(expired) });

    await mutation.execute(undefined).catch(() => undefined);
    await Bun.sleep(0);

    expect(queryClient.getQueryData<Bootstrap>(["bootstrap"])?.authenticated).toBe(false);
  });

  test("keeps the session for other failures, including a rejected password", async () => {
    const queryClient = createQueryClient();
    queryClient.setQueryData(["bootstrap"], authenticated);
    const rejected = new ApiError(401, { code: "invalid_credentials", message: "The username or password is incorrect." });
    const mutation = queryClient.getMutationCache().build(queryClient, { mutationFn: () => Promise.reject(rejected) });

    await mutation.execute(undefined).catch(() => undefined);
    await queryClient.fetchQuery({ queryKey: ["overview"], queryFn: () => Promise.reject(new ApiError(500, { code: "internal_error", message: "failed" })), retry: false }).catch(() => undefined);
    await Bun.sleep(0);

    expect(queryClient.getQueryData<Bootstrap>(["bootstrap"])).toEqual(authenticated);
  });
});
