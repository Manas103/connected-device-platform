// Thin fetch wrapper. The console is read-only by design: it displays
// authorization state (who has what scope, and why) rather than granting it,
// so there is no write path here to guard.
export async function fetchApplications() {
  const res = await fetch("/console/applications");
  if (!res.ok) throw new Error(`applications request failed: ${res.status}`);
  return res.json();
}

export async function fetchAuditTrail(applicationId) {
  const res = await fetch(`/console/applications/${applicationId}/audit_trail`);
  if (!res.ok) throw new Error(`audit trail request failed: ${res.status}`);
  return res.json();
}
