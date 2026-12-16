import { useCallback, useEffect, useRef, useState } from "react";
import { Camera, RefreshCw, Upload, X } from "lucide-react";
import { Button } from "@/components/ui/button";

export interface InAppCameraCaptureProps {
  onCapture: (file: File) => void;
  onClose: () => void;
}

export function InAppCameraCapture({
  onCapture,
  onClose,
}: InAppCameraCaptureProps) {
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const streamRef = useRef<MediaStream | null>(null);
  const fallbackInputRef = useRef<HTMLInputElement | null>(null);

  const [facingMode, setFacingMode] = useState<"environment" | "user">(
    "environment",
  );
  const [streamReady, setStreamReady] = useState(false);
  const [cameraError, setCameraError] = useState<string | null>(null);

  const stopStream = useCallback(() => {
    if (streamRef.current) {
      for (const track of streamRef.current.getTracks()) {
        track.stop();
      }
      streamRef.current = null;
    }
  }, []);

  useEffect(() => {
    let active = true;

    async function startCamera() {
      stopStream();
      setStreamReady(false);
      setCameraError(null);

      if (
        typeof navigator === "undefined" ||
        !navigator.mediaDevices ||
        !navigator.mediaDevices.getUserMedia
      ) {
        setCameraError(
          "La cámara en vivo requiere HTTPS o permisos del navegador. Podés usar el disparo nativo del dispositivo.",
        );
        return;
      }

      try {
        const stream = await navigator.mediaDevices.getUserMedia({
          video: {
            facingMode: { ideal: facingMode },
            width: { ideal: 1280 },
            height: { ideal: 1280 },
          },
          audio: false,
        });
        if (!active) {
          stream.getTracks().forEach((t) => t.stop());
          return;
        }
        streamRef.current = stream;
        if (videoRef.current) {
          videoRef.current.srcObject = stream;
          await videoRef.current.play();
        }
        setStreamReady(true);
      } catch {
        if (!active) return;
        setCameraError(
          "No se pudo abrir la cámara en vivo. Usá el botón inferior para sacar la foto desde tu dispositivo.",
        );
      }
    }

    void startCamera();

    return () => {
      active = false;
      stopStream();
    };
  }, [facingMode, stopStream]);

  const handleCapture = () => {
    const video = videoRef.current;
    if (!video || !streamReady) return;

    const width = video.videoWidth || 1080;
    const height = video.videoHeight || 1080;
    const canvas = document.createElement("canvas");
    canvas.width = width;
    canvas.height = height;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;

    ctx.drawImage(video, 0, 0, width, height);
    canvas.toBlob(
      (blob) => {
        if (!blob) return;
        const file = new File([blob], `airnotes-cam-${Date.now()}.jpg`, {
          type: "image/jpeg",
        });
        stopStream();
        onCapture(file);
      },
      "image/jpeg",
      0.9,
    );
  };

  const handleFallbackFile = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (file) {
      stopStream();
      onCapture(file);
    }
  };

  return (
    <div className="fixed inset-0 z-[70] flex flex-col bg-[#121114] text-white">
      <div className="pt-safe flex items-center justify-between px-4 py-3">
        <button
          type="button"
          onClick={() => {
            stopStream();
            onClose();
          }}
          className="flex size-10 items-center justify-center rounded-full bg-white/15 text-white backdrop-blur-md hover:bg-white/25 cursor-pointer"
          aria-label="Cerrar cámara"
        >
          <X className="size-5" />
        </button>

        <span className="text-xs font-semibold tracking-wider uppercase text-white/80">
          Cámara en la app
        </span>

        <button
          type="button"
          onClick={() =>
            setFacingMode((prev) =>
              prev === "environment" ? "user" : "environment",
            )
          }
          className="flex size-10 items-center justify-center rounded-full bg-white/15 text-white backdrop-blur-md hover:bg-white/25 cursor-pointer"
          aria-label="Cambiar cámara"
        >
          <RefreshCw className="size-4" />
        </button>
      </div>

      <div className="relative flex flex-1 items-center justify-center overflow-hidden px-4">
        {!cameraError ? (
          <video
            ref={videoRef}
            playsInline
            muted
            autoPlay
            className="h-full max-h-[70dvh] w-full max-w-[440px] rounded-[28px] object-cover bg-black/50"
          />
        ) : (
          <div className="max-w-xs rounded-[28px] bg-white/10 p-6 text-center backdrop-blur-md">
            <Camera className="mx-auto mb-3 size-10 text-[#B9EAEB]" />
            <p className="text-sm leading-relaxed text-white/90">
              {cameraError}
            </p>
            <Button
              type="button"
              variant="coral"
              className="mt-5 w-full"
              onClick={() => fallbackInputRef.current?.click()}
            >
              <Upload className="size-4" />
              Tomar / elegir foto
            </Button>
          </div>
        )}
      </div>

      <input
        ref={fallbackInputRef}
        type="file"
        accept="image/*"
        capture="environment"
        className="hidden"
        onChange={handleFallbackFile}
      />

      <div className="pb-safe flex items-center justify-center gap-6 px-6 py-6">
        <button
          type="button"
          onClick={() => fallbackInputRef.current?.click()}
          className="rounded-full bg-white/15 px-4 py-2 text-xs font-semibold text-white hover:bg-white/25 cursor-pointer"
        >
          Cámara nativa
        </button>

        <button
          type="button"
          disabled={!streamReady}
          onClick={handleCapture}
          aria-label="Capturar foto"
          className="flex size-18 items-center justify-center rounded-full border-4 border-white bg-[#F2647D] shadow-lg transition-transform active:scale-92 disabled:opacity-40 cursor-pointer"
        >
          <span className="size-13 rounded-full border-2 border-white/80" />
        </button>

        <div className="w-[100px]" />
      </div>
    </div>
  );
}
