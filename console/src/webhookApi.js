// Thin fetch wrapper for the webhook replay console, mirroring api.js's
// shape. Unlike the scope/audit console, this one has exactly one write
// path (resend), because replaying a stuck delivery is the entire reason
// this console exists.
export async function fetchWebhookEvents() {
  const res = await fetch("/webhooks/events");
  if (!res.ok) throw new Error(`webhook events request failed: ${res.status}`);
  return res.json();
}

export async function fetchWebhookAttempts(eventId) {
  const res = await fetch(`/webhooks/events/${eventId}/attempts`);
  if (!res.ok) throw new Error(`attempt history request failed: ${res.status}`);
  return res.json();
}

export async function resendWebhookEvent(eventId) {
  const res = await fetch(`/webhooks/events/${eventId}/resend`, { method: "POST" });
  if (!res.ok) throw new Error(`resend request failed: ${res.status}`);
}
