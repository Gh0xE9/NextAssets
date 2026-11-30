import { Button, Dropdown } from "antd";
import { GlobalOutlined } from "@ant-design/icons";
import { lang, setLang, type Lang } from "../i18n";

const LABELS: Record<Lang, string> = { zh: "中文", en: "English" };

/** Language switcher (zh / en); switching reloads the page in the chosen language. */
export default function LangSwitch({ compact = false }: { compact?: boolean }) {
  return (
    <Dropdown
      trigger={["click"]}
      placement="bottomRight"
      menu={{
        selectable: true,
        selectedKeys: [lang],
        items: (Object.keys(LABELS) as Lang[]).map((k) => ({ key: k, label: LABELS[k] })),
        onClick: ({ key }) => setLang(key as Lang),
      }}
    >
      <Button type="text" icon={<GlobalOutlined />} aria-label="Language" className="lang-switch-btn">
        {!compact && LABELS[lang]}
      </Button>
    </Dropdown>
  );
}
