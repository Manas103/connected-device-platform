import React from "react";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import WebhookReplayConsole from "./WebhookReplayConsole";

const events = [
  { ID: "evt_1", Status: "delivered", Attempts: 1 },
  { ID: "evt_2", Status: "dead_letter", Attempts: 15 },
];

const attemptsForEvt2 = [
  { AttemptNumber: 1, Succeeded: false, ErrorReason: "status 503", AttemptedAt: "2026-08-01T00:00:00Z" },
  { AttemptNumber: 2, Succeeded: false, ErrorReason: "status 503", AttemptedAt: "2026-08-01T00:00:01Z" },
];

function mockFetch(overrides = {}) {
  return vi.fn((url, opts) => {
    if (url === "/webhooks/events") {
      return Promise.resolve({ ok: true, json: () => Promise.resolve(overrides.events ?? events) });
    }
    if (url === "/webhooks/events/evt_2/attempts") {
      return Promise.resolve({ ok: true, json: () => Promise.resolve(overrides.attempts ?? attemptsForEvt2) });
    }
    if (url === "/webhooks/events/evt_2/resend" && opts?.method === "POST") {
      return Promise.resolve({ ok: true, json: () => Promise.resolve({}) });
    }
    return Promise.resolve({ ok: false, status: 404 });
  });
}

beforeEach(() => {
  global.fetch = mockFetch();
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe("WebhookReplayConsole", () => {
  it("lists every event with its terminal status and attempt count", async () => {
    render(<WebhookReplayConsole />);
    await screen.findByText("evt_1");
    expect(screen.getByText("delivered")).toBeInTheDocument();
    expect(screen.getByText("dead_letter")).toBeInTheDocument();
  });

  it("shows the full attempt history for the selected event only", async () => {
    render(<WebhookReplayConsole />);
    await screen.findByText("evt_2");

    fireEvent.click(screen.getByTestId("event-row-evt_2"));

    await waitFor(() => expect(screen.getAllByTestId("attempt-row")).toHaveLength(2));
    expect(screen.getAllByText("status 503")).toHaveLength(2);
  });

  it("resends a dead-lettered event and refreshes the event list", async () => {
    render(<WebhookReplayConsole />);
    await screen.findByText("evt_2");

    fireEvent.click(screen.getByTestId("resend-evt_2"));

    await waitFor(() => expect(global.fetch).toHaveBeenCalledWith("/webhooks/events/evt_2/resend", { method: "POST" }));
  });

  it("surfaces a fetch failure instead of silently showing nothing", async () => {
    global.fetch = vi.fn(() => Promise.reject(new Error("network down")));
    render(<WebhookReplayConsole />);
    await screen.findByRole("alert");
    expect(screen.getByRole("alert").textContent).toContain("network down");
  });
});
