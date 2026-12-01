import AgentConsole from "./agent/AgentConsole";

type AICopilotProps = {
  copilotOpen?: boolean;
  setCopilotOpen?: (open: boolean) => void;
  panelWidth?: number | string;
};

/** Home-page rail: the same operating assistant as the AI Assistant page, in compact form. */
function AICopilot({ copilotOpen = true }: AICopilotProps) {
  if (!copilotOpen) return null;
  return (
    <div style={{ display: "flex", flexDirection: "column", height: "100%", minHeight: 0, width: "100%" }}>
      <AgentConsole compact />
    </div>
  );
}

export default AICopilot;
