import AgentConsole from "../components/agent/AgentConsole";

/** Full-page AI assistant; height follows the viewport via .page-fill. */
export default function AssistantPage() {
  return (
    <div className="page-fill">
      <AgentConsole />
    </div>
  );
}
