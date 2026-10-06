import React from "react";
import { createRoot } from "react-dom/client";
import ScopeAuditConsole from "./ScopeAuditConsole";
import WebhookReplayConsole from "./WebhookReplayConsole";

function App() {
  return (
    <>
      <ScopeAuditConsole />
      <hr />
      <WebhookReplayConsole />
    </>
  );
}

createRoot(document.getElementById("root")).render(<App />);
