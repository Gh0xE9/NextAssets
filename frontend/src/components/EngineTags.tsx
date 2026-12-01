import { Space, Tag } from "antd";
import { $t } from "../i18n";
import { ENGINE_FSCAN, ENGINE_NEXTASSETS, ENGINE_NUCLEI, parseEngines, type ScanEngineId } from "../utils/engines";

const META: Record<ScanEngineId, { color: string; label: string }> = {
  [ENGINE_NEXTASSETS]: { color: "geekblue", label: $t("NextAssets 引擎") },
  [ENGINE_FSCAN]: { color: "purple", label: $t("fscan 引擎") },
  [ENGINE_NUCLEI]: { color: "cyan", label: $t("Nuclei 引擎") },
};

export function EngineTags({ engine, engines }: { engine?: string | null; engines?: string[] | null }) {
  const list = parseEngines(engine, engines);
  if (list.length === 0) {
    return <Tag>{engine || "-"}</Tag>;
  }
  return (
    <Space size={4} wrap>
      {list.map((id) => {
        const info = META[id] ?? { color: "default", label: id };
        return (
          <Tag key={id} color={info.color}>
            {info.label}
          </Tag>
        );
      })}
    </Space>
  );
}

export function engineLabel(engine?: string | null): string {
  const list = parseEngines(engine);
  if (list.length === 0) return engine || "-";
  return list.map((id) => (META[id] ? META[id].label : id)).join(" + ");
}
