import { useId, type ComponentPropsWithRef, type ReactNode } from "react";
export { Checkbox, ChoiceList } from "./checkbox";
export { DatePickerField } from "./date-picker";
export { SelectField, type SelectOption as Option } from "./select";

interface FieldProps {
  label: string;
  error?: string | undefined;
  hint?: string | undefined;
  compact?: boolean | undefined;
  onValueChange: (value: string) => void;
}

type Native<Tag extends "input" | "textarea"> = Omit<
  ComponentPropsWithRef<Tag>,
  "id" | "className" | "onChange"
>;

function useField({
  label,
  error,
  hint,
  compact = false,
}: Omit<FieldProps, "onValueChange">) {
  const id = useId();
  const noteId = `${id}-note`;
  const note = error ?? hint;
  const control = {
    id,
    className: compact ? "input input-compact" : "input",
    "aria-invalid": error !== undefined,
    "aria-describedby": note === undefined ? undefined : noteId,
  };
  const frame = (children: ReactNode) => (
    <div className={compact ? "field field-compact" : "field"}>
      <label htmlFor={id} className={compact ? "visually-hidden" : undefined}>
        {label}
      </label>
      {children}
      {note !== undefined && (
        <p id={noteId} className={error ? "field-error" : "field-hint"}>
          {note}
        </p>
      )}
    </div>
  );
  return { control, frame };
}

export function TextField({
  label,
  error,
  hint,
  compact,
  onValueChange,
  ...rest
}: FieldProps & Native<"input">) {
  const { control, frame } = useField({ label, error, hint, compact });
  return frame(
    <input
      {...rest}
      {...control}
      onChange={(event) => {
        onValueChange(event.target.value);
      }}
    />,
  );
}

export function TextArea({
  label,
  error,
  hint,
  compact,
  onValueChange,
  ...rest
}: FieldProps & Native<"textarea">) {
  const { control, frame } = useField({ label, error, hint, compact });
  return frame(
    <textarea
      {...rest}
      {...control}
      onChange={(event) => {
        onValueChange(event.target.value);
      }}
    />,
  );
}
