import React, { useEffect, useState } from "react";
import { useStore } from "@tanstack/react-store";
import { Display, Lock, Shield, Sparkles } from "@gravity-ui/icons";
import { toast } from "sonner";
import { api, extractErrorMessage } from "@/api/client";
import { appStore, setSession } from "@/state/store";
import { Button, Input } from "@/components/ui/primitives";

type AuthMode = "login" | "register" | "device";

export function AuthPage() {
  const accent = useStore(appStore, (s) => s.accent);
  const [mode, setMode] = useState<AuthMode>("login");
  const [username, setUsername] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [submitting, setSubmitting] = useState(false);

  // TV Device Code Flow
  const [deviceCode, setDeviceCode] = useState<string | null>(null);
  const [userCode, setUserCode] = useState<string | null>(null);
  const [deviceStatus, setDeviceStatus] = useState<
    "idle" | "pending" | "expired"
  >("idle");

  const handleLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!username.trim() || !password) return;
    setSubmitting(true);
    try {
      const { data, error } = await api.POST("/auth/login", {
        body: { username: username.trim(), password },
      });
      if (error || !data) {
        toast.error(extractErrorMessage(error, "Invalid credentials"));
        return;
      }
      setSession(data);
      toast.success(`Signed in as ${data.user.username}`);
    } finally {
      setSubmitting(false);
    }
  };

  const handleRegister = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!username.trim() || !email.trim() || password.length < 8) {
      toast.error("Username, valid email, and password (8+ chars) required");
      return;
    }
    setSubmitting(true);
    try {
      const { data, error } = await api.POST("/auth/register", {
        body: { username: username.trim(), email: email.trim(), password },
      });
      if (error || !data) {
        toast.error(extractErrorMessage(error, "Registration failed"));
        return;
      }
      setSession(data);
      toast.success(`Welcome to AETHER, ${data.user.username}`);
    } finally {
      setSubmitting(false);
    }
  };

  const startDeviceFlow = async () => {
    setSubmitting(true);
    try {
      const { data, error } = await api.POST("/auth/device/code", {
        body: { deviceName: "AETHER Web TV Client" },
      });
      if (error || !data) {
        toast.error(
          extractErrorMessage(error, "Could not start device code login"),
        );
        return;
      }
      setDeviceCode(data.deviceCode);
      setUserCode(data.userCode);
      setDeviceStatus("pending");
    } finally {
      setSubmitting(false);
    }
  };

  useEffect(() => {
    if (mode !== "device" || !deviceCode || deviceStatus !== "pending") return;
    const timer = window.setInterval(async () => {
      const { data } = await api.POST("/auth/device/poll", {
        body: { deviceCode },
      });
      if (!data) return;
      if (data.status === "authorized" && data.auth) {
        setSession(data.auth);
        toast.success("Device authorized");
      } else if (data.status === "expired") {
        setDeviceStatus("expired");
      }
    }, 3000);
    return () => window.clearInterval(timer);
  }, [mode, deviceCode, deviceStatus]);

  return (
    <div className="min-h-screen w-full bg-black text-white flex items-center justify-center p-6">
      <div className="w-full max-w-md space-y-6">
        <div className="flex flex-col items-center text-center space-y-3">
          <div
            style={{ backgroundColor: accent }}
            className="w-12 h-12 rounded-2xl text-black font-extrabold text-lg flex items-center justify-center shadow-[0_0_32px_rgba(255,255,255,0.2)]"
          >
            A
          </div>
          <div>
            <h1 className="text-2xl font-bold tracking-[0.22em]">AETHER</h1>
            <p className="text-xs text-white/45 mt-1">
              Self-hosted AMOLED media server &amp; streaming platform
            </p>
          </div>
        </div>

        <div className="p-6 rounded-3xl bg-[#09090B] border border-white/[0.1] shadow-[inset_0_1px_0_rgba(255,255,255,0.08),0_24px_80px_rgba(0,0,0,0.9)] space-y-5">
          {/* Mode Tabs */}
          <div className="grid grid-cols-3 gap-1.5 p-1 rounded-2xl bg-black border border-white/[0.08]">
            {(
              [
                { id: "login", label: "Sign In" },
                { id: "register", label: "Register" },
                { id: "device", label: "TV Code" },
              ] as const
            ).map((t) => (
              <button
                key={t.id}
                type="button"
                data-testid={`auth-tab-${t.id}`}
                onClick={() => setMode(t.id)}
                style={
                  mode === t.id
                    ? { backgroundColor: accent, color: "#000000" }
                    : undefined
                }
                className={`py-2 rounded-xl text-xs font-semibold transition-all cursor-pointer ${
                  mode === t.id ? "" : "text-white/55 hover:text-white"
                }`}
              >
                {t.label}
              </button>
            ))}
          </div>

          {mode === "login" && (
            <form onSubmit={handleLogin} className="space-y-4">
              <div className="space-y-1.5">
                <label
                  className="text-[11px] font-medium text-white/60"
                  htmlFor="login-username"
                >
                  Username
                </label>
                <Input
                  id="login-username"
                  data-testid="auth-username"
                  autoComplete="username"
                  value={username}
                  onChange={(e) => setUsername(e.target.value)}
                  placeholder="admin"
                  required
                />
              </div>
              <div className="space-y-1.5">
                <label
                  className="text-[11px] font-medium text-white/60"
                  htmlFor="login-password"
                >
                  Password
                </label>
                <Input
                  id="login-password"
                  data-testid="auth-password"
                  type="password"
                  autoComplete="current-password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder="••••••••"
                  required
                />
              </div>
              <Button
                type="submit"
                variant="accent"
                accentBg={accent}
                disabled={submitting}
                data-testid="auth-submit"
                className="w-full py-2.5"
              >
                <Lock className="w-3.5 h-3.5" />{" "}
                {submitting ? "Signing in…" : "Sign In"}
              </Button>
            </form>
          )}

          {mode === "register" && (
            <form onSubmit={handleRegister} className="space-y-4">
              <div className="p-3 rounded-2xl bg-black border border-white/[0.08] flex items-center gap-2.5 text-[11px] text-white/60">
                <Shield className="w-4 h-4 text-emerald-400 shrink-0" />
                First registered account automatically receives server Admin
                role.
              </div>
              <div className="space-y-1.5">
                <label
                  className="text-[11px] font-medium text-white/60"
                  htmlFor="reg-username"
                >
                  Username
                </label>
                <Input
                  id="reg-username"
                  data-testid="auth-username"
                  autoComplete="username"
                  value={username}
                  onChange={(e) => setUsername(e.target.value)}
                  placeholder="alex"
                  required
                />
              </div>
              <div className="space-y-1.5">
                <label
                  className="text-[11px] font-medium text-white/60"
                  htmlFor="reg-email"
                >
                  Email
                </label>
                <Input
                  id="reg-email"
                  data-testid="auth-email"
                  type="email"
                  autoComplete="email"
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  placeholder="alex@local.aether"
                  required
                />
              </div>
              <div className="space-y-1.5">
                <label
                  className="text-[11px] font-medium text-white/60"
                  htmlFor="reg-password"
                >
                  Password (min 8 chars)
                </label>
                <Input
                  id="reg-password"
                  data-testid="auth-password"
                  type="password"
                  autoComplete="new-password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder="••••••••"
                  minLength={8}
                  required
                />
              </div>
              <Button
                type="submit"
                variant="accent"
                accentBg={accent}
                disabled={submitting}
                data-testid="auth-submit"
                className="w-full py-2.5"
              >
                <Sparkles className="w-3.5 h-3.5" />{" "}
                {submitting ? "Creating account…" : "Create Account"}
              </Button>
            </form>
          )}

          {mode === "device" && (
            <div className="space-y-4 text-center">
              <p className="text-xs text-white/55">
                Generate a 4-character TV pairing code and authorize it from any
                signed-in AETHER session under{" "}
                <span className="text-white font-semibold">Profiles</span>.
              </p>
              {userCode ? (
                <div className="p-5 rounded-2xl bg-black border border-white/[0.12] space-y-2">
                  <div className="font-mono text-3xl font-bold tracking-[0.35em] text-white">
                    {userCode}
                  </div>
                  <div className="font-mono text-[11px] text-white/45">
                    {deviceStatus === "pending"
                      ? "Waiting for authorization…"
                      : "Code expired — generate a new one"}
                  </div>
                </div>
              ) : null}
              <Button
                variant="accent"
                accentBg={accent}
                onClick={() => void startDeviceFlow()}
                disabled={submitting}
                className="w-full py-2.5"
              >
                <Display className="w-3.5 h-3.5" />{" "}
                {userCode ? "Generate New Code" : "Generate TV Code"}
              </Button>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
