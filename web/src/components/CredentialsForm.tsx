import { useId, useState, type FormEvent } from "react";
import { Eye, EyeOff } from "lucide-react";

type CredentialsFormProps = {
  action: string;
  initialUsername?: string;
  confirmPassword?: boolean;
  busy: boolean;
  error: string;
  onSubmit: (username: string, password: string) => Promise<void>;
};

export function CredentialsForm({
  action,
  initialUsername = "operator",
  confirmPassword = false,
  busy,
  error,
  onSubmit,
}: CredentialsFormProps) {
  const errorID = useId();
  const usernameID = useId();
  const passwordID = useId();
  const confirmationID = useId();
  const [username, setUsername] = useState(initialUsername);
  const [password, setPassword] = useState("");
  const [confirmation, setConfirmation] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [localError, setLocalError] = useState("");

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setLocalError("");
    if (confirmPassword && password !== confirmation) {
      setLocalError("The passwords do not match.");
      return;
    }
    await onSubmit(username, password);
  }

  const visibleError = localError || error;

  return (
    <form className="credentials-form" onSubmit={submit} aria-describedby={visibleError ? errorID : undefined}>
      <div className="form-field">
        <label htmlFor={usernameID}>Operator name</label>
        <input
          autoComplete="username"
          id={usernameID}
          minLength={3}
          maxLength={64}
          required
          value={username}
          onChange={(event) => setUsername(event.target.value)}
        />
      </div>
      <div className="form-field">
        <label htmlFor={passwordID}>Password</label>
        <span className="password-field">
          <input
            autoComplete={confirmPassword ? "new-password" : "current-password"}
            id={passwordID}
            minLength={12}
            maxLength={1024}
            required
            type={showPassword ? "text" : "password"}
            value={password}
            onChange={(event) => setPassword(event.target.value)}
          />
          <button
            aria-label={showPassword ? "Hide password" : "Show password"}
            className="icon-button"
            onClick={() => setShowPassword((visible) => !visible)}
            type="button"
          >
            {showPassword ? <EyeOff aria-hidden="true" /> : <Eye aria-hidden="true" />}
          </button>
        </span>
        {confirmPassword && <small>At least 12 characters</small>}
      </div>
      {confirmPassword && (
        <div className="form-field">
          <label htmlFor={confirmationID}>Confirm password</label>
          <input
            autoComplete="new-password"
            id={confirmationID}
            minLength={12}
            maxLength={1024}
            required
            type={showPassword ? "text" : "password"}
            value={confirmation}
            onChange={(event) => setConfirmation(event.target.value)}
          />
        </div>
      )}
      {visibleError && (
        <p className="form-error" id={errorID} role="alert">
          {visibleError}
        </p>
      )}
      <button className="button button--primary button--wide" disabled={busy} type="submit">
        {busy ? "Working…" : action}
      </button>
    </form>
  );
}
