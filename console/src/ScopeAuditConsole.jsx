import React, { useEffect, useState } from "react";
import { fetchApplications, fetchAuditTrail } from "./api";

// Shows every third-party application, the scopes it currently holds an
// active token for, and, on selection, the audit trail behind that grant.
// It is deliberately read-only: nothing here issues or revokes a token.
export default function ScopeAuditConsole() {
  const [applications, setApplications] = useState([]);
  const [selectedId, setSelectedId] = useState(null);
  const [auditTrail, setAuditTrail] = useState([]);
  const [error, setError] = useState(null);

  useEffect(() => {
    fetchApplications().then(setApplications).catch((e) => setError(e.message));
  }, []);

  useEffect(() => {
    if (selectedId == null) return;
    fetchAuditTrail(selectedId).then(setAuditTrail).catch((e) => setError(e.message));
  }, [selectedId]);

  if (error) return <div role="alert">Failed to load console data: {error}</div>;

  return (
    <div className="console">
      <h1>Scoped Applications</h1>
      <table>
        <thead>
          <tr>
            <th>Application</th>
            <th>Client ID</th>
            <th>Granted Scopes</th>
          </tr>
        </thead>
        <tbody>
          {applications.map((app) => (
            <tr
              key={app.id}
              onClick={() => setSelectedId(app.id)}
              className={app.id === selectedId ? "selected" : ""}
              data-testid={`app-row-${app.id}`}
            >
              <td>{app.name}</td>
              <td>{app.client_id}</td>
              <td>
                {app.granted_scopes.length === 0 ? (
                  <em>no active scopes</em>
                ) : (
                  app.granted_scopes.join(", ")
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>

      {selectedId != null && (
        <>
          <h2>Audit Trail</h2>
          <table>
            <thead>
              <tr>
                <th>When</th>
                <th>Action</th>
                <th>Scope Used</th>
                <th>Device</th>
                <th>Command</th>
                <th>Counter</th>
              </tr>
            </thead>
            <tbody>
              {auditTrail.map((entry) => (
                <tr key={entry.id} data-testid="audit-row">
                  <td>{entry.created_at}</td>
                  <td>{entry.action}</td>
                  <td>{entry.scope_used}</td>
                  <td>{entry.device ?? "-"}</td>
                  <td>{entry.command ?? "-"}</td>
                  <td>{entry.counter ?? "-"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </>
      )}
    </div>
  );
}
