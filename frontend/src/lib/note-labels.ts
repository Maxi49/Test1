import type { NoteVisibility } from "@/types/api";

export interface VisibilityMeta {
  value: NoteVisibility;
  shortLabel: string;
  label: string;
  description: string;
  pillBg: string;
  pillText: string;
}

export const VISIBILITY_META: Record<NoteVisibility, VisibilityMeta> = {
  PUBLIC_GLOBAL: {
    value: "PUBLIC_GLOBAL",
    shortLabel: "Global",
    label: "Pública global",
    description: "Visible y legible para todos desde cualquier lugar.",
    pillBg: "bg-[#B9EAEB]",
    pillText: "text-[#14474A]",
  },
  PUBLIC_ONSITE: {
    value: "PUBLIC_ONSITE",
    shortLabel: "En sitio",
    label: "Pública en sitio",
    description: "Pin visible para todos; se desbloquea a menos de 150 m.",
    pillBg: "bg-[#B9EAEB]",
    pillText: "text-[#14474A]",
  },
  FRIENDS_ONLY: {
    value: "FRIENDS_ONLY",
    shortLabel: "Solo amigos",
    label: "Solo amigos",
    description: "Solo tus amigos ven el pin y la desbloquean en el lugar.",
    pillBg: "bg-[#D8D1F8]",
    pillText: "text-[#35266B]",
  },
  PRIVATE_TOTAL: {
    value: "PRIVATE_TOTAL",
    shortLabel: "Privada",
    label: "Privada total",
    description: "Solo vos podés ver y leer esta nota en tu mapa y perfil.",
    pillBg: "bg-[#F3ECE4]",
    pillText: "text-[#4D4137]",
  },
};

export const VISIBILITY_OPTIONS: VisibilityMeta[] = [
  VISIBILITY_META.PUBLIC_GLOBAL,
  VISIBILITY_META.PUBLIC_ONSITE,
  VISIBILITY_META.FRIENDS_ONLY,
  VISIBILITY_META.PRIVATE_TOTAL,
];
