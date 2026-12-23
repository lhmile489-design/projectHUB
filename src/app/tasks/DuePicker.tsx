import { Popover } from "radix-ui";
import { useState } from "react";

import type { Task } from "@/api/types";
import { dueLabel, quickDueOptions } from "./taskSchedule";

export function DuePicker({
  task,
  today,
  weekEnd,
  disabled,
  onChange,
}: {
  task: Task;
  today: string;
  weekEnd: string;
  disabled: boolean;
  onChange: (dueDate: string | null) => void;
}) {
  const [open, setOpen] = useState(false);
  const due = dueLabel(task.dueDate, today);

  function choose(value: string | null) {
    setOpen(false);
    onChange(value);
  }

  return (
    <Popover.Root open={open} onOpenChange={setOpen}>
      <Popover.Trigger asChild>
        <button
          type="button"
          className={`due-trigger due-trigger--${due.tone}`}
          aria-label={`修改截止日期：${task.title}`}
          title={task.dueDate ?? undefined}
          disabled={disabled}
        >
          {due.text}
        </button>
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Content
          className="due-menu"
          align="end"
          sideOffset={4}
          collisionPadding={8}
          aria-label="修改截止日期"
        >
          {quickDueOptions(today, weekEnd).map((option) => (
            <button
              type="button"
              className="due-option"
              key={option.value}
              onClick={() => choose(option.value)}
            >
              {option.label}
              <span className="mono">{option.value.slice(5)}</span>
            </button>
          ))}
          {task.dueDate ? (
            <button type="button" className="due-option" onClick={() => choose(null)}>
              清除日期
            </button>
          ) : null}
          <form
            className="due-custom"
            onSubmit={(event) => {
              event.preventDefault();
              const value = new FormData(event.currentTarget).get("due");
              if (typeof value === "string" && value) {
                choose(value);
              }
            }}
          >
            <input
              type="date"
              name="due"
              className="due-custom-input"
              aria-label="选择其他日期"
              defaultValue={task.dueDate ?? today}
              required
            />
            <button type="submit" className="due-custom-submit">
              确定
            </button>
          </form>
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  );
}
