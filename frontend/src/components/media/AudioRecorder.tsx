import { useEffect, useMemo, useRef, useState } from "react";
import { Mic, RotateCcw, Square, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { VoiceNote } from "@/components/rareui/voice-note";

export interface AudioRecorderProps {
  audioFile: File | null;
  onChange: (file: File | null) => void;
  existingAudioLabel?: string | null;
  onRemoveExisting?: () => void;
}

function pickSupportedAudioMime(): { mimeType: string; extension: string } | null {
  if (typeof MediaRecorder === "undefined") return null;
  const candidates = [
    { mimeType: "audio/mp4", extension: "m4a" },
    { mimeType: "audio/webm;codecs=opus", extension: "webm" },
    { mimeType: "audio/webm", extension: "webm" },
  ];
  for (const c of candidates) {
    if (MediaRecorder.isTypeSupported(c.mimeType)) {
      return c;
    }
  }
  return { mimeType: "", extension: "webm" };
}

function formatTimer(seconds: number): string {
  const m = Math.floor(seconds / 60);
  const s = seconds % 60;
  return `${m}:${String(s).padStart(2, "0")}`;
}

export function AudioRecorder({
  audioFile,
  onChange,
  existingAudioLabel,
  onRemoveExisting,
}: AudioRecorderProps) {
  const recorderRef = useRef<MediaRecorder | null>(null);
  const streamRef = useRef<MediaStream | null>(null);
  const chunksRef = useRef<Blob[]>([]);

  const [recording, setRecording] = useState(false);
  const [elapsed, setElapsed] = useState(0);
  const [recordedDuration, setRecordedDuration] = useState<number>(1);
  const startedAtMsRef = useRef<number>(0);
  const [error, setError] = useState<string | null>(null);

  const previewUrl = useMemo(() => {
    if (!audioFile) return null;
    return URL.createObjectURL(audioFile);
  }, [audioFile]);

  useEffect(() => {
    return () => {
      if (previewUrl) URL.revokeObjectURL(previewUrl);
    };
  }, [previewUrl]);

  useEffect(() => {
    if (!recording) return;
    const id = window.setInterval(() => {
      setElapsed((prev) => prev + 1);
    }, 1000);
    return () => window.clearInterval(id);
  }, [recording]);

  useEffect(() => {
    return () => {
      streamRef.current?.getTracks().forEach((t) => t.stop());
    };
  }, []);

  const startRecording = async () => {
    setError(null);
    const format = pickSupportedAudioMime();
    if (
      !format ||
      typeof navigator === "undefined" ||
      !navigator.mediaDevices?.getUserMedia
    ) {
      setError(
        "La grabación de audio requiere un navegador compatible con micrófono (HTTPS).",
      );
      return;
    }

    try {
      const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
      streamRef.current = stream;
      chunksRef.current = [];

      const recorder = format.mimeType
        ? new MediaRecorder(stream, { mimeType: format.mimeType })
        : new MediaRecorder(stream);

      recorder.ondataavailable = (ev) => {
        if (ev.data.size > 0) {
          chunksRef.current.push(ev.data);
        }
      };

      recorder.onstop = () => {
        stream.getTracks().forEach((t) => t.stop());
        streamRef.current = null;
        const durationSec = Math.max(
          1,
          Math.round((Date.now() - startedAtMsRef.current) / 1000),
        );
        setRecordedDuration(durationSec);
        const finalType = recorder.mimeType || format.mimeType || "audio/webm";
        const blob = new Blob(chunksRef.current, { type: finalType });
        if (blob.size > 0) {
          const ext = finalType.includes("mp4") ? "m4a" : format.extension;
          const file = new File([blob], `airnotes-audio-${Date.now()}.${ext}`, {
            type: finalType,
          });
          onChange(file);
        }
        setRecording(false);
      };

      recorderRef.current = recorder;
      startedAtMsRef.current = Date.now();
      setElapsed(0);
      setRecording(true);
      recorder.start();
    } catch {
      setError("No se obtuvo permiso para usar el micrófono.");
      setRecording(false);
    }
  };

  const stopRecording = () => {
    if (recorderRef.current && recorderRef.current.state !== "inactive") {
      recorderRef.current.stop();
    }
  };

  return (
    <div className="rounded-[22px] border border-[#E5DDD4] bg-[#FAF8F5] p-3.5">
      <div className="mb-2.5 flex items-center justify-between">
        <span className="text-xs font-semibold uppercase tracking-wider text-[#6E6A75]">
          Audio opcional
        </span>
        {recording && (
          <span className="inline-flex items-center gap-1.5 rounded-full bg-[#F2647D]/15 px-2.5 py-0.5 text-xs font-bold text-[#F2647D]">
            <span className="size-2 animate-pulse rounded-full bg-[#F2647D]" />
            Grabando {formatTimer(elapsed)}
          </span>
        )}
      </div>

      {!recording && !audioFile && existingAudioLabel && (
        <div className="mb-3 flex items-center justify-between rounded-2xl bg-[#F3ECE4] px-3.5 py-2.5">
          <span className="text-xs font-semibold text-[#4D4137]">
            {existingAudioLabel}
          </span>
          {onRemoveExisting && (
            <button
              type="button"
              onClick={onRemoveExisting}
              className="inline-flex items-center gap-1 text-xs font-semibold text-[#F2647D] hover:underline cursor-pointer"
            >
              <Trash2 className="size-3.5" />
              Quitar audio
            </button>
          )}
        </div>
      )}

      {previewUrl && !recording ? (
        <div className="space-y-2.5">
          <VoiceNote
            key={previewUrl}
            src={previewUrl}
            duration={recordedDuration}
            accent="#F2647D"
            size="sm"
            bars={30}
            seekable
            className="w-full"
          />
          <div className="flex items-center justify-end gap-2">
            <Button
              type="button"
              size="sm"
              variant="sand"
              onClick={() => {
                onChange(null);
                void startRecording();
              }}
            >
              <RotateCcw className="size-3.5" />
              Grabar otro
            </Button>
            <Button
              type="button"
              size="sm"
              variant="outline"
              onClick={() => onChange(null)}
            >
              <Trash2 className="size-3.5 text-[#F2647D]" />
              Quitar
            </Button>
          </div>
        </div>
      ) : (
        <div className="flex items-center gap-2.5">
          {!recording ? (
            <Button
              type="button"
              variant="sand"
              size="sm"
              onClick={() => void startRecording()}
              className="w-full"
            >
              <Mic className="size-4 text-[#F2647D]" />
              {existingAudioLabel ? "Reemplazar nota de voz" : "Grabar nota de voz"}
            </Button>
          ) : (
            <Button
              type="button"
              variant="coral"
              size="sm"
              onClick={stopRecording}
              className="w-full"
            >
              <Square className="size-3.5 fill-current" />
              Detener grabación ({formatTimer(elapsed)})
            </Button>
          )}
        </div>
      )}

      {error && (
        <p className="mt-2 text-xs font-medium text-[#D1435E]">{error}</p>
      )}
    </div>
  );
}
