import * as React from "react";
import { cn } from "@/lib/utils";

const Textarea = React.forwardRef<
  HTMLTextAreaElement,
  React.TextareaHTMLAttributes<HTMLTextAreaElement>
>(({ className, ...props }, ref) => {
  return (
    <textarea
      className={cn(
        "flex min-h-[104px] w-full rounded-2xl border border-[#E5DDD4] bg-[#FAF8F5] px-4 py-3 text-sm text-[#1C1B1F] placeholder:text-[#9A949E] transition-colors focus-visible:border-[#1C1B1F] focus-visible:bg-white focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#F2647D]/20 disabled:cursor-not-allowed disabled:opacity-50 resize-none",
        className,
      )}
      ref={ref}
      {...props}
    />
  );
});
Textarea.displayName = "Textarea";

export { Textarea };
