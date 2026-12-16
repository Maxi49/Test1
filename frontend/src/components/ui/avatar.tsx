import { cn } from "@/lib/utils";

const PALETTES = [
  "bg-[#B9EAEB] text-[#14474A]",
  "bg-[#D8D1F8] text-[#35266B]",
  "bg-[#FBD3DA] text-[#7A1E31]",
  "bg-[#F3ECE4] text-[#4D4137]",
  "bg-[#D9EFE2] text-[#1B4F32]",
];

function getInitials(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean);
  if (parts.length === 0) return "?";
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
  return `${parts[0][0]}${parts[parts.length - 1][0]}`.toUpperCase();
}

function pickPalette(seed: string): string {
  let hash = 0;
  for (let i = 0; i < seed.length; i++) {
    hash = (hash * 31 + seed.charCodeAt(i)) >>> 0;
  }
  return PALETTES[hash % PALETTES.length];
}

export interface EditorialAvatarProps {
  name: string;
  seed?: string;
  size?: "sm" | "md" | "lg" | "xl";
  className?: string;
}

const SIZE_CLASSES = {
  sm: "size-8 text-xs",
  md: "size-10 text-sm",
  lg: "size-14 text-lg",
  xl: "size-18 text-2xl",
};

export function EditorialAvatar({
  name,
  seed,
  size = "md",
  className,
}: EditorialAvatarProps) {
  return (
    <div
      className={cn(
        "inline-flex shrink-0 items-center justify-center rounded-full font-editorial font-semibold select-none ring-2 ring-white shadow-sm",
        SIZE_CLASSES[size],
        pickPalette(seed ?? name),
        className,
      )}
      aria-hidden="true"
    >
      {getInitials(name)}
    </div>
  );
}
