import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ErrorBoundary } from "@/components/ErrorBoundary";
import {
  __resetTracerForTests,
  setTracingEnabled,
} from "@/lib/tracer";

function CrashChild({ shouldThrow }: { shouldThrow: boolean }) {
  if (shouldThrow) {
    throw new Error("Simulated WebGL render boom");
  }
  return <div>Pantalla sana</div>;
}

describe("ErrorBoundary", () => {
  const fetchMock = vi.fn();
  let consoleErrorSpy: ReturnType<typeof vi.spyOn>;

  beforeEach(() => {
    __resetTracerForTests();
    localStorage.clear();
    setTracingEnabled(true);
    fetchMock.mockReset();
    fetchMock.mockResolvedValue(new Response(null, { status: 204 }));
    vi.stubGlobal("fetch", fetchMock);
    consoleErrorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
  });

  afterEach(() => {
    consoleErrorSpy.mockRestore();
    __resetTracerForTests();
    localStorage.clear();
    vi.unstubAllGlobals();
  });

  it("captures React crashes, flushes react:error_boundary immediately, and renders a recovery UI", () => {
    let shouldThrow = true;

    const { rerender } = render(
      <ErrorBoundary>
        <CrashChild shouldThrow={shouldThrow} />
      </ErrorBoundary>,
    );

    expect(
      screen.getByText("Algo se trabó en la pantalla"),
    ).toBeInTheDocument();
    expect(screen.getByText("Simulated WebGL render boom")).toBeInTheDocument();

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const payload = JSON.parse(fetchMock.mock.calls[0][1].body as string) as {
      events: Array<{
        type: string;
        data: { message: string; componentStack?: string };
      }>;
    };
    expect(payload.events[0].type).toBe("react:error_boundary");
    expect(payload.events[0].data.message).toBe("Simulated WebGL render boom");
    expect(payload.events[0].data.componentStack).toContain("CrashChild");

    // Recover when user clicks "Reintentar" after underlying issue clears
    shouldThrow = false;
    rerender(
      <ErrorBoundary>
        <CrashChild shouldThrow={shouldThrow} />
      </ErrorBoundary>,
    );
    fireEvent.click(screen.getByRole("button", { name: "Reintentar" }));
    expect(screen.getByText("Pantalla sana")).toBeInTheDocument();
  });
});
