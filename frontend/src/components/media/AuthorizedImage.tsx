import { ImageOff } from "lucide-react";
import { useAuthorizedMediaUrl } from "@/hooks/useAuthorizedMediaUrl";
import { cn } from "@/lib/utils";

export interface AuthorizedImageProps {
  url?: string | null;
  lat?: number;
  lng?: number;
  alt: string;
  className?: string;
  imgClassName?: string;
}

export function AuthorizedImage({
  url,
  lat,
  lng,
  alt,
  className,
  imgClassName,
}: AuthorizedImageProps) {
  const { objectUrl, loading, error } = useAuthorizedMediaUrl(url, lat, lng);

  if (loading) {
    return (
      <div
        className={cn(
          "animate-pulse bg-gradient-to-br from-[#F3ECE4] via-[#EFE6DC] to-[#E6DACB]",
          className,
        )}
        aria-label="Cargando imagen"
      />
    );
  }

  if (error || !objectUrl) {
    return (
      <div
        className={cn(
          "flex items-center justify-center bg-[#F3ECE4] text-[#9A949E]",
          className,
        )}
        aria-label={alt}
      >
        <ImageOff className="size-5" />
      </div>
    );
  }

  return (
    <img
      src={objectUrl}
      alt={alt}
      className={cn("h-full w-full object-cover", imgClassName, className)}
      draggable={false}
    />
  );
}
