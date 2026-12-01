import { Button, Empty, Input, Space, Spin, Typography } from "antd";
import { SendOutlined } from "@ant-design/icons";
import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";
import type { ReactNode } from "react";

import { $t } from "../i18n";
export type AssistantChatMessage = {
  role: "user" | "assistant";
  content: string;
};

type AssistantChatProps = {
  messages: AssistantChatMessage[];
  input: string;
  loading?: boolean;
  placeholder?: string;
  height?: number | string;
  style?: React.CSSProperties;
  extra?: ReactNode;
  onInputChange: (value: string) => void;
  onSubmit: () => void;
};

function AssistantMessageBubble({ message }: { message: AssistantChatMessage }) {
  const isAssistant = message.role === "assistant";
  return (
    <div
      style={{
        display: "flex",
        justifyContent: isAssistant ? "flex-start" : "flex-end",
        marginBottom: 12,
      }}
    >
      <div
        style={{
          maxWidth: "88%",
          borderRadius: 6,
          padding: "8px 12px",
          border: isAssistant ? "1px solid #e5e7eb" : "1px solid #1d4ed8",
          background: isAssistant ? "#ffffff" : "#1d4ed8",
          color: isAssistant ? "#0f172a" : "#ffffff",
          boxShadow: "none",
          lineHeight: 1.55,
        }}
      >
        <Typography.Text
          style={{
            display: "block",
            marginBottom: 6,
            fontSize: 11,
            fontWeight: 600,
            letterSpacing: 0.2,
            color: isAssistant ? "#64748b" : "rgba(255,255,255,0.78)",
          }}
        >
          {isAssistant ? "NextAssets AI" : $t("我")}
        </Typography.Text>
        <div style={{ color: "inherit" }}>
          {isAssistant ? (
            message.content ? (
              <div
                style={{ whiteSpace: "normal", wordBreak: "break-word" }}
                className="next-assistant-markdown na-markdown"
              >
                <ReactMarkdown remarkPlugins={[remarkGfm]}>{message.content}</ReactMarkdown>
              </div>
            ) : (
              <Spin size="small" />
            )
          ) : (
            <div style={{ whiteSpace: "pre-wrap", wordBreak: "break-word" }}>{message.content}</div>
          )}
        </div>
      </div>
    </div>
  );
}

export function AssistantChat({
  messages,
  input,
  loading,
  placeholder = $t("输入消息..."),
  height = 320,
  style,
  extra,
  onInputChange,
  onSubmit,
}: AssistantChatProps) {
  return (
    <div style={{ width: "100%", height: typeof height === "string" ? height : undefined, minHeight: 0, display: "flex", flexDirection: "column", gap: 10, ...style }}>
      {extra}
      <div
        style={{
          height,
          flex: typeof height === "string" ? 1 : undefined,
          minHeight: 0,
          overflowY: "auto",
          border: "1px solid #e5e7eb",
          borderRadius: 6,
          padding: 12,
          background: "#f8fafc",
          boxShadow: "none",
        }}
      >
        {messages.length === 0 ? (
          <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={$t("开始一个 AI 指挥会话")} />
        ) : (
          messages.map((message, index) => (
            <AssistantMessageBubble key={`${message.role}-${index}`} message={message} />
          ))
        )}
      </div>
      <Space.Compact style={{ width: "100%" }}>
        <Input.TextArea
          value={input}
          onChange={(event) => onInputChange(event.target.value)}
          onPressEnter={(event) => {
            if (!event.shiftKey) {
              event.preventDefault();
              onSubmit();
            }
          }}
          autoSize={{ minRows: 2, maxRows: 4 }}
          placeholder={placeholder}
          disabled={loading}
          variant="borderless"
          style={{ background: "#f8fafc", borderRadius: "14px 0 0 14px", padding: "10px 12px" }}
        />
        <Button
          type="primary"
          icon={<SendOutlined />}
          loading={loading}
          onClick={onSubmit}
          style={{ height: "auto", minWidth: 78, borderRadius: "0 14px 14px 0" }}
        >
          {$t("发送")}
        </Button>
      </Space.Compact>
    </div>
  );
}

export default AssistantChat;
