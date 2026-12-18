import { type HTMLAttributes } from 'react';
import { cva, type VariantProps } from 'class-variance-authority';
import { cn } from '../../lib/utils';

const alertVariants = cva('rounded-lg border px-4 py-3 text-xs', {
  variants: {
    variant: {
      default: 'border-border bg-secondary/50 text-foreground',
      destructive:
        'border-red-500/30 bg-red-500/10 text-red-700 dark:text-red-300',
      info: 'border-sky-500/30 bg-sky-500/10 text-sky-800 dark:text-sky-200',
      success:
        'border-emerald-500/30 bg-emerald-500/10 text-emerald-800 dark:text-emerald-200',
    },
  },
  defaultVariants: {
    variant: 'default',
  },
});

export interface AlertProps
  extends HTMLAttributes<HTMLDivElement>,
    VariantProps<typeof alertVariants> {}

export function Alert({ className, variant, ...props }: AlertProps) {
  return <div role="alert" className={cn(alertVariants({ variant }), className)} {...props} />;
}
