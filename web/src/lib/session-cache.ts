import type { QueryClient } from "@tanstack/react-query";
import type { Bootstrap } from "./api";

export async function clearSession(queryClient: QueryClient) {
  await queryClient.cancelQueries();
  // Keep the observed bootstrap query so the mounted app sees the signed-out state.
  queryClient.setQueryData<Bootstrap>(["bootstrap"], (current) => ({
    ...(current?.login_methods ? { login_methods: current.login_methods } : {}),
    setup_required: false,
    authenticated: false,
    username: "",
  }));
  queryClient.removeQueries({ predicate: (query) => query.queryKey[0] !== "bootstrap" });
  queryClient.getMutationCache().clear();
}
