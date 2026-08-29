import React from "react";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import ScopeAuditConsole from "./ScopeAuditConsole";

const applications = [
  { id: 1, name: "Third Party Fleet App", client_id: "app_abc", granted_scopes: ["device:command"] },
  { id: 2, name: "Read-Only Dashboard", client_id: "app_def", granted_scopes: [] },
];

const auditTrail = [
  { id: 10, action: "command_issued", scope_used: "device:command", device: "dev_1", command: "unlock", counter: 1, created_at: "2026-08-01T00:00:00Z" },
];

beforeEach(() => {
  global.fetch = vi.fn((url) => {
    if (url === "/console/applications") {
      return Promise.resolve({ ok: true, json: () => Promise.resolve(applications) });
    }
    if (url === "/console/applications/1/audit_trail") {
      return Promise.resolve({ ok: true, json: () => Promise.resolve(auditTrail) });
    }
    return Promise.resolve({ ok: false, status: 404 });
  });
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe("ScopeAuditConsole", () => {
  it("lists every application with its currently granted scopes", async () => {
    render(<ScopeAuditConsole />);
    await screen.findByText("Third Party Fleet App");
    expect(screen.getByText("device:command")).toBeInTheDocument();
    expect(screen.getByText("no active scopes")).toBeInTheDocument();
  });

  it("loads the audit trail for the selected application only", async () => {
    render(<ScopeAuditConsole />);
    await screen.findByText("Third Party Fleet App");

    fireEvent.click(screen.getByTestId("app-row-1"));

    await waitFor(() => expect(screen.getAllByTestId("audit-row")).toHaveLength(1));
    expect(screen.getByText("unlock")).toBeInTheDocument();
  });

  it("surfaces a fetch failure instead of silently showing nothing" , async () => {
    global.fetch = vi.fn(() => Promise.reject(new Error("network down")));
    render(<ScopeAuditConsole />);
    await screen.findByRole("alert");
    expect(screen.getByRole("alert").textContent).toContain("network down");
  });
});
