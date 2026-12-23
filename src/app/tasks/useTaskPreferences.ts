import { useState } from "react";

import {
  readTaskPreferences,
  writeTaskPreferences,
  type TaskGrouping,
  type TaskPreferences,
} from "@/app/overviewPreferences";

function browserStorage(): Storage | null {
  try {
    return window.localStorage;
  } catch {
    return null;
  }
}

export function useTaskPreferences() {
  const [preferences, setPreferences] = useState(() => readTaskPreferences(browserStorage()));

  function save(next: TaskPreferences) {
    setPreferences(next);
    writeTaskPreferences(browserStorage(), next);
  }

  return {
    ...preferences,
    setGrouping: (grouping: TaskGrouping) => save({ ...preferences, grouping }),
    toggleGroup: (key: string) =>
      save({
        ...preferences,
        collapsed: preferences.collapsed.includes(key)
          ? preferences.collapsed.filter((item) => item !== key)
          : [...preferences.collapsed, key],
      }),
  };
}
