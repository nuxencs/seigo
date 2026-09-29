export function oidcErrorMessage(code: string | null): string {
  switch (code) {
    case "denied": return "This identity cannot access seigo. Use the linked administrator account.";
    case "expired": return "The sign-in request expired or could not be verified. Start again.";
    case "canceled": return "Sign-in was canceled. You can try again.";
    case "unavailable": return "The identity provider could not complete sign-in. Try again shortly.";
    case "provider": return "The identity provider rejected the sign-in request. Check the client settings and registered callback URL.";
    default: return "";
  }
}
