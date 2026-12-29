import { createLink, type LinkComponent } from "@tanstack/react-router";
import React, {
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import { Avatar } from "@base-ui/react/avatar";
import { Button as BaseButton } from "@base-ui/react/button";
import { Dialog as BaseDialog } from "@base-ui/react/dialog";
import { Field } from "@base-ui/react/field";
import { Form as BaseForm } from "@base-ui/react/form";
import { Input as BaseInput } from "@base-ui/react/input";
import { Progress } from "@base-ui/react/progress";
import { Select as BaseSelect } from "@base-ui/react/select";
import { Separator } from "@base-ui/react/separator";
import { Slider as BaseSlider } from "@base-ui/react/slider";
import { Switch as BaseSwitch } from "@base-ui/react/switch";
import { Tabs } from "@base-ui/react/tabs";
import { Tooltip as BaseTooltip } from "@base-ui/react/tooltip";
import { Check, ChevronDown, Xmark } from "@gravity-ui/icons";
import { toast } from "sonner";
import { cn, type VariantProps } from "@/lib/cn";
import {
  avatarVariants,
  badgeVariants,
  buttonVariants,
  dialogVariants,
  fieldVariants,
  filterPillVariants,
  holdButtonVariants,
  inputVariants,
  progressVariants,
  segmentedTabsVariants,
  selectVariants,
  separatorVariants,
  skeletonVariants,
  sliderVariants,
  statusPillVariants,
  surfaceVariants,
  switchVariants,
  tooltipVariants,
} from "./variants";

export { BaseButton };

export type ButtonProps = Omit<
  React.ComponentPropsWithRef<typeof BaseButton>,
  "className"
> &
  VariantProps<typeof buttonVariants> & {
    className?: string;
  };

export function Button({
  variant,
  size,
  fullWidth,
  className,
  type = "button",
  ...props
}: ButtonProps) {
  return (
    <BaseButton
      type={type}
      className={cn(buttonVariants({ variant, size, fullWidth }), className)}
      {...props}
    />
  );
}

type ButtonLinkAnchorProps = Omit<
  React.AnchorHTMLAttributes<HTMLAnchorElement>,
  "className"
> &
  VariantProps<typeof buttonVariants> & {
    className?: string;
    ref?: React.Ref<HTMLAnchorElement>;
  };

function ButtonLinkBase({
  variant,
  size,
  className,
  ...props
}: ButtonLinkAnchorProps) {
  return (
    <a
      className={cn(buttonVariants({ variant, size }), className)}
      {...props}
    />
  );
}

const CreatedButtonLink = createLink(ButtonLinkBase);

export const ButtonLink: LinkComponent<typeof ButtonLinkBase> = (props) => (
  <CreatedButtonLink {...props} />
);

export type FilterPillProps = Omit<
  React.ComponentPropsWithRef<typeof BaseButton>,
  "className"
> &
  VariantProps<typeof filterPillVariants> & {
    className?: string;
  };

export function FilterPill({
  active,
  size,
  className,
  type = "button",
  ...props
}: FilterPillProps) {
  return (
    <BaseButton
      type={type}
      aria-pressed={active ?? false}
      className={cn(filterPillVariants({ active, size }), className)}
      {...props}
    />
  );
}

export type InputProps = Omit<
  React.ComponentPropsWithRef<typeof BaseInput>,
  "className" | "size"
> &
  VariantProps<typeof inputVariants> & {
    className?: string;
  };

export function Input({ mono, size, className, ...props }: InputProps) {
  return (
    <BaseInput
      className={cn(inputVariants({ mono, size }), className)}
      {...props}
    />
  );
}

export type TextareaProps = React.TextareaHTMLAttributes<HTMLTextAreaElement> &
  VariantProps<typeof inputVariants>;

export function Textarea({ mono, size, className, ...props }: TextareaProps) {
  return (
    <Field.Control
      render={
        <textarea
          className={cn(inputVariants({ mono, size }), className)}
          {...props}
        />
      }
    />
  );
}

export function Form({
  className,
  ...props
}: Omit<React.ComponentPropsWithRef<typeof BaseForm>, "className"> & {
  className?: string;
}) {
  return <BaseForm className={cn("space-y-4", className)} {...props} />;
}

export function FormField({
  label,
  description,
  error,
  htmlFor,
  className,
  children,
}: {
  label: React.ReactNode;
  description?: React.ReactNode;
  error?: React.ReactNode;
  htmlFor?: string;
  className?: string;
  children: React.ReactNode;
}) {
  const styles = fieldVariants();
  return (
    <Field.Root className={cn(styles.root(), className)}>
      <Field.Label htmlFor={htmlFor} className={styles.label()}>
        {label}
      </Field.Label>
      {children}
      {description && (
        <Field.Description className={styles.description()}>
          {description}
        </Field.Description>
      )}
      {error && (
        <Field.Error match className={styles.error()}>
          {error}
        </Field.Error>
      )}
    </Field.Root>
  );
}

export interface SelectOption<T extends string> {
  value: T;
  label: string;
}

export function Select<T extends string>({
  value,
  onValueChange,
  options,
  ariaLabel,
  id,
  fullWidth,
  className,
}: {
  value: T;
  onValueChange: (value: T) => void;
  options: readonly SelectOption<T>[];
  ariaLabel?: string;
  id?: string;
  fullWidth?: boolean;
  className?: string;
}) {
  const styles = selectVariants({ fullWidth });
  const items = options.map((opt) => ({ value: opt.value, label: opt.label }));

  return (
    <BaseSelect.Root
      items={items}
      value={value}
      onValueChange={(next) => {
        if (next !== null) {
          onValueChange(next as T);
        }
      }}
    >
      <BaseSelect.Trigger
        id={id}
        aria-label={ariaLabel}
        className={cn(styles.trigger(), className)}
      >
        <BaseSelect.Value className={styles.value()} />
        <BaseSelect.Icon className={styles.icon()}>
          <ChevronDown className="w-3.5 h-3.5" />
        </BaseSelect.Icon>
      </BaseSelect.Trigger>
      <BaseSelect.Portal>
        <BaseSelect.Positioner
          sideOffset={6}
          align="start"
          alignItemWithTrigger={false}
          className="z-[60]"
        >
          <BaseSelect.Popup className={styles.popup()}>
            <BaseSelect.List className={styles.list()}>
              {options.map((opt) => (
                <BaseSelect.Item
                  key={opt.value}
                  value={opt.value}
                  className={styles.item()}
                >
                  <BaseSelect.ItemText>{opt.label}</BaseSelect.ItemText>
                  <BaseSelect.ItemIndicator className={styles.indicator()}>
                    <Check className="w-3.5 h-3.5" />
                  </BaseSelect.ItemIndicator>
                </BaseSelect.Item>
              ))}
            </BaseSelect.List>
          </BaseSelect.Popup>
        </BaseSelect.Positioner>
      </BaseSelect.Portal>
    </BaseSelect.Root>
  );
}

export function Switch({
  checked,
  onCheckedChange,
  ariaLabel,
}: {
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  ariaLabel?: string;
}) {
  const styles = switchVariants({ checked });
  return (
    <BaseSwitch.Root
      checked={checked}
      onCheckedChange={onCheckedChange}
      aria-label={ariaLabel}
      className={styles.root()}
    >
      <BaseSwitch.Thumb className={styles.thumb()} />
    </BaseSwitch.Root>
  );
}

export function Slider({
  value,
  min,
  max,
  step = 1,
  onValueChange,
  ariaLabel,
  className,
}: {
  value: number;
  min: number;
  max: number;
  step?: number;
  onValueChange: (val: number) => void;
  ariaLabel?: string;
  className?: string;
}) {
  const styles = sliderVariants({ variant: "default" });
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
      className={cn(styles.root(), className)}
    >
      <BaseSlider.Control className={styles.control()}>
        <BaseSlider.Track className={styles.track()}>
          <BaseSlider.Indicator className={styles.indicator()} />
        </BaseSlider.Track>
        <BaseSlider.Thumb
          getAriaLabel={ariaLabel ? () => ariaLabel : undefined}
          className={styles.thumb()}
        />
      </BaseSlider.Control>
    </BaseSlider.Root>
  );
}

export function ProgressBar({
  value,
  size,
  ariaLabel,
  className,
}: {
  value: number;
  size?: VariantProps<typeof progressVariants>["size"];
  ariaLabel?: string;
  className?: string;
}) {
  const styles = progressVariants({ size });
  const clamped = Math.min(100, Math.max(0, value));
  return (
    <Progress.Root
      value={clamped}
      aria-label={ariaLabel}
      className={cn(styles.root(), className)}
    >
      <Progress.Track className={styles.track()}>
        <Progress.Indicator className={styles.indicator()} />
      </Progress.Track>
    </Progress.Root>
  );
}

export function Divider({
  orientation = "horizontal",
  className,
}: {
  orientation?: "horizontal" | "vertical";
  className?: string;
}) {
  return (
    <Separator
      orientation={orientation}
      className={cn(separatorVariants({ orientation }), className)}
    />
  );
}

export function ProfileAvatar({
  src,
  alt,
  initials,
  color,
  size,
  className,
}: {
  src?: string | null;
  alt?: string;
  initials: string;
  color: string;
  size?: VariantProps<typeof avatarVariants>["size"];
  className?: string;
}) {
  const styles = avatarVariants({ size });
  return (
    <Avatar.Root
      style={{ borderColor: color, color }}
      className={cn(styles.root(), className)}
    >
      {src && (
        <Avatar.Image src={src} alt={alt ?? ""} className={styles.image()} />
      )}
      <Avatar.Fallback className={styles.fallback()}>
        {initials}
      </Avatar.Fallback>
    </Avatar.Root>
  );
}

export function Surface({
  variant,
  radius,
  padding,
  interactive,
  className,
  children,
  ...props
}: React.HTMLAttributes<HTMLDivElement> &
  VariantProps<typeof surfaceVariants>) {
  return (
    <div
      className={cn(
        surfaceVariants({ variant, radius, padding, interactive }),
        className,
      )}
      {...props}
    >
      {children}
    </div>
  );
}

export function Badge({
  tone,
  shape,
  mono,
  className,
  children,
}: VariantProps<typeof badgeVariants> & {
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <span className={cn(badgeVariants({ tone, shape, mono }), className)}>
      {children}
    </span>
  );
}

export function StatusPill({
  status,
  fullWidth,
  className,
  children,
}: VariantProps<typeof statusPillVariants> & {
  className?: string;
  children: React.ReactNode;
}) {
  const styles = statusPillVariants({ status, fullWidth });
  return (
    <span className={cn(styles.root(), className)}>
      <span className={styles.dot()} />
      {children}
    </span>
  );
}

export function Dialog({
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
  const styles = dialogVariants({ variant: "modal" });
  return (
    <BaseDialog.Root open={open} onOpenChange={onOpenChange}>
      <BaseDialog.Portal>
        <BaseDialog.Backdrop className={styles.backdrop()} />
        <BaseDialog.Popup className={cn(styles.popup(), maxWidth)}>
          <div className={styles.header()}>
            <div>
              <BaseDialog.Title className={styles.title()}>
                {title}
              </BaseDialog.Title>
              {description && (
                <BaseDialog.Description className={styles.description()}>
                  {description}
                </BaseDialog.Description>
              )}
            </div>
            <BaseDialog.Close className={styles.close()}>
              <Xmark className="w-4 h-4" />
            </BaseDialog.Close>
          </div>
          {children}
        </BaseDialog.Popup>
      </BaseDialog.Portal>
    </BaseDialog.Root>
  );
}

export function Sheet({
  open,
  onOpenChange,
  title,
  children,
  className,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  children: React.ReactNode;
  className?: string;
}) {
  const styles = dialogVariants({ variant: "sheet" });
  return (
    <BaseDialog.Root open={open} onOpenChange={onOpenChange}>
      <BaseDialog.Portal>
        <BaseDialog.Backdrop className={styles.backdrop()} />
        <BaseDialog.Popup className={cn(styles.popup(), className)}>
          <BaseDialog.Title className="sr-only">{title}</BaseDialog.Title>
          {children}
        </BaseDialog.Popup>
      </BaseDialog.Portal>
    </BaseDialog.Root>
  );
}

export function TooltipProvider({
  delay = 400,
  closeDelay = 0,
  timeout = 350,
  children,
}: {
  delay?: number;
  closeDelay?: number;
  timeout?: number;
  children: React.ReactNode;
}) {
  return (
    <BaseTooltip.Provider
      delay={delay}
      closeDelay={closeDelay}
      timeout={timeout}
    >
      {children}
    </BaseTooltip.Provider>
  );
}

export function Tooltip({
  content,
  side = "top",
  sideOffset = 8,
  container,
  children,
}: {
  content: React.ReactNode;
  side?: "top" | "bottom" | "left" | "right";
  sideOffset?: number;
  container?: React.RefObject<HTMLElement | null> | HTMLElement | null;
  children: React.ReactElement;
}) {
  const styles = tooltipVariants();
  return (
    <BaseTooltip.Root>
      <BaseTooltip.Trigger render={children} />
      <BaseTooltip.Portal container={container}>
        <BaseTooltip.Positioner
          side={side}
          sideOffset={sideOffset}
          className="z-[60]"
        >
          <BaseTooltip.Popup className={styles.popup()}>
            {content}
          </BaseTooltip.Popup>
        </BaseTooltip.Positioner>
      </BaseTooltip.Portal>
    </BaseTooltip.Root>
  );
}

export interface SegmentedTabItem<T extends string> {
  value: T;
  label: React.ReactNode;
  testId?: string;
  ariaLabel?: string;
}

export function SegmentedTabs<T extends string>({
  items,
  value,
  onChange,
  layout = "inline",
  size = "sm",
  pill = false,
  className,
}: {
  items: readonly SegmentedTabItem<T>[];
  value: T;
  onChange: (value: T) => void;
  layout?: "grid" | "inline";
  size?: "sm" | "md";
  pill?: boolean;
  className?: string;
}) {
  const listRef = useRef<HTMLDivElement>(null);
  const overlayRef = useRef<HTMLDivElement>(null);
  const tabRefs = useRef<Array<HTMLElement | null>>([]);
  const styles = segmentedTabsVariants({ layout, size, pill });

  const radiusPx = pill ? 999 : size === "md" ? 12 : 8;
  const gridStyle =
    layout === "grid"
      ? { gridTemplateColumns: `repeat(${items.length}, minmax(0, 1fr))` }
      : undefined;

  const syncClip = useCallback(() => {
    const container = listRef.current;
    const overlay = overlayRef.current;
    const idx = items.findIndex((i) => i.value === value);
    const activeTab = tabRefs.current[idx];
    if (!container || !overlay || !activeTab) return;

    const cRect = container.getBoundingClientRect();
    const bRect = activeTab.getBoundingClientRect();
    const left = Math.max(0, bRect.left - cRect.left);
    const right = Math.max(0, cRect.right - bRect.right);
    const top = Math.max(0, bRect.top - cRect.top);
    const bottom = Math.max(0, cRect.bottom - bRect.bottom);
    overlay.style.clipPath = `inset(${top}px ${right}px ${bottom}px ${left}px round ${radiusPx}px)`;
  }, [items, value, radiusPx]);

  useLayoutEffect(() => {
    syncClip();
    const overlay = overlayRef.current;
    if (!overlay || overlay.dataset.ready === "true") return undefined;
    const raf = window.requestAnimationFrame(() => {
      if (overlayRef.current) {
        overlayRef.current.dataset.ready = "true";
      }
    });
    return () => window.cancelAnimationFrame(raf);
  }, [syncClip]);

  useEffect(() => {
    const container = listRef.current;
    if (!container || typeof ResizeObserver === "undefined") return undefined;
    const observer = new ResizeObserver(() => syncClip());
    observer.observe(container);
    return () => observer.disconnect();
  }, [syncClip]);

  return (
    <Tabs.Root
      value={value}
      onValueChange={(next) => {
        if (next !== null) {
          onChange(next as T);
        }
      }}
    >
      <Tabs.List
        ref={listRef}
        style={gridStyle}
        className={cn(styles.list(), className)}
      >
        {items.map((item, idx) => (
          <Tabs.Tab
            key={item.value}
            value={item.value}
            ref={(el) => {
              tabRefs.current[idx] = el;
            }}
            data-testid={item.testId}
            aria-label={item.ariaLabel}
            className={styles.tab()}
          >
            {item.label}
          </Tabs.Tab>
        ))}

        <div
          ref={overlayRef}
          aria-hidden="true"
          data-ready="false"
          style={gridStyle}
          className={styles.overlay()}
        >
          {items.map((item) => (
            <div key={item.value} className={styles.overlayTab()}>
              {item.label}
            </div>
          ))}
        </div>
      </Tabs.List>
    </Tabs.Root>
  );
}

export function HoldToConfirmButton({
  onConfirm,
  children,
  holdMs = 900,
  disabled = false,
  size = "xs",
  className,
  ariaLabel,
  hint = "Hold to confirm",
}: {
  onConfirm: () => void;
  children: React.ReactNode;
  holdMs?: number;
  disabled?: boolean;
  size?: VariantProps<typeof holdButtonVariants>["size"];
  className?: string;
  ariaLabel?: string;
  hint?: string;
}) {
  const timerRef = useRef<number | null>(null);
  const startedAtRef = useRef<number | null>(null);
  const activePointerIdRef = useRef<number | null>(null);
  const [holding, setHolding] = useState(false);
  const styles = holdButtonVariants({ size });

  const cancelHold = useCallback(
    (showHint: boolean) => {
      if (timerRef.current !== null) {
        window.clearTimeout(timerRef.current);
        timerRef.current = null;
      }
      const startedAt = startedAtRef.current;
      startedAtRef.current = null;
      activePointerIdRef.current = null;
      setHolding(false);
      if (showHint && startedAt !== null && Date.now() - startedAt < holdMs) {
        toast(hint, { duration: 1500 });
      }
    },
    [holdMs, hint],
  );

  const startHold = useCallback(() => {
    if (disabled || timerRef.current !== null) return;
    startedAtRef.current = Date.now();
    setHolding(true);
    timerRef.current = window.setTimeout(() => {
      timerRef.current = null;
      startedAtRef.current = null;
      activePointerIdRef.current = null;
      setHolding(false);
      onConfirm();
    }, holdMs);
  }, [disabled, holdMs, onConfirm]);

  useEffect(() => {
    return () => {
      if (timerRef.current !== null) {
        window.clearTimeout(timerRef.current);
      }
    };
  }, []);

  return (
    <BaseButton
      type="button"
      disabled={disabled}
      aria-label={ariaLabel}
      data-holding={holding ? "true" : "false"}
      onPointerDown={(e) => {
        if (disabled || e.button !== 0 || activePointerIdRef.current !== null) {
          return;
        }
        activePointerIdRef.current = e.pointerId;
        e.currentTarget.setPointerCapture(e.pointerId);
        startHold();
      }}
      onPointerMove={(e) => {
        if (activePointerIdRef.current !== e.pointerId) return;
        const rect = e.currentTarget.getBoundingClientRect();
        const outside =
          e.clientX < rect.left ||
          e.clientX > rect.right ||
          e.clientY < rect.top ||
          e.clientY > rect.bottom;
        if (outside) {
          cancelHold(false);
        }
      }}
      onPointerUp={(e) => {
        if (activePointerIdRef.current !== e.pointerId) return;
        cancelHold(true);
      }}
      onPointerCancel={(e) => {
        if (activePointerIdRef.current !== e.pointerId) return;
        cancelHold(false);
      }}
      onLostPointerCapture={() => {
        if (activePointerIdRef.current !== null) {
          cancelHold(false);
        }
      }}
      onKeyDown={(e) => {
        if ((e.key === "Enter" || e.key === " ") && !e.repeat) {
          e.preventDefault();
          startHold();
        }
      }}
      onKeyUp={(e) => {
        if (e.key === "Enter" || e.key === " ") {
          cancelHold(true);
        }
      }}
      onBlur={() => cancelHold(false)}
      className={cn(styles.root(), className)}
    >
      <span className={styles.label()}>{children}</span>
      <span
        aria-hidden="true"
        style={holding ? { transitionDuration: `${holdMs}ms` } : undefined}
        className={styles.fill()}
      >
        {children}
      </span>
    </BaseButton>
  );
}

export function PageHeader({
  icon: Icon,
  title,
  subtitle,
  subtitleMono = false,
  actions,
}: {
  icon?: React.ComponentType<{ className?: string }>;
  title: string;
  subtitle?: React.ReactNode;
  subtitleMono?: boolean;
  actions?: React.ReactNode;
}) {
  return (
    <div className="flex flex-wrap items-end justify-between gap-4">
      <div>
        <h1 className="text-2xl font-bold tracking-tight flex items-center gap-2.5 text-ink">
          {Icon && <Icon className="w-5 h-5 text-accent" />}
          {title}
        </h1>
        {subtitle && (
          <p
            className={cn(
              "text-ink-subtle mt-1",
              subtitleMono ? "font-mono tabular-nums text-[11px]" : "text-xs",
            )}
          >
            {subtitle}
          </p>
        )}
      </div>
      {actions}
    </div>
  );
}

export function Skeleton({
  shape,
  className,
}: VariantProps<typeof skeletonVariants> & { className?: string }) {
  return <div className={cn(skeletonVariants({ shape }), className)} />;
}

const SKELETON_KEYS = [
  "sk-1",
  "sk-2",
  "sk-3",
  "sk-4",
  "sk-5",
  "sk-6",
  "sk-7",
  "sk-8",
  "sk-9",
  "sk-10",
  "sk-11",
  "sk-12",
] as const;

export function SwapLabel({
  active,
  options,
  className,
}: {
  active: string;
  options: readonly string[];
  className?: string;
}) {
  return (
    <span className={cn("aether-swap-label", className)}>
      {options.map((opt) => {
        const isActive = opt === active;
        return (
          <span
            key={opt}
            aria-hidden={isActive ? undefined : true}
            className={
              isActive ? undefined : "invisible select-none pointer-events-none"
            }
          >
            {opt}
          </span>
        );
      })}
      <span className="sr-only" aria-live="polite">
        {active}
      </span>
    </span>
  );
}

export function PosterGridSkeleton({ count = 12 }: { count?: number }) {
  return (
    <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-4">
      {SKELETON_KEYS.slice(0, count).map((key) => (
        <div key={key} className="space-y-2">
          <Skeleton shape="poster" />
          <div className="px-0.5 space-y-1">
            <div className="h-4 w-3/4 rounded aether-skeleton" />
            <div className="h-[15px] w-1/2 rounded aether-skeleton" />
          </div>
        </div>
      ))}
    </div>
  );
}

export function EmptyState({
  icon: Icon,
  message,
  action,
  className = "p-12",
}: {
  icon?: React.ComponentType<{ className?: string }>;
  message: React.ReactNode;
  action?: React.ReactNode;
  className?: string;
}) {
  return (
    <Surface
      variant="card"
      radius="3xl"
      padding="none"
      className={cn("text-center space-y-3", className)}
    >
      {Icon && <Icon className="w-8 h-8 mx-auto text-ink-faint" />}
      <p className="text-xs text-ink-subtle">{message}</p>
      {action}
    </Surface>
  );
}
