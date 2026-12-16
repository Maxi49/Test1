import { Component, type ErrorInfo, type ReactNode } from "react";
import { AlertTriangle, RotateCcw } from "lucide-react";
import { getScreenDomSnapshot, traceImmediate } from "@/lib/tracer";

interface ErrorBoundaryProps {
  children: ReactNode;
}

interface ErrorBoundaryState {
  hasError: boolean;
  error: Error | null;
}

export class ErrorBoundary extends Component<
  ErrorBoundaryProps,
  ErrorBoundaryState
> {
  state: ErrorBoundaryState = {
    hasError: false,
    error: null,
  };

  static getDerivedStateFromError(error: Error): ErrorBoundaryState {
    return { hasError: true, error };
  }

  componentDidCatch(error: Error, errorInfo: ErrorInfo): void {
    traceImmediate("react:error_boundary", {
      name: error.name,
      message: error.message,
      stack: error.stack,
      componentStack: errorInfo.componentStack,
      dom: getScreenDomSnapshot(),
    });
  }

  private handleReset = () => {
    this.setState({ hasError: false, error: null });
  };

  private handleReload = () => {
    window.location.reload();
  };

  render(): ReactNode {
    if (!this.state.hasError) {
      return this.props.children;
    }

    return (
      <div className="flex min-h-[100dvh] w-full items-center justify-center bg-[#FAF7F3] px-5 py-8">
        <div className="w-full max-w-md rounded-[28px] border border-[#EAE2D8] bg-white p-6 text-center shadow-lg">
          <div className="mx-auto mb-4 flex size-14 items-center justify-center rounded-full bg-[#FFF2F5] text-[#D63F5B]">
            <AlertTriangle className="size-7" />
          </div>
          <h1 className="font-editorial text-2xl font-semibold text-[#1C1B1F]">
            Algo se trabó en la pantalla
          </h1>
          <p className="mt-2 text-sm leading-relaxed text-[#524E58]">
            Se registró el error automáticamente para diagnosticarlo. Podés
            intentar continuar o recargar AirNotes.
          </p>
          {this.state.error?.message && (
            <pre className="mt-4 max-h-32 overflow-auto rounded-2xl bg-[#FAF8F5] px-3.5 py-2.5 text-left font-mono text-[11px] text-[#6E6A75] border border-[#EFE8E0] whitespace-pre-wrap break-words">
              {this.state.error.message}
            </pre>
          )}
          <div className="mt-5 flex flex-col gap-2.5 sm:flex-row">
            <button
              type="button"
              onClick={this.handleReset}
              className="flex-1 rounded-full border border-[#E8DDD0] bg-[#F3ECE4] px-4 py-2.5 text-sm font-bold text-[#1C1B1F] hover:bg-[#EAE0D4] cursor-pointer"
            >
              Reintentar
            </button>
            <button
              type="button"
              onClick={this.handleReload}
              className="inline-flex flex-1 items-center justify-center gap-2 rounded-full bg-[#F2647D] px-4 py-2.5 text-sm font-bold text-white shadow-sm hover:bg-[#E04F69] cursor-pointer"
            >
              <RotateCcw className="size-4" />
              Recargar app
            </button>
          </div>
        </div>
      </div>
    );
  }
}
