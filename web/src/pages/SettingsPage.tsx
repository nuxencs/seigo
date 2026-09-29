import { EmptyState } from "../components/EmptyState";
import { AuthenticationSettings } from "../components/AuthenticationSettings";
import { PageHeader } from "../components/PageHeader";
import { InlineMessage } from "../components/InlineMessage";
import { PanelHeader } from "../components/PanelHeader";
import { Toggle } from "../components/Toggle";
import { StatusLabel } from "../components/StatusLabel";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Bell, Clock3 } from "lucide-react";
import { useState, type FormEvent } from "react";
import { MotionPage } from "../components/MotionPage";
import { StatefulButton } from "../components/StatefulButton";
import { WorkingIcon } from "../components/WorkingIcon";
import { api, type AutomationView } from "../lib/api";
import { useToast } from "../lib/toast-context";

export function SettingsPage() {
  const queryClient = useQueryClient();
  const { pushToast } = useToast();
  const [pollMinutes, setPollMinutes] = useState<number | null>(null);
  const [fullCheckHours, setFullCheckHours] = useState<number | null>(null);
  const [notificationsEnabled, setNotificationsEnabled] = useState<boolean | null>(null);
  const [notificationURL, setNotificationURL] = useState("");
  const [failureThreshold, setFailureThreshold] = useState<number | null>(null);
  const automation = useQuery({ queryKey: ["automation"], queryFn: ({ signal }) => api.automation(signal), refetchInterval: 30_000 });

  const visiblePollMinutes = pollMinutes ?? (automation.data?.settings.poll_interval_seconds ?? 1800) / 60;
  const visibleFullCheckHours = fullCheckHours ?? (automation.data?.settings.reconcile_interval_seconds ?? 86_400) / 3600;
  const visibleNotificationsEnabled = notificationsEnabled ?? automation.data?.notifications.enabled ?? false;
  const visibleFailureThreshold = failureThreshold ?? automation.data?.notifications.failure_threshold ?? 3;

  const updateView = (updater: (current: AutomationView) => AutomationView) => queryClient.setQueryData<AutomationView>(["automation"], (current) => current ? updater(current) : current);
  const saveSchedule = useMutation({
    mutationFn: api.updateAutomationSettings,
    onSuccess: (settings) => { updateView((current) => ({ ...current, settings })); pushToast("Sync schedule saved."); },
    onError: (error) => pushToast(error.message, { tone: "error" }),
  });
  const saveNotifications = useMutation({
    mutationFn: api.updateNotificationSettings,
    onSuccess: (notifications) => { updateView((current) => ({ ...current, notifications })); setNotificationURL(""); pushToast(notifications.enabled ? "Problem notifications enabled." : "Problem notifications disabled."); },
    onError: (error) => pushToast(error.message, { tone: "error" }),
  });
  const error = automation.error?.message || "";

  function submitSchedule(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    saveSchedule.mutate({ poll_interval_seconds: Math.round(visiblePollMinutes * 60), reconcile_interval_seconds: Math.round(visibleFullCheckHours * 3600) });
  }

  function submitNotifications(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    saveNotifications.mutate({ enabled: visibleNotificationsEnabled, webhook_url: notificationURL, clear_webhook_url: false, failure_threshold: visibleFailureThreshold });
  }

  return (
    <MotionPage>
        <PageHeader title="Settings" description="Defaults work for most home media stacks." />
        {error && <InlineMessage tone="error">{error}</InlineMessage>}

        <div className="settings-grid">
          <section className="panel settings-panel" aria-labelledby="schedule-title">
            <PanelHeader id="schedule-title" title={<><Clock3 aria-hidden="true" /> Sync schedule</>} />
            <form className="stack-form" onSubmit={submitSchedule}>
              <label><span>Check for changes every</span><div className="unit-input"><input max={1440} min={30} onChange={(event) => setPollMinutes(event.target.valueAsNumber)} required step={5} type="number" value={visiblePollMinutes} /><span>minutes</span></div><small>Default: 30 minutes. Range: 30 minutes to 24 hours.</small></label>
              <label><span>Refresh servers and scan everything every</span><div className="unit-input"><input max={168} min={0.25} onChange={(event) => setFullCheckHours(event.target.valueAsNumber)} required step={0.25} type="number" value={visibleFullCheckHours} /><span>hours</span></div><small>Default: 24 hours. Range: 15 minutes to 7 days.</small></label>
              <StatefulButton active={saveSchedule.isPending} activeContent={<><WorkingIcon active /> Saving...</>} variant="primary" disabled={saveSchedule.isPending} idleContent="Save schedule" type="submit" />
            </form>
          </section>

          <section className="panel settings-panel" aria-labelledby="notifications-title">
            <PanelHeader id="notifications-title" title={<><Bell aria-hidden="true" /> Problem notifications</>} />
            <form className="stack-form" onSubmit={submitNotifications}>
              <Toggle checked={visibleNotificationsEnabled} label="Send a webhook when sync needs attention" onChange={(event) => setNotificationsEnabled(event.target.checked)} />
              <label><span>Webhook URL</span><input onChange={(event) => setNotificationURL(event.target.value)} placeholder={automation.data?.notifications.configured ? "Configured. Leave blank to keep it." : "https://example.com/webhook"} type="url" value={notificationURL} /><small>The URL is encrypted. seigo also sends a recovery message.</small></label>
              <label><span>Notify after</span><div className="unit-input"><input max={10} min={1} onChange={(event) => setFailureThreshold(event.target.valueAsNumber)} required type="number" value={visibleFailureThreshold} /><span>failed checks</span></div><small>Default: 3. This avoids alerts for short outages.</small></label>
              <StatefulButton active={saveNotifications.isPending} activeContent={<><WorkingIcon active /> Saving...</>} variant="primary" disabled={saveNotifications.isPending} idleContent="Save notifications" type="submit" />
            </form>
          </section>
        </div>

        <AuthenticationSettings />

        <section className="panel table-panel" aria-labelledby="runs-title">
          <PanelHeader id="runs-title" title="Recent checks" actions={<><span>{automation.data?.runs.length ?? 0}</span></>} />
          {!automation.data?.runs.length ? <EmptyState description="No checks have finished yet." /> : (
            <div className="table-scroll"><table className="data-table"><thead><tr><th>Status</th><th>Started by</th><th>Time</th><th>Result</th></tr></thead><tbody>{automation.data.runs.map((run) => <tr key={run.id}><td><StatusLabel state={run.state}>{plainRunState(run.state)}</StatusLabel></td><td>{plainTrigger(run.trigger)}</td><td><time dateTime={run.started_at}>{new Date(run.started_at).toLocaleString()}</time></td><td><strong>{countLabel(run.writes, "change")}</strong><small>{run.failed ? `${countLabel(run.failed, "item")} failed. ${run.error_message ?? ""}` : run.conflicts ? `${countLabel(run.conflicts, "item")} ${run.conflicts === 1 ? "needs" : "need"} attention` : "No problems"}</small></td></tr>)}</tbody></table></div>
          )}
        </section>
    </MotionPage>
  );
}

function plainRunState(state: string) {
  if (state === "completed") return "Done";
  if (state === "degraded") return "Problem";
  if (state === "running") return "Running";
  return "Failed";
}

function countLabel(count: number, singular: string) {
  return `${count} ${singular}${count === 1 ? "" : "s"}`;
}

function plainTrigger(trigger: string) {
  if (trigger === "startup") return "App start";
  if (trigger === "reconcile") return "Full check";
  if (trigger === "poll") return "Schedule";
  if (trigger === "retry") return "Retry";
  return trigger === "webhook" ? "Webhook" : "Manual";
}
