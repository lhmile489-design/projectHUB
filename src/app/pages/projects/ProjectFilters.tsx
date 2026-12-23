import { Search, X } from "lucide-react";
import type { RefObject } from "react";

import type { Group } from "@/api/types";
import type { ProjectFilters as Filters, QuickView } from "../../projectFilters";

const quickPills: { key: QuickView | ""; label: string }[] = [
  { key: "", label: "全部" },
  { key: "attention", label: "需关注" },
  { key: "overdue", label: "已逾期" },
  { key: "dueThisWeek", label: "本周到期" },
  { key: "mine", label: "我负责的" },
  { key: "participating", label: "我参与的" },
];

export function ProjectFilters({
  groups,
  filters,
  allCount,
  groupFilteredCount,
  quickCounts,
  groupCounts,
  searchInputRef,
  searching,
  hasActive,
  onGroupChange,
  onQuickChange,
  onSearchChange,
  onClear,
}: {
  groups: Group[];
  filters: Filters;
  allCount: number;
  groupFilteredCount: number;
  quickCounts: Record<QuickView, number>;
  groupCounts: Record<number, { total: number }>;
  searchInputRef: RefObject<HTMLInputElement | null>;
  searching: boolean;
  hasActive: boolean;
  onGroupChange: (value: string) => void;
  onQuickChange: (value: QuickView | "") => void;
  onSearchChange: (value: string) => void;
  onClear: () => void;
}) {
  return (
    <div className="project-filter-bar" role="region" aria-label="筛选条件">
      <div className="project-filter-controls">
        <label className="project-group-select">
          <span className="auth-hint">分组</span>
          <select
            className="auth-input"
            aria-label="按分组筛选"
            value={filters.group}
            onChange={(event) => onGroupChange(event.target.value)}
          >
            <option value="">全部 ({allCount})</option>
            {groups.map((group) => (
              <option key={group.id} value={group.id}>
                {group.name} ({groupCounts[group.id]?.total ?? 0})
              </option>
            ))}
          </select>
        </label>
        <div className="filter-pills" role="group" aria-label="快捷视图">
          {quickPills.map((pill) => {
            const count = pill.key === "" ? groupFilteredCount : quickCounts[pill.key];
            const active = filters.quick === pill.key;
            return (
              <button
                key={pill.key === "" ? "all" : pill.key}
                type="button"
                className={`filter-pill${active ? " is-active" : ""}`}
                aria-pressed={active}
                disabled={count === 0 && !active && pill.key !== ""}
                onClick={() => onQuickChange(pill.key)}
              >
                {pill.label}
                <span className="mono">{count}</span>
              </button>
            );
          })}
        </div>
      </div>
      <div className="project-filter-right">
        <label className="project-search-box">
          <Search size={15} strokeWidth={1.75} aria-hidden="true" />
          <input
            ref={searchInputRef}
            type="search"
            aria-label="按关键字筛选当前项目列表"
            placeholder="筛选名称、负责人、标签、进展…"
            defaultValue={filters.q}
            onChange={(event) => onSearchChange(event.target.value)}
          />
          {searching ? <span className="project-search-state">搜索中</span> : null}
        </label>
        {hasActive ? (
          <button type="button" className="filter-clear" onClick={onClear}>
            <X size={14} strokeWidth={1.75} aria-hidden="true" />
            清除筛选
          </button>
        ) : null}
      </div>
    </div>
  );
}
