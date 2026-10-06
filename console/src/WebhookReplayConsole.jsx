import React, { useEffect, useState } from "react";
import { fetchWebhookEvents, fetchWebhookAttempts, resendWebhookEvent } from "./webhookApi";

// Shows every outbound webhook event, its terminal status (delivered,
// dead-lettered, or still pending retries), and, on selection, its full
// attempt history: every real HTTP delivery attempt made for it, in order.
// Resend is the one write action this console has, and it is exactly what
// a merchant integration would need when a dead-lettered event turns out
// to matter: re-enqueue it for a fresh delivery attempt.
export default function WebhookReplayConsole() {
  const [events, setEvents] = useState([]);
  const [selectedId, setSelectedId] = useState(null);
  const [attempts, setAttempts] = useState([]);
  const [error, setError] = useState(null);
  const [resending, setResending] = useState(null);

  const loadEvents = () => fetchWebhookEvents().then(setEvents).catch((e) => setError(e.message));

  useEffect(() => {
    loadEvents();
  }, []);

  useEffect(() => {
    if (selectedId == null) return;
    fetchWebhookAttempts(selectedId).then(setAttempts).catch((e) => setError(e.message));
  }, [selectedId]);

  const handleResend = async (eventId) => {
    setResending(eventId);
    try {
      await resendWebhookEvent(eventId);
      await loadEvents();
      if (eventId === selectedId) {
        await fetchWebhookAttempts(eventId).then(setAttempts);
      }
    } catch (e) {
      setError(e.message);
    } finally {
      setResending(null);
    }
  };

  if (error) return <div role="alert">Failed to load webhook console data: {error}</div>;

  return (
    <div className="webhook-console">
      <h1>Webhook Deliveries</h1>
      <table>
        <thead>
          <tr>
            <th>Event</th>
            <th>Status</th>
            <th>Attempts</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          {events.map((evt) => (
            <tr
              key={evt.ID}
              onClick={() => setSelectedId(evt.ID)}
              className={evt.ID === selectedId ? "selected" : ""}
              data-testid={`event-row-${evt.ID}`}
            >
              <td>{evt.ID}</td>
              <td>{evt.Status}</td>
              <td>{evt.Attempts}</td>
              <td>
                <button
                  type="button"
                  disabled={resending === evt.ID}
                  onClick={(e) => {
                    e.stopPropagation();
                    handleResend(evt.ID);
                  }}
                  data-testid={`resend-${evt.ID}`}
                >
                  Resend
                </button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>

      {selectedId != null && (
        <>
          <h2>Attempt History: {selectedId}</h2>
          <table>
            <thead>
              <tr>
                <th>#</th>
                <th>Succeeded</th>
                <th>Error</th>
                <th>When</th>
              </tr>
            </thead>
            <tbody>
              {attempts.map((a) => (
                <tr key={a.AttemptNumber} data-testid="attempt-row">
                  <td>{a.AttemptNumber}</td>
                  <td>{a.Succeeded ? "yes" : "no"}</td>
                  <td>{a.ErrorReason || "-"}</td>
                  <td>{a.AttemptedAt}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </>
      )}
    </div>
  );
}
