import * as React from "react";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "@/lib/utils";

const badgeVariants = cva(
  "inline-flex items-center gap-1 rounded-full px-3 py-1 text-xs font-semibold transition-colors",
  {
    variants: {
      variant: {
        default: "bg-[#1C1B1F] text-white",
        sand: "bg-[#F3ECE4] text-[#4D4137]",
        mint: "bg-[#B9EAEB] text-[#14474A]",
        lavender: "bg-[#D8D1F8] text-[#35266B]",
        coral: "bg-[#F2647D] text-white",
        outline: "border border-[#E5DDD4] bg-white text-[#1C1B1F]",
      },
    },
    defaultVariants: {
      variant: "outline",
    },
  },
);

export interface BadgeProps
  extends React.HTMLAttributes<HTMLSpanElement>,
    VariantProps<typeof badgeVariants> {}

function Badge({ className, variant, ...props }: BadgeProps) {
  return (
    <span className={cn(badgeVariants({ variant }), className)} {...props} />
  );
}

export { Badge, badgeVariants };
