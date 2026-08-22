import { useForm } from "@tanstack/react-form";
import { Eye, EyeOff } from "lucide-react";
import { useId, useState } from "react";
import { StatefulButton } from "./StatefulButton";
import { WorkingIcon } from "./WorkingIcon";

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
  const [showPassword, setShowPassword] = useState(false);
  const form = useForm({
    defaultValues: { username: initialUsername, password: "", confirmation: "" },
    onSubmit: async ({ value }) => onSubmit(value.username, value.password),
  });

  return (
    <form className="credentials-form" onSubmit={(event) => { event.preventDefault(); event.stopPropagation(); void form.handleSubmit(); }} aria-describedby={error ? errorID : undefined}>
      <form.Field name="username" validators={{ onChange: ({ value }) => value.trim().length < 3 ? "Use at least 3 characters." : undefined }}>
        {(field) => <label><span>Username</span><input autoComplete="username" maxLength={64} onBlur={field.handleBlur} onChange={(event) => field.handleChange(event.target.value)} required value={field.state.value} />{field.state.meta.errors[0] && <small className="field-error">{String(field.state.meta.errors[0])}</small>}</label>}
      </form.Field>
      <form.Field name="password" validators={{ onChange: ({ value }) => value.length < 12 ? "Use at least 12 characters." : undefined }}>
        {(field) => <label><span>Password</span><span className="password-field"><input aria-label="Password" autoComplete={confirmPassword ? "new-password" : "current-password"} maxLength={1024} onBlur={field.handleBlur} onChange={(event) => field.handleChange(event.target.value)} required type={showPassword ? "text" : "password"} value={field.state.value} /><StatefulButton active={showPassword} activeContent={<EyeOff aria-hidden="true" />} aria-label={showPassword ? "Hide password" : "Show password"} className="icon-button" idleContent={<Eye aria-hidden="true" />} onClick={() => setShowPassword((visible) => !visible)} type="button" /></span>{field.state.meta.errors[0] && <small className="field-error">{String(field.state.meta.errors[0])}</small>}</label>}
      </form.Field>
      {confirmPassword && (
        <form.Field name="confirmation" validators={{ onChangeListenTo: ["password"], onChange: ({ value, fieldApi }) => value !== fieldApi.form.getFieldValue("password") ? "Passwords do not match." : undefined }}>
          {(field) => <label><span>Confirm password</span><input aria-label="Confirm password" autoComplete="new-password" maxLength={1024} onBlur={field.handleBlur} onChange={(event) => field.handleChange(event.target.value)} required type={showPassword ? "text" : "password"} value={field.state.value} />{field.state.meta.errors[0] && <small className="field-error">{String(field.state.meta.errors[0])}</small>}</label>}
        </form.Field>
      )}
      {error && <p className="form-error" id={errorID} role="alert">{error}</p>}
      <form.Subscribe selector={(state) => [state.canSubmit, state.isSubmitting]}>
        {([canSubmit, isSubmitting]) => <StatefulButton active={busy || isSubmitting} activeContent={<><WorkingIcon active /> Working...</>} className="button button--primary button--wide" disabled={busy || !canSubmit || isSubmitting} idleContent={action} type="submit" />}
      </form.Subscribe>
    </form>
  );
}
