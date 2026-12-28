import React from "react";
import { Dialog } from "@base-ui/react/dialog";
import { Switch as BaseSwitch } from "@base-ui/react/switch";
import { Slider as BaseSlider } from "@base-ui/react/slider";
import { Xmark } from "@gravity-ui/icons";
import { tv, type VariantProps } from "tailwind-variants";

export const buttonVariants = tv({
  base: "inline-flex items-center justify-center gap-2 font-semibold transition-all duration-300 ease-[cubic-bezier(0.22,1,0.36,1)] cursor-pointer disabled:opacity-45 disabled:pointer-events-none select-none focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white",
  variants: {
    variant: {
      accent:
        "rounded-full text-black font-bold hover:scale-[1.03] shadow-[0_0_24px_rgba(255,255,255,0.18)]",
      glass:
        "rounded-full bg-[#0E0E11]/85 backdrop-blur-xl border border-white/[0.14] hover:border-white/35 text-white",
      surface:
        "rounded-xl bg-black border border-white/[0.14] hover:border-white/35 text-white/85 hover:text-white",
      ghost: "rounded-xl text-white/60 hover:text-white hover:bg-white/[0.06]",
      danger:
        "rounded-xl bg-rose-500/15 border border-rose-500/30 text-rose-300 hover:bg-rose-500/25",
      pill: "rounded-full bg-[#09090B] border border-white/[0.1] text-white/65 hover:text-white",
    },
    size: {
      xs: "px-3 py-1 text-[11px]",
      sm: "px-4 py-2 text-xs",
      md: "px-5 py-2.5 text-xs",
      lg: "px-7 py-3 text-xs",
      icon: "p-2 rounded-full",
    },
  },
  defaultVariants: {
    variant: "surface",
    size: "md",
  },
});

export interface ButtonProps
  extends
    React.ButtonHTMLAttributes<HTMLButtonElement>,
    VariantProps<typeof buttonVariants> {
  accentBg?: string;
}

export function Button({
  variant,
  size,
  accentBg,
  className,
  style,
  type = "button",
  ...props
}: ButtonProps) {
  return (
    <button
      type={type}
      style={
        variant === "accent"
          ? { backgroundColor: accentBg || "var(--aether-accent)", ...style }
          : style
      }
      className={buttonVariants({ variant, size, className })}
      {...props}
    />
  );
}

export const surfaceVariants = tv({
  base: "bg-[#09090B] border border-white/[0.09] shadow-[inset_0_1px_0_rgba(255,255,255,0.06)]",
  variants: {
    radius: {
      xl: "rounded-xl",
      "2xl": "rounded-2xl",
      "3xl": "rounded-3xl",
    },
    padding: {
      none: "",
      sm: "p-3.5",
      md: "p-5",
      lg: "p-6",
    },
  },
  defaultVariants: {
    radius: "2xl",
    padding: "md",
  },
});

export const inputVariants = tv({
  base: "w-full bg-black border border-white/[0.14] focus:border-white/40 rounded-xl px-3.5 py-2 text-xs text-white placeholder:text-white/35 focus:outline-none transition-colors",
  variants: {
    mono: {
      true: "font-mono",
    },
  },
});

export function Input({
  mono,
  className,
  ...props
}: React.InputHTMLAttributes<HTMLInputElement> & { mono?: boolean }) {
  return <input className={inputVariants({ mono, className })} {...props} />;
}

export function Select({
  className,
  ...props
}: React.SelectHTMLAttributes<HTMLSelectElement>) {
  return (
    <select
      className={`bg-black border border-white/[0.14] focus:border-white/40 rounded-xl px-3.5 py-2 text-xs text-white focus:outline-none transition-colors ${className ?? ""}`}
      {...props}
    />
  );
}

export function AmoledSwitch({
  checked,
  onCheckedChange,
  ariaLabel,
}: {
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  ariaLabel?: string;
}) {
  return (
    <BaseSwitch.Root
      checked={checked}
      onCheckedChange={onCheckedChange}
      aria-label={ariaLabel}
      className={`w-11 h-6 rounded-full p-0.5 transition-colors cursor-pointer shrink-0 flex items-center ${
        checked ? "bg-emerald-500" : "bg-white/15"
      }`}
    >
      <BaseSwitch.Thumb
        className={`block w-5 h-5 rounded-full bg-white transition-transform duration-200 ease-[cubic-bezier(0.22,1,0.36,1)] ${
          checked ? "translate-x-5" : "translate-x-0"
        }`}
      />
    </BaseSwitch.Root>
  );
}

export function AmoledSlider({
  value,
  min,
  max,
  step = 1,
  onValueChange,
  accent,
  ariaLabel,
}: {
  value: number;
  min: number;
  max: number;
  step?: number;
  onValueChange: (val: number) => void;
  accent?: string;
  ariaLabel?: string;
}) {
  return (
    <BaseSlider.Root
      value={value}
      min={min}
      max={max}
      step={step}
      onValueChange={(v) =>
        onValueChange(typeof v === "number" ? v : (v[0] ?? value))
      }
      aria-label={ariaLabel}
      className="relative flex items-center w-full py-2 touch-none select-none cursor-pointer"
    >
      <BaseSlider.Control className="flex items-center w-full">
        <BaseSlider.Track className="relative h-1.5 w-full rounded-full bg-white/15 overflow-hidden">
          <BaseSlider.Indicator
            style={{ backgroundColor: accent || "var(--aether-accent)" }}
            className="h-full rounded-full"
          />
        </BaseSlider.Track>
        <BaseSlider.Thumb className="block w-3.5 h-3.5 rounded-full bg-white shadow-[0_0_12px_rgba(255,255,255,0.5)] focus:outline-none focus-visible:ring-2 focus-visible:ring-white" />
      </BaseSlider.Control>
    </BaseSlider.Root>
  );
}

export function AmoledDialog({
  open,
  onOpenChange,
  title,
  description,
  children,
  maxWidth = "max-w-md",
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description?: string;
  children: React.ReactNode;
  maxWidth?: string;
}) {
  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Backdrop className="fixed inset-0 z-50 bg-black/80 backdrop-blur-md transition-opacity duration-200 data-[starting-style]:opacity-0 data-[ending-style]:opacity-0" />
        <Dialog.Popup
          className={`fixed left-1/2 top-1/2 z-50 w-[calc(100%-2rem)] ${maxWidth} -translate-x-1/2 -translate-y-1/2 p-5 rounded-3xl bg-[#09090B] border border-white/[0.15] shadow-[inset_0_1px_0_rgba(255,255,255,0.12),0_24px_80px_rgba(0,0,0,0.95)] space-y-4 transition-all duration-200 ease-[cubic-bezier(0.22,1,0.36,1)] data-[starting-style]:opacity-0 data-[starting-style]:scale-95 data-[ending-style]:opacity-0 data-[ending-style]:scale-95`}
        >
          <div className="flex items-start justify-between gap-3">
            <div>
              <Dialog.Title className="text-sm font-bold text-white">
                {title}
              </Dialog.Title>
              {description && (
                <Dialog.Description className="text-xs text-white/50 mt-0.5">
                  {description}
                </Dialog.Description>
              )}
            </div>
            <Dialog.Close className="p-1 rounded-lg text-white/45 hover:text-white hover:bg-white/[0.08] cursor-pointer">
              <Xmark className="w-4 h-4" />
            </Dialog.Close>
          </div>
          {children}
        </Dialog.Popup>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
