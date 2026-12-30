import {
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent,
} from "react";
import { CheckIcon, ChevronDownIcon } from "./icons";

export interface SelectOption {
  readonly id: string;
  readonly name: string;
}

interface SelectFieldProps {
  label: string;
  value?: string | undefined;
  options: readonly SelectOption[];
  placeholder: string;
  compact?: boolean | undefined;
  disabled?: boolean | undefined;
  error?: string | undefined;
  hint?: string | undefined;
  name?: string | undefined;
  onBlur?: (() => void) | undefined;
  onValueChange: (value: string) => void;
}

/**
 * Fully custom accessible dropdown (combobox + listbox) themed solely with
 * semantic design tokens — zero OS-native <select> popups or browser arrows.
 */
export function SelectField({
  label,
  value = "",
  options,
  placeholder,
  compact = false,
  disabled = false,
  error,
  hint,
  onBlur,
  onValueChange,
}: SelectFieldProps) {
  const id = useId();
  const labelId = `${id}-label`;
  const listboxId = `${id}-listbox`;
  const noteId = `${id}-note`;
  const note = error ?? hint;

  const [open, setOpen] = useState(false);
  const [openUpward, setOpenUpward] = useState(false);
  const [activeIndex, setActiveIndex] = useState(0);

  const rootRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const listRef = useRef<HTMLUListElement>(null);

  const items = useMemo(() => {
    const duplicatesOption = options.some((opt) => opt.name === placeholder);
    return duplicatesOption
      ? [...options]
      : [{ id: "", name: placeholder }, ...options];
  }, [options, placeholder]);

  const selectedIndex = Math.max(
    0,
    items.findIndex((item) => item.id === value),
  );
  const selectedItem = items[selectedIndex] ?? items[0];
  const isPlaceholder = value.length === 0;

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

  useEffect(() => {
    if (!open || listRef.current === null) {
      return;
    }
    const activeEl = listRef.current.children.item(activeIndex);
    if (
      activeEl instanceof HTMLElement &&
      typeof activeEl.scrollIntoView === "function"
    ) {
      activeEl.scrollIntoView({ block: "nearest" });
    }
  }, [open, activeIndex]);

  function openMenu(initialIndex: number): void {
    if (disabled) {
      return;
    }
    const rect = triggerRef.current?.getBoundingClientRect();
    if (rect !== undefined) {
      const spaceBelow = window.innerHeight - rect.bottom;
      setOpenUpward(spaceBelow < 220 && rect.top > spaceBelow);
    }
    setActiveIndex(Math.min(Math.max(0, initialIndex), items.length - 1));
    setOpen(true);
  }

  function selectOption(nextValue: string): void {
    onValueChange(nextValue);
    setOpen(false);
    onBlur?.();
    triggerRef.current?.focus();
  }

  function handleTriggerKeyDown(event: KeyboardEvent<HTMLButtonElement>): void {
    if (disabled) {
      return;
    }
    if (event.key === "ArrowDown") {
      event.preventDefault();
      if (!open) {
        openMenu(selectedIndex);
        return;
      }
      setActiveIndex((prev) => (prev + 1) % items.length);
      return;
    }
    if (event.key === "ArrowUp") {
      event.preventDefault();
      if (!open) {
        openMenu(selectedIndex);
        return;
      }
      setActiveIndex((prev) => (prev - 1 + items.length) % items.length);
      return;
    }
    if (event.key === "Home" && open) {
      event.preventDefault();
      setActiveIndex(0);
      return;
    }
    if (event.key === "End" && open) {
      event.preventDefault();
      setActiveIndex(items.length - 1);
      return;
    }
    if (event.key === "Enter" || event.key === " ") {
      event.preventDefault();
      if (!open) {
        openMenu(selectedIndex);
        return;
      }
      const chosen = items[activeIndex];
      if (chosen !== undefined) {
        selectOption(chosen.id);
      }
      return;
    }
    if (event.key === "Tab" && open) {
      setOpen(false);
      onBlur?.();
    }
  }

  const triggerClass = [
    "custom-select-trigger",
    compact ? "custom-select-compact" : "",
    open ? "is-open" : "",
    isPlaceholder ? "is-placeholder" : "",
  ]
    .filter((token) => token.length > 0)
    .join(" ");

  return (
    <div ref={rootRef} className={compact ? "field field-compact" : "field"}>
      <label
        id={labelId}
        htmlFor={id}
        className={compact ? "visually-hidden" : undefined}
      >
        {label}
      </label>
      <div className="custom-select-anchor">
        <button
          ref={triggerRef}
          id={id}
          type="button"
          role="combobox"
          disabled={disabled}
          className={triggerClass}
          aria-labelledby={labelId}
          aria-haspopup="listbox"
          aria-expanded={open}
          aria-controls={listboxId}
          aria-activedescendant={
            open ? `${listboxId}-opt-${activeIndex}` : undefined
          }
          aria-invalid={error !== undefined}
          aria-describedby={note === undefined ? undefined : noteId}
          onClick={() => {
            if (open) {
              setOpen(false);
              onBlur?.();
            } else {
              openMenu(selectedIndex);
            }
          }}
          onKeyDown={handleTriggerKeyDown}
        >
          <span className="custom-select-value">
            {selectedItem?.name ?? placeholder}
          </span>
          <ChevronDownIcon size={14} className="custom-select-chevron" />
        </button>

        {open && (
          <ul
            ref={listRef}
            id={listboxId}
            role="listbox"
            aria-labelledby={labelId}
            className={
              openUpward
                ? "custom-select-popover custom-select-popover-up"
                : "custom-select-popover"
            }
          >
            {items.map((option, idx) => {
              const isSelected = option.id === value;
              const isActive = idx === activeIndex;
              const optClass = [
                "custom-select-option",
                isSelected ? "is-selected" : "",
                isActive ? "is-highlighted" : "",
              ]
                .filter((token) => token.length > 0)
                .join(" ");
              return (
                <li
                  key={option.id || "__placeholder__"}
                  id={`${listboxId}-opt-${idx}`}
                  role="option"
                  aria-selected={isSelected}
                  className={optClass}
                  onMouseEnter={() => {
                    setActiveIndex(idx);
                  }}
                  onMouseDown={(event) => {
                    event.preventDefault();
                  }}
                  onClick={() => {
                    selectOption(option.id);
                  }}
                >
                  <span className="custom-select-option-label">
                    {option.name}
                  </span>
                  {isSelected && (
                    <CheckIcon size={13} className="custom-select-check" />
                  )}
                </li>
              );
            })}
          </ul>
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
