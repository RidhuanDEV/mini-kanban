import { useEffect, useId, useRef, useState } from "react";
import { Button } from "./button";
import { CalendarIcon, ChevronLeftIcon, ChevronRightIcon } from "./icons";

const WEEKDAYS = ["Min", "Sen", "Sel", "Rab", "Kam", "Jum", "Sab"] as const;
const MONTHS = [
  "Januari",
  "Februari",
  "Maret",
  "April",
  "Mei",
  "Juni",
  "Juli",
  "Agustus",
  "September",
  "Oktober",
  "November",
  "Desember",
] as const;

function pad2(n: number): string {
  return String(n).padStart(2, "0");
}

function formatIsoDate(year: number, monthIndex: number, day: number): string {
  return `${year}-${pad2(monthIndex + 1)}-${pad2(day)}`;
}

function parseIsoDate(raw: string): {
  year: number;
  monthIndex: number;
  day: number;
} | null {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(raw.trim());
  if (match === null) {
    return null;
  }
  const year = Number.parseInt(match[1] ?? "", 10);
  const month = Number.parseInt(match[2] ?? "", 10);
  const day = Number.parseInt(match[3] ?? "", 10);
  if (
    !Number.isFinite(year) ||
    month < 1 ||
    month > 12 ||
    day < 1 ||
    day > 31
  ) {
    return null;
  }
  return { year, monthIndex: month - 1, day };
}

function buildCalendarCells(
  year: number,
  monthIndex: number,
): (number | null)[] {
  const firstDow = new Date(year, monthIndex, 1).getDay();
  const daysInMonth = new Date(year, monthIndex + 1, 0).getDate();
  const cells: (number | null)[] = [];
  for (let i = 0; i < firstDow; i += 1) {
    cells.push(null);
  }
  for (let d = 1; d <= daysInMonth; d += 1) {
    cells.push(d);
  }
  return cells;
}

interface DatePickerFieldProps {
  label: string;
  value?: string | undefined;
  placeholder?: string | undefined;
  error?: string | undefined;
  hint?: string | undefined;
  disabled?: boolean | undefined;
  onBlur?: (() => void) | undefined;
  onValueChange: (value: string) => void;
}

/**
 * Custom token-themed calendar DatePicker popover (YYYY-MM-DD) — replaces
 * unthemed OS date inputs and manual date string typing.
 */
export function DatePickerField({
  label,
  value = "",
  placeholder = "Pilih tanggal",
  error,
  hint,
  disabled = false,
  onBlur,
  onValueChange,
}: DatePickerFieldProps) {
  const id = useId();
  const labelId = `${id}-label`;
  const noteId = `${id}-note`;
  const note = error ?? hint;

  const parsed = parseIsoDate(value);
  const today = new Date();
  const todayIso = formatIsoDate(
    today.getFullYear(),
    today.getMonth(),
    today.getDate(),
  );

  const [open, setOpen] = useState(false);
  const [openUpward, setOpenUpward] = useState(false);
  const [viewYear, setViewYear] = useState(parsed?.year ?? today.getFullYear());
  const [viewMonth, setViewMonth] = useState(
    parsed?.monthIndex ?? today.getMonth(),
  );

  const rootRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    if (!open) {
      return;
    }
    const onPointerDown = (event: MouseEvent): void => {
      if (
        rootRef.current !== null &&
        event.target instanceof Node &&
        !rootRef.current.contains(event.target)
      ) {
        setOpen(false);
        onBlur?.();
      }
    };
    const onKeyDown = (event: globalThis.KeyboardEvent): void => {
      if (event.key === "Escape") {
        event.preventDefault();
        event.stopPropagation();
        setOpen(false);
        triggerRef.current?.focus();
      }
    };
    document.addEventListener("mousedown", onPointerDown);
    document.addEventListener("keydown", onKeyDown, true);
    return () => {
      document.removeEventListener("mousedown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown, true);
    };
  }, [open, onBlur]);

  function openCalendar(): void {
    if (disabled) {
      return;
    }
    const current = parseIsoDate(value);
    if (current !== null) {
      setViewYear(current.year);
      setViewMonth(current.monthIndex);
    }
    const rect = triggerRef.current?.getBoundingClientRect();
    if (rect !== undefined) {
      const spaceBelow = window.innerHeight - rect.bottom;
      setOpenUpward(spaceBelow < 290 && rect.top > spaceBelow);
    }
    setOpen(true);
  }

  function stepMonth(delta: number): void {
    const next = new Date(viewYear, viewMonth + delta, 1);
    setViewYear(next.getFullYear());
    setViewMonth(next.getMonth());
  }

  function pickDate(iso: string): void {
    onValueChange(iso);
    setOpen(false);
    onBlur?.();
    triggerRef.current?.focus();
  }

  const cells = buildCalendarCells(viewYear, viewMonth);

  return (
    <div ref={rootRef} className="field">
      <label id={labelId} htmlFor={id}>
        {label}
      </label>
      <div className="custom-select-anchor">
        <button
          ref={triggerRef}
          id={id}
          type="button"
          disabled={disabled}
          className={
            value.length === 0
              ? "custom-select-trigger is-placeholder"
              : "custom-select-trigger"
          }
          aria-labelledby={labelId}
          aria-haspopup="dialog"
          aria-expanded={open}
          aria-invalid={error !== undefined}
          aria-describedby={note === undefined ? undefined : noteId}
          onClick={() => {
            if (open) {
              setOpen(false);
            } else {
              openCalendar();
            }
          }}
        >
          <span className="custom-select-value mono">
            {value.length > 0 ? value : placeholder}
          </span>
          <CalendarIcon size={14} className="custom-select-chevron" />
        </button>

        {open && (
          <div
            role="dialog"
            aria-label={`Kalender ${label}`}
            className={
              openUpward
                ? "calendar-popover custom-select-popover-up"
                : "calendar-popover"
            }
          >
            <div className="calendar-head">
              <Button
                variant="icon"
                size="xs"
                aria-label="Bulan sebelumnya"
                onClick={() => {
                  stepMonth(-1);
                }}
              >
                <ChevronLeftIcon size={14} />
              </Button>
              <span className="calendar-month-label">
                {`${MONTHS[viewMonth] ?? ""} ${viewYear}`}
              </span>
              <Button
                variant="icon"
                size="xs"
                aria-label="Bulan berikutnya"
                onClick={() => {
                  stepMonth(1);
                }}
              >
                <ChevronRightIcon size={14} />
              </Button>
            </div>

            <div className="calendar-grid" role="grid">
              {WEEKDAYS.map((wd) => (
                <span key={wd} className="calendar-weekday">
                  {wd}
                </span>
              ))}
              {cells.map((day, idx) => {
                if (day === null) {
                  return <span key={`empty-${idx}`} aria-hidden="true" />;
                }
                const iso = formatIsoDate(viewYear, viewMonth, day);
                const isSelected = iso === value;
                const isToday = iso === todayIso;
                const cls = [
                  "calendar-day",
                  isSelected ? "is-selected" : "",
                  isToday ? "is-today" : "",
                ]
                  .filter((t) => t.length > 0)
                  .join(" ");
                return (
                  <button
                    key={iso}
                    type="button"
                    className={cls}
                    aria-pressed={isSelected}
                    onClick={() => {
                      pickDate(iso);
                    }}
                  >
                    {day}
                  </button>
                );
              })}
            </div>

            <div className="calendar-footer">
              <Button
                variant="ghost"
                size="xs"
                onClick={() => {
                  pickDate(todayIso);
                }}
              >
                Hari ini
              </Button>
              {value.length > 0 && (
                <Button
                  variant="ghost"
                  size="xs"
                  onClick={() => {
                    pickDate("");
                  }}
                >
                  Kosongkan
                </Button>
              )}
            </div>
          </div>
        )}
      </div>
      {note !== undefined && (
        <p id={noteId} className={error ? "field-error" : "field-hint"}>
          {note}
        </p>
      )}
    </div>
  );
}
