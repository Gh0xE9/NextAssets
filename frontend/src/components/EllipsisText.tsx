import { Typography } from "antd";
import { Link } from "react-router-dom";

import { $td } from "../i18n";

const { Text } = Typography;

export default function EllipsisText({
  value,
  to,
  secondaryWhenEmpty = true,
}: {
  value?: string | number | null;
  to?: string;
  secondaryWhenEmpty?: boolean;
}) {
  const raw = value == null ? "" : String(value);
  const empty = raw.trim() === "";
  const shown = empty ? "-" : $td(raw);
  const node = (
    <Text
      ellipsis={{ tooltip: empty ? undefined : shown }}
      type={empty && secondaryWhenEmpty ? "secondary" : undefined}
      style={{ maxWidth: "100%" }}
    >
      {shown}
    </Text>
  );
  if (to && !empty) {
    return (
      <Link to={to} style={{ minWidth: 0, maxWidth: "100%", display: "inline-block" }}>
        {node}
      </Link>
    );
  }
  return node;
}
