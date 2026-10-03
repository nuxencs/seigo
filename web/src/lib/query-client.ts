import { MutationCache, QueryCache, QueryClient } from "@tanstack/react-query";
import { ApiError } from "./api";
import { clearSession } from "./session-cache";

// The API sends this code only when the session cookie is missing, expired, or revoked.
function isExpiredSession(error: unknown) {
  return error instanceof ApiError && error.status === 401 && error.code === "authentication_required";
}

export function createQueryClient() {
  const signOutIfExpired = (error: unknown) => {
    if (isExpiredSession(error)) void clearSession(queryClient);
  };
  const queryClient: QueryClient = new QueryClient({
    queryCache: new QueryCache({ onError: signOutIfExpired }),
    mutationCache: new MutationCache({ onError: signOutIfExpired }),
    defaultOptions: {
      queries: {
        refetchOnWindowFocus: true,
        retry: (failureCount, error) => !isExpiredSession(error) && failureCount < 1,
        staleTime: 15_000,
      },
    },
  });
  return queryClient;
}
