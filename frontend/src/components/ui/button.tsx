import type { ComponentPropsWithRef } from "react";

const variantStyles = {
  primary: "button",
  quiet: "button button-quiet",
  ghost: "button button-ghost",
  danger: "button button-danger",
  icon: "button button-icon",
  handle: "button button-icon button-drag-handle",
  tab: "button button-tab",
  "card-title": "button-card-title",
} as const;

const sizeStyles = {
  xs: "button-xs",
  sm: "button-sm",
  md: "",
} as const;

interface ButtonProps extends ComponentPropsWithRef<"button"> {
  variant?: keyof typeof variantStyles | undefined;
  size?: keyof typeof sizeStyles | undefined;
  active?: boolean | undefined;
}

export function Button({
  variant = "primary",
  size = "md",
  active = false,
  type = "button",
  className,
  ...rest
}: ButtonProps) {
  const classes = [
    variantStyles[variant],
    variant === "card-title" ? "" : sizeStyles[size],
    active ? "is-active" : "",
    className ?? "",
  ]
    .filter((token) => token.length > 0)
    .join(" ");

  return <button {...rest} type={type} className={classes} />;
}
