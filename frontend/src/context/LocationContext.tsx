import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import { DEFAULT_COORDINATES, haversineMeters } from "@/lib/geo";
import { trace } from "@/lib/tracer";
import type { Coordinates } from "@/types/api";

export type GpsMode = "real" | "simulated";
export type GpsStatus = "locating" | "ready" | "fallback";

interface LocationContextValue {
  mode: GpsMode;
  setMode: (mode: GpsMode) => void;
  location: Coordinates;
  realLocation: Coordinates | null;
  simulatedLocation: Coordinates;
  gpsStatus: GpsStatus;
  gpsError: string | null;
  pickOnMapMode: boolean;
  setPickOnMapMode: (enabled: boolean) => void;
  setSimulatedLocation: (coords: Coordinates, switchToSimulated?: boolean) => void;
  requestRealGps: () => void;
}

const LocationContext = createContext<LocationContextValue | null>(null);

export function LocationProvider({ children }: { children: ReactNode }) {
  const [mode, setMode] = useState<GpsMode>("real");
  const [realLocation, setRealLocation] = useState<Coordinates | null>(null);
  const [simulatedLocation, setSimLoc] = useState<Coordinates>(DEFAULT_COORDINATES);
  const [gpsStatus, setGpsStatus] = useState<GpsStatus>("locating");
  const [gpsError, setGpsError] = useState<string | null>(null);
  const [pickOnMapMode, setPickOnMapMode] = useState(false);

  const handleSuccess = useCallback((pos: GeolocationPosition) => {
    const next: Coordinates = {
      latitude: pos.coords.latitude,
      longitude: pos.coords.longitude,
    };
    // Filter < 3 m stationary GPS drift so map/profile hooks don't churn unnecessarily
    setRealLocation((prev) =>
      prev && haversineMeters(prev, next) < 3 ? prev : next,
    );
    setGpsStatus("ready");
    setGpsError(null);
    // Keep simulator initialized near user's actual area if still on default
    setSimLoc((prev) =>
      prev.latitude === DEFAULT_COORDINATES.latitude &&
      prev.longitude === DEFAULT_COORDINATES.longitude
        ? next
        : prev,
    );
  }, []);

  const handleError = useCallback((err: GeolocationPositionError) => {
    setGpsStatus("fallback");
    if (err.code === err.PERMISSION_DENIED) {
      setGpsError("Permiso de ubicación denegado. Usando Buenos Aires o Simulador.");
    } else if (err.code === err.POSITION_UNAVAILABLE) {
      setGpsError("GPS no disponible en este dispositivo.");
    } else {
      setGpsError("No se pudo obtener señal GPS rápida.");
    }
  }, []);

  const requestRealGps = useCallback(() => {
    if (typeof navigator === "undefined" || !("geolocation" in navigator)) {
      setGpsStatus("fallback");
      setGpsError("Este navegador no soporta geolocalización.");
      return;
    }
    setGpsStatus("locating");
    navigator.geolocation.getCurrentPosition(handleSuccess, handleError, {
      enableHighAccuracy: true,
      timeout: 10000,
      maximumAge: 10000,
    });
  }, [handleSuccess, handleError]);

  useEffect(() => {
    if (typeof navigator === "undefined" || !("geolocation" in navigator)) {
      setGpsStatus("fallback");
      setGpsError("Geolocalización no disponible. Usá el Simulador GPS.");
      return;
    }

    const watchId = navigator.geolocation.watchPosition(
      handleSuccess,
      handleError,
      {
        enableHighAccuracy: true,
        timeout: 12000,
        maximumAge: 5000,
      },
    );

    return () => {
      navigator.geolocation.clearWatch(watchId);
    };
  }, [handleSuccess, handleError]);

  const setSimulatedLocation = useCallback(
    (coords: Coordinates, switchToSimulated = true) => {
      setSimLoc(coords);
      if (switchToSimulated) {
        setMode("simulated");
      }
      setPickOnMapMode(false);
    },
    [],
  );

  const effectiveLocation = useMemo<Coordinates>(() => {
    if (mode === "simulated") {
      return simulatedLocation;
    }
    return realLocation ?? DEFAULT_COORDINATES;
  }, [mode, realLocation, simulatedLocation]);

  useEffect(() => {
    trace("gps:update", {
      mode,
      coords: [
        Number(effectiveLocation.longitude.toFixed(6)),
        Number(effectiveLocation.latitude.toFixed(6)),
      ],
      hasRealFix: Boolean(realLocation),
      gpsStatus,
      pickMode: pickOnMapMode,
      error: gpsError,
    });
  }, [mode, effectiveLocation, realLocation, gpsStatus, pickOnMapMode, gpsError]);

  const value = useMemo<LocationContextValue>(
    () => ({
      mode,
      setMode,
      location: effectiveLocation,
      realLocation,
      simulatedLocation,
      gpsStatus,
      gpsError,
      pickOnMapMode,
      setPickOnMapMode,
      setSimulatedLocation,
      requestRealGps,
    }),
    [
      mode,
      effectiveLocation,
      realLocation,
      simulatedLocation,
      gpsStatus,
      gpsError,
      pickOnMapMode,
      setSimulatedLocation,
      requestRealGps,
    ],
  );

  return (
    <LocationContext.Provider value={value}>
      {children}
    </LocationContext.Provider>
  );
}

export function useLocation(): LocationContextValue {
  const ctx = useContext(LocationContext);
  if (!ctx) {
    throw new Error("useLocation debe usarse dentro de LocationProvider");
  }
  return ctx;
}
