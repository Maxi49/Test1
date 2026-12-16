import * as React from "react";
import { cn } from "@/lib/utils";

const Input = React.forwardRef<
  HTMLInputElement,
  React.InputHTMLAttributes<HTMLInputElement>
>(({ className, type, ...props }, ref) => {
  return (
    <input
      type={type}
      className={cn(
        "flex h-11 w-full rounded-2xl border border-[#E5DDD4] bg-[#FAF8F5] px-4 py-2 text-sm text-[#1C1B1F] placeholder:text-[#9A949E] transition-colors focus-visible:border-[#1C1B1F] focus-visible:bg-white focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#F2647D]/20 disabled:cursor-not-allowed disabled:opacity-50",
        className,
      )}
      ref={ref}
      {...props}
    />
  );
});
Input.displayName = "Input";

export { Input };
