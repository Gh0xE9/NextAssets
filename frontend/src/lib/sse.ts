
import { $t } from "../i18n";
export type SSEDelta = {
  type: "delta" | "done" | "error";
  content: string;
};

function extractDeltaFromPayload(payload: string): SSEDelta | null {
  const trimmed = payload.trim();
  if (!trimmed || trimmed === "[DONE]") {
    return trimmed === "[DONE]" ? { type: "done", content: "" } : null;
  }
  try {
    const obj = JSON.parse(trimmed);
    if (obj?.type === "done") return { type: "done", content: String(obj.content || "") };
    if (obj?.type === "error") return { type: "error", content: String(obj.content || obj.error || "") };
    if (typeof obj?.content === "string") return { type: "delta", content: obj.content };
    if (typeof obj?.delta === "string") return { type: "delta", content: obj.delta };
    const choice = obj?.choices?.[0];
    if (typeof choice?.delta?.content === "string") return { type: "delta", content: choice.delta.content };
    if (typeof choice?.message?.content === "string") return { type: "delta", content: choice.message.content };
    if (typeof choice?.text === "string") return { type: "delta", content: choice.text };
    return null;
  } catch {
    return { type: "delta", content: trimmed };
  }
}

export async function consumeSSEStream(resp: Response, onDelta: (delta: string) => void): Promise<string> {
  if (!resp.ok || !resp.body) {
    throw new Error($t("AI请求失败: {0}", resp.status));
  }
  const reader = resp.body.getReader();
  const decoder = new TextDecoder("utf-8");
  let buffer = "";
  let merged = "";

  const consumeEvent = (rawEvent: string) => {
    const dataLines = rawEvent
      .split("\n")
      .map((line) => line.trimEnd())
      .filter((line) => line.startsWith("data:"))
      .map((line) => line.slice(5).trim());
    if (dataLines.length === 0) return false;
    for (const payload of dataLines) {
      const parsed = extractDeltaFromPayload(payload);
      if (!parsed) continue;
      if (parsed.type === "done") return true;
      if (parsed.type === "error") throw new Error(parsed.content || $t("AI流式响应失败"));
      if (parsed.content) {
        merged += parsed.content;
        onDelta(parsed.content);
      }
    }
    return false;
  };

  while (true) {
    const { value, done } = await reader.read();
    if (done) break;
    buffer += decoder.decode(value, { stream: true });
    const events = buffer.split("\n\n");
    buffer = events.pop() || "";
    for (const event of events) {
      if (consumeEvent(event)) return merged;
    }
  }
  if (buffer.trim()) consumeEvent(buffer);
  return merged;
}
