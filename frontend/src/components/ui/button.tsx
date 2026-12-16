import * as React from "react";
import { Slot } from "@radix-ui/react-slot";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "@/lib/utils";

const buttonVariants = cva(
  "inline-flex items-center justify-center gap-2 whitespace-nowrap rounded-full text-sm font-semibold transition-all active:scale-[0.98] disabled:pointer-events-none disabled:opacity-50 outline-none focus-visible:ring-2 focus-visible:ring-[#F2647D]/60 focus-visible:ring-offset-2 cursor-pointer",
  {
    variants: {
      variant: {
        default: "bg-[#1C1B1F] text-white hover:bg-[#312F36] shadow-sm",
        coral:
          "bg-[#F2647D] text-white hover:bg-[#E04F69] shadow-md shadow-[#F2647D]/25",
        sand: "bg-[#F3ECE4] text-[#1C1B1F] hover:bg-[#E8DDD0]",
        mint: "bg-[#B9EAEB] text-[#14474A] hover:bg-[#A4E0E2]",
        lavender: "bg-[#D8D1F8] text-[#35266B] hover:bg-[#C8BEF5]",
        outline:
          "border border-[#E5DDD4] bg-white text-[#1C1B1F] hover:bg-[#FAF7F3]",
        ghost: "text-[#1C1B1F] hover:bg-[#F3ECE4]/70",
        destructive: "bg-red-500 text-white hover:bg-red-600",
      },
      size: {
        default: "h-11 px-5 py-2.5",
        sm: "h-9 px-3.5 text-xs",
        lg: "h-12 px-6 text-base",
        icon: "size-10",
        "icon-sm": "size-9",
      },
    },
    defaultVariants: {
      variant: "default",
      size: "default",
    },
  },
);

export interface ButtonProps
  extends React.ButtonHTMLAttributes<HTMLButtonElement>,
    VariantProps<typeof buttonVariants> {
  asChild?: boolean;
}

const Button = React.forwardRef<HTMLButtonElement, ButtonProps>(
  ({ className, variant, size, asChild = false, ...props }, ref) => {
    const Comp = asChild ? Slot : "button";
    return (
      <Comp
        className={cn(buttonVariants({ variant, size, className }))}
        ref={ref}
        {...props}
      />
    );
  },
);
Button.displayName = "Button";

export { Button, buttonVariants };
