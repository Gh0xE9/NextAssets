const KEY = "currentProjectId";
export const CURRENT_PROJECT_EVENT = "current-project-changed";

export function getCurrentProjectId(): number | null {
  try {
    const v = localStorage.getItem(KEY);
    if (!v) return null;
    const n = Number(v);
    return Number.isFinite(n) && n > 0 ? n : null;
  } catch {
    return null;
  }
}

export function setCurrentProjectId(id: number | null) {
  try {
    if (id == null) localStorage.removeItem(KEY);
    else localStorage.setItem(KEY, String(id));
    window.dispatchEvent(new CustomEvent(CURRENT_PROJECT_EVENT, { detail: id }));
  } catch {
    
  }
}

import { useEffect, useState } from "react";

export function useCurrentProject(): [number | null, (id: number | null) => void] {
  const [id, setId] = useState<number | null>(() => getCurrentProjectId());
  useEffect(() => {
    const handler = (e: Event) => {
      const next = (e as CustomEvent).detail;
      setId(typeof next === "number" ? next : null);
    };
    window.addEventListener(CURRENT_PROJECT_EVENT, handler);
    const storageHandler = () => setId(getCurrentProjectId());
    window.addEventListener("storage", storageHandler);
    return () => {
      window.removeEventListener(CURRENT_PROJECT_EVENT, handler);
      window.removeEventListener("storage", storageHandler);
    };
  }, []);
  return [id, setCurrentProjectId];
}
