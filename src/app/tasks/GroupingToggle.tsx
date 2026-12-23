import type { TaskGrouping } from "@/app/overviewPreferences";

export function GroupingToggle({
  value,
  onChange,
}: {
  value: TaskGrouping;
  onChange: (grouping: TaskGrouping) => void;
}) {
  return (
    <div className="segmented" role="group" aria-label="待办分组方式">
      {(["time", "project"] as const).map((grouping) => (
        <button
          type="button"
          key={grouping}
          className={`segmented-item${value === grouping ? " is-active" : ""}`}
          aria-pressed={value === grouping}
          onClick={() => onChange(grouping)}
        >
          {grouping === "time" ? "按时间" : "按项目"}
        </button>
      ))}
    </div>
  );
}
