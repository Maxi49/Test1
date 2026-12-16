import { useEffect, useId, useRef, type ReactNode } from "react";
import { AnimatePresence, motion } from "motion/react";
import { cn } from "@/lib/utils";

// Tracks open sheet stacking order so pressing Escape closes ONLY the topmost sheet
const openSheetStack: string[] = [];

export interface EditorialSheetProps {
  open: boolean;
  onClose: () => void;
  children: ReactNode;
  fullScreen?: boolean;
  className?: string;
  zIndexClass?: string;
}

export function EditorialSheet({
  open,
  onClose,
  children,
  fullScreen = false,
  className,
  zIndexClass = "z-40",
}: EditorialSheetProps) {
  const sheetId = useId();
  const onCloseRef = useRef(onClose);
  onCloseRef.current = onClose;

  useEffect(() => {
    if (!open) return;
    openSheetStack.push(sheetId);
    const onKeyDown = (e: KeyboardEvent) => {
      if (
        e.key === "Escape" &&
        openSheetStack[openSheetStack.length - 1] === sheetId
      ) {
        onCloseRef.current();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => {
      window.removeEventListener("keydown", onKeyDown);
      const idx = openSheetStack.lastIndexOf(sheetId);
      if (idx >= 0) openSheetStack.splice(idx, 1);
    };
  }, [open, sheetId]);

  return (
    <AnimatePresence>
      {open && (
        <div
          className={cn(
            "fixed inset-0 flex items-end justify-center sm:items-center",
            zIndexClass,
          )}
          role="dialog"
          aria-modal="true"
        >
          <motion.div
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.22 }}
            onClick={onClose}
            className="fixed inset-0 bg-[#1C1B1F]/45 backdrop-blur-[3px]"
          />

          <motion.div
            initial={{ y: "100%", opacity: 0.96 }}
            animate={{ y: 0, opacity: 1 }}
            exit={{ y: "100%", opacity: 0.96 }}
            transition={{ type: "spring", stiffness: 330, damping: 32 }}
            className={cn(
              "relative z-10 w-full overflow-hidden bg-white shadow-2xl",
              fullScreen
                ? "h-[100dvh] sm:h-[92dvh] sm:max-w-[460px] sm:rounded-[34px]"
                : "max-h-[92dvh] rounded-t-[32px] sm:max-w-[460px] sm:rounded-[32px]",
              className,
            )}
          >
            {children}
          </motion.div>
        </div>
      )}
    </AnimatePresence>
  );
}
