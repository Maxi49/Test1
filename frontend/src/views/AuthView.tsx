import { useState } from "react";
import { motion } from "motion/react";
import { ArrowUpRight, Compass, Loader2, MapPin } from "lucide-react";
import { useAuth } from "@/context/AuthContext";
import { getFriendlyErrorMessage } from "@/api/client";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { Label } from "@/components/ui/label";
import { cn } from "@/lib/utils";

export function AuthView() {
  const { login, register } = useAuth();
  const [mode, setMode] = useState<"login" | "register">("login");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Login fields
  const [identifier, setIdentifier] = useState("");
  const [loginPassword, setLoginPassword] = useState("");

  // Register fields
  const [displayName, setDisplayName] = useState("");
  const [username, setUsername] = useState("");
  const [email, setEmail] = useState("");
  const [regPassword, setRegPassword] = useState("");
  const [bio, setBio] = useState("");

  const handleLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    setLoading(true);
    try {
      await login({
        identifier: identifier.trim(),
        password: loginPassword,
      });
    } catch (err) {
      setError(getFriendlyErrorMessage(err));
    } finally {
      setLoading(false);
    }
  };

  const handleRegister = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (regPassword.length < 8) {
      setError("La contraseña debe tener al menos 8 caracteres.");
      return;
    }
    setLoading(true);
    try {
      await register({
        username: username.trim(),
        email: email.trim(),
        password: regPassword,
        display_name: displayName.trim(),
        bio: bio.trim(),
      });
    } catch (err) {
      setError(getFriendlyErrorMessage(err));
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="relative flex min-h-[100dvh] flex-col items-center justify-center overflow-y-auto bg-[#FAF7F3] px-5 py-10">
      {/* Soft Editorial Ambient Pastel Halos */}
      <div className="pointer-events-none fixed -top-24 -left-24 size-72 rounded-full bg-[#B9EAEB]/45 blur-3xl" />
      <div className="pointer-events-none fixed top-1/4 -right-24 size-72 rounded-full bg-[#D8D1F8]/45 blur-3xl" />
      <div className="pointer-events-none fixed -bottom-24 left-1/3 size-64 rounded-full bg-[#F2647D]/15 blur-3xl" />

      <motion.div
        initial={{ opacity: 0, y: 16 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.35, ease: [0.22, 1, 0.36, 1] }}
        className="relative z-10 w-full max-w-[420px]"
      >
        {/* Editorial Brand Header */}
        <div className="mb-7 text-center">
          <div className="mx-auto mb-3.5 flex size-14 items-center justify-center rounded-full bg-white shadow-md ring-1 ring-[#E8DDD0]">
            <Compass className="size-7 text-[#F2647D]" />
          </div>

          <div className="mb-1.5 inline-flex items-center gap-1.5 rounded-full bg-[#B9EAEB]/80 px-3 py-1 text-[11px] font-bold text-[#14474A]">
            <MapPin className="size-3" />
            Notas geolocalizadas
          </div>

          <h1 className="font-editorial text-4xl font-semibold tracking-tight text-[#1C1B1F]">
            AirNotes
          </h1>
          <p className="mt-1.5 text-sm text-[#6E6A75]">
            Dejá historias, fotos y audios en lugares reales del mundo.
          </p>
        </div>

        {/* Main Card */}
        <div className="rounded-[32px] border border-[#EAE2D8] bg-white p-6 shadow-[0_20px_50px_rgba(28,27,31,0.08)]">
          {/* Mode Switcher */}
          <div className="mb-6 grid grid-cols-2 gap-1.5 rounded-full bg-[#F3ECE4] p-1">
            <button
              type="button"
              onClick={() => {
                setMode("login");
                setError(null);
              }}
              className={cn(
                "rounded-full py-2 text-xs font-bold transition-all cursor-pointer",
                mode === "login"
                  ? "bg-white text-[#1C1B1F] shadow-xs"
                  : "text-[#6E6A75] hover:text-[#1C1B1F]",
              )}
            >
              Iniciar sesión
            </button>
            <button
              type="button"
              onClick={() => {
                setMode("register");
                setError(null);
              }}
              className={cn(
                "rounded-full py-2 text-xs font-bold transition-all cursor-pointer",
                mode === "register"
                  ? "bg-white text-[#1C1B1F] shadow-xs"
                  : "text-[#6E6A75] hover:text-[#1C1B1F]",
              )}
            >
              Crear cuenta
            </button>
          </div>

          {error && (
            <div className="mb-4 rounded-2xl border border-[#F2647D]/30 bg-[#FFF2F5] px-4 py-3 text-xs font-semibold text-[#C82E4C]">
              {error}
            </div>
          )}

          {mode === "login" ? (
            <form onSubmit={(e) => void handleLogin(e)} className="space-y-4">
              <div className="space-y-1.5">
                <Label htmlFor="login-id">Usuario o email</Label>
                <Input
                  id="login-id"
                  value={identifier}
                  onChange={(e) => setIdentifier(e.target.value)}
                  placeholder="tu_usuario o vos@email.com"
                  autoComplete="username"
                  required
                />
              </div>

              <div className="space-y-1.5">
                <Label htmlFor="login-pass">Contraseña</Label>
                <Input
                  id="login-pass"
                  type="password"
                  value={loginPassword}
                  onChange={(e) => setLoginPassword(e.target.value)}
                  placeholder="••••••••"
                  autoComplete="current-password"
                  required
                />
              </div>

              <button
                type="submit"
                disabled={loading}
                className="mt-2 flex w-full items-center justify-between rounded-full bg-[#F3ECE4] py-1.5 pr-1.5 pl-6 text-sm font-bold text-[#1C1B1F] transition-all hover:bg-[#EAE0D4] active:scale-[0.99] disabled:opacity-60 cursor-pointer"
              >
                <span>{loading ? "Ingresando..." : "Entrar al mapa"}</span>
                <span className="flex size-10 items-center justify-center rounded-full bg-[#F2647D] text-white shadow-sm">
                  {loading ? (
                    <Loader2 className="size-4 animate-spin" />
                  ) : (
                    <ArrowUpRight className="size-4.5" />
                  )}
                </span>
              </button>
            </form>
          ) : (
            <form
              onSubmit={(e) => void handleRegister(e)}
              className="space-y-3.5"
            >
              <div className="space-y-1.5">
                <Label htmlFor="reg-display">Nombre visible</Label>
                <Input
                  id="reg-display"
                  value={displayName}
                  onChange={(e) => setDisplayName(e.target.value)}
                  placeholder="Ej. Sofía Martínez"
                  maxLength={80}
                  required
                />
              </div>

              <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
                <div className="space-y-1.5">
                  <Label htmlFor="reg-user">Usuario</Label>
                  <Input
                    id="reg-user"
                    value={username}
                    onChange={(e) => setUsername(e.target.value)}
                    placeholder="sofia.viajes"
                    minLength={3}
                    maxLength={32}
                    autoComplete="username"
                    required
                  />
                </div>

                <div className="space-y-1.5">
                  <Label htmlFor="reg-email">Email</Label>
                  <Input
                    id="reg-email"
                    type="email"
                    value={email}
                    onChange={(e) => setEmail(e.target.value)}
                    placeholder="sofia@mail.com"
                    autoComplete="email"
                    required
                  />
                </div>
              </div>

              <div className="space-y-1.5">
                <Label htmlFor="reg-pass">Contraseña (mín. 8)</Label>
                <Input
                  id="reg-pass"
                  type="password"
                  value={regPassword}
                  onChange={(e) => setRegPassword(e.target.value)}
                  placeholder="Mínimo 8 caracteres"
                  minLength={8}
                  maxLength={72}
                  autoComplete="new-password"
                  required
                />
              </div>

              <div className="space-y-1.5">
                <Label htmlFor="reg-bio">Bio (opcional)</Label>
                <Textarea
                  id="reg-bio"
                  value={bio}
                  onChange={(e) => setBio(e.target.value)}
                  placeholder="Explorando cafeterías y rincones de la ciudad..."
                  maxLength={500}
                  rows={2}
                  className="min-h-[70px]"
                />
              </div>

              <button
                type="submit"
                disabled={loading}
                className="mt-2 flex w-full items-center justify-between rounded-full bg-[#F3ECE4] py-1.5 pr-1.5 pl-6 text-sm font-bold text-[#1C1B1F] transition-all hover:bg-[#EAE0D4] active:scale-[0.99] disabled:opacity-60 cursor-pointer"
              >
                <span>{loading ? "Creando cuenta..." : "Empezar a explorar"}</span>
                <span className="flex size-10 items-center justify-center rounded-full bg-[#F2647D] text-white shadow-sm">
                  {loading ? (
                    <Loader2 className="size-4 animate-spin" />
                  ) : (
                    <ArrowUpRight className="size-4.5" />
                  )}
                </span>
              </button>
            </form>
          )}
        </div>
      </motion.div>
    </div>
  );
}
