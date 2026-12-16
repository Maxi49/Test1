import { Headphones, Loader2, VolumeX } from "lucide-react";
import { useAuthorizedMediaUrl } from "@/hooks/useAuthorizedMediaUrl";
import { VoiceNote } from "@/components/rareui/voice-note";
import { cn } from "@/lib/utils";

export interface AuthorizedAudioPlayerProps {
  url: string;
  lat?: number;
  lng?: number;
  sizeBytes?: number;
  className?: string;
}

export function AuthorizedAudioPlayer({
  url,
  lat,
  lng,
  sizeBytes,
  className,
}: AuthorizedAudioPlayerProps) {
  const { objectUrl, loading, error } = useAuthorizedMediaUrl(url, lat, lng);

  const seed = Math.max(
    1,
    url.split("").reduce((acc, ch) => (acc * 31 + ch.charCodeAt(0)) % 997, 7),
  );

  return (
    <div
      className={cn(
        "rounded-[24px] bg-[#F3ECE4] p-3.5 border border-[#E8DDD0]/80",
        className,
      )}
    >
      <div className="mb-2.5 flex items-center justify-between px-1">
        <span className="inline-flex items-center gap-1.5 text-xs font-semibold text-[#4D4137]">
          <Headphones className="size-3.5 text-[#F2647D]" />
          Nota de voz
        </span>
        {sizeBytes !== undefined && (
          <span className="text-[11px] font-medium text-[#6E6A75]">
            {Math.max(1, Math.round(sizeBytes / 1024))} KB · M4A
          </span>
        )}
      </div>

      {loading && (
        <div className="flex h-12 items-center justify-center gap-2 rounded-full bg-white/80 text-xs font-medium text-[#6E6A75]">
          <Loader2 className="size-4 animate-spin text-[#F2647D]" />
          Cargando audio...
        </div>
      )}

      {error && !loading && (
        <div className="flex h-12 items-center justify-center gap-2 rounded-full bg-white/80 text-xs font-medium text-[#6E6A75]">
          <VolumeX className="size-4 text-[#F2647D]" />
          No se pudo reproducir el audio
        </div>
      )}

      {objectUrl && !loading && (
        <div className="flex justify-center">
          <VoiceNote
            key={objectUrl}
            src={objectUrl}
            accent="#F2647D"
            size="md"
            bars={34}
            seed={seed}
            seekable
            className="w-full max-w-full"
          />
        </div>
      )}
    </div>
  );
}
