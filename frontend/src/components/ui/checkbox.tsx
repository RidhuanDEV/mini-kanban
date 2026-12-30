import { useId } from "react";
import { CheckIcon } from "./icons";
import type { SelectOption } from "./select";

interface CheckboxProps {
  label: string;
  checked: boolean;
  disabled?: boolean | undefined;
  onCheckedChange: (checked: boolean) => void;
}

/**
 * Custom token-styled checkbox backed by a visually-hidden real checkbox
 * so keyboard Space, labels, and screen readers stay 100% native.
 */
export function Checkbox({
  label,
  checked,
  disabled = false,
  onCheckedChange,
}: CheckboxProps) {
  const id = useId();
  return (
    <label
      htmlFor={id}
      className={disabled ? "custom-choice is-disabled" : "custom-choice"}
    >
      <input
        id={id}
        type="checkbox"
        className="custom-checkbox-native"
        checked={checked}
        disabled={disabled}
        onChange={(event) => {
          onCheckedChange(event.target.checked);
        }}
      />
      <span
        className={
          checked ? "custom-checkbox-box is-checked" : "custom-checkbox-box"
        }
        aria-hidden="true"
      >
        {checked && <CheckIcon size={12} />}
      </span>
      <span className="custom-choice-label">{label}</span>
    </label>
  );
}

interface ChoiceListProps {
  label: string;
  options: readonly SelectOption[];
  selected: readonly string[];
  error?: string | undefined;
  onSelectedChange: (selected: string[]) => void;
}

export function ChoiceList({
  label,
  options,
  selected,
  error,
  onSelectedChange,
}: ChoiceListProps) {
  const errorId = useId();
  return (
    <fieldset
      className="choices"
      aria-describedby={error === undefined ? undefined : errorId}
    >
      <legend>{label}</legend>
      <div className="choices-list">
        {options.map(({ id, name }) => (
          <Checkbox
            key={id}
            label={name}
            checked={selected.includes(id)}
            onCheckedChange={(checked) => {
              const others = selected.filter((item) => item !== id);
              onSelectedChange(checked ? [...others, id] : others);
            }}
          />
        ))}
      </div>
      {error !== undefined && (
        <p id={errorId} className="field-error">
          {error}
        </p>
      )}
    </fieldset>
  );
}
