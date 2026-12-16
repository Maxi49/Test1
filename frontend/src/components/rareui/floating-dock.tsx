import type { ReactNode } from "react";
import { motion } from "motion/react";
import { cn } from "@/lib/utils";

export interface DockItem<T extends string> {
  id: T;
  label: string;
  icon: ReactNode;
  badge?: number;
}

export interface FloatingDockProps<T extends string> {
  items: DockItem<T>[];
  activeId: T;
  onChange: (id: T) => void;
  className?: string;
}

/**
 * RareUI-inspired spring-physics floating navigation dock for AirNotes' 3 views
 * (Perfil / Mapa / Amigos). Positioned cleanly over the bottom safe area so
 * horizontal map panning never collides with screen switching.
 */
export function FloatingDock<T extends string>({
  items,
  activeId,
  onChange,
  className,
}: FloatingDockProps<T>) {
  return (
    <nav
      aria-label="Navegación principal"
      className={cn(
        "pointer-events-auto inline-flex items-center gap-1 rounded-full border border-[#E8E1D9]/90 bg-white/95 p-1.5 shadow-[0_12px_36px_rgba(28,27,31,0.14)] backdrop-blur-md",
        className,
      )}
    >
      {items.map((item) => {
        const isActive = item.id === activeId;
        return (
          <button
            key={item.id}
            type="button"
            onClick={() => onChange(item.id)}
            aria-current={isActive ? "page" : undefined}
            className={cn(
              "relative flex items-center gap-2 rounded-full px-4 py-2.5 text-xs font-semibold transition-colors cursor-pointer select-none",
              isActive
                ? "text-white"
                : "text-[#6E6A75] hover:text-[#1C1B1F]",
            )}
          >
            {isActive && (
              <motion.span
                layoutId="airnotes-dock-active-pill"
                transition={{ type: "spring", stiffness: 420, damping: 30 }}
                className="absolute inset-0 rounded-full bg-[#1C1B1F] shadow-sm"
              />
            )}
            <span className="relative z-10 flex items-center gap-1.5">
              {item.icon}
              <span>{item.label}</span>
            </span>
            {item.badge !== undefined && item.badge > 0 && (
              <span
                className={cn(
                  "relative z-10 inline-flex min-w-[18px] items-center justify-center rounded-full px-1.5 py-0.5 text-[10px] font-bold leading-none",
                  isActive
                    ? "bg-[#F2647D] text-white"
                    : "bg-[#F2647D] text-white",
                )}
              >
                {item.badge > 9 ? "9+" : item.badge}
              </span>
            )}
          </button>
        );
      })}
    </nav>
  );
}
