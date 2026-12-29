import React, { useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  Check,
  Copy,
  Display,
  Lock,
  Shield,
  Sparkles,
} from "@gravity-ui/icons";
import { toast } from "sonner";
import { api, extractErrorMessage } from "@/api/client";
import {
  getServerOrigin,
  isOxreactDesktop,
  setServerOrigin,
} from "@/api/origin";
import { setSession } from "@/state/store";
import {
  Button,
  Form,
  FormField,
  Input,
  SegmentedTabs,
  Surface,
  SwapLabel,
} from "@/components/ui/primitives";

type AuthMode = "login" | "register" | "device";

const AUTH_TABS = [
  { value: "login", label: "Sign In", testId: "auth-tab-login" },
  { value: "register", label: "Register", testId: "auth-tab-register" },
  { value: "device", label: "TV Code", testId: "auth-tab-device" },
] as const;

export function AuthPage() {
  const [mode, setMode] = useState<AuthMode>("login");
  const desktopMode = isOxreactDesktop();
  const [serverUrl, setServerUrl] = useState(() => getServerOrigin());
  const [username, setUsername] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [submitting, setSubmitting] = useState(false);

  // TV Device Code Flow
  const [deviceCode, setDeviceCode] = useState<string | null>(null);
  const [userCode, setUserCode] = useState<string | null>(null);
  const [deviceExpired, setDeviceExpired] = useState(false);
  const [copiedCode, setCopiedCode] = useState(false);
  const copyTimerRef = useRef<number | null>(null);

  useEffect(() => {
    return () => {
      if (copyTimerRef.current !== null) {
        window.clearTimeout(copyTimerRef.current);
      }
    };
  }, []);

  useQuery({
    queryKey: ["auth", "device-poll", deviceCode],
    queryFn: async () => {
      if (!deviceCode) return null;
      const { data } = await api.POST("/auth/device/poll", {
        body: { deviceCode },
      });
      if (!data) return null;
      if (data.status === "authorized" && data.auth) {
        setSession(data.auth);
        toast.success("Device authorized");
      } else if (data.status === "expired") {
        setDeviceExpired(true);
      }
      return data;
    },
    enabled: mode === "device" && !!deviceCode && !deviceExpired,
    refetchInterval: 3000,
    retry: false,
  });

  const applyServerUrl = (): boolean => {
    if (!desktopMode) return true;
    const saved = setServerOrigin(serverUrl);
    if (!saved) {
      toast.error(
        "Server URL must be an HTTP(S) origin, e.g. http://127.0.0.1:8096",
      );
      return false;
    }
    setServerUrl(saved);
    return true;
  };

  const handleLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!applyServerUrl()) return;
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
    if (!applyServerUrl()) return;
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
    if (!applyServerUrl()) return;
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
      setDeviceExpired(false);
      setCopiedCode(false);
    } finally {
      setSubmitting(false);
    }
  };

  const handleCopyCode = async () => {
    if (!userCode) return;
    try {
      await navigator.clipboard.writeText(userCode);
      setCopiedCode(true);
      toast.success("TV code copied", { duration: 1500 });
      if (copyTimerRef.current !== null) {
        window.clearTimeout(copyTimerRef.current);
      }
      copyTimerRef.current = window.setTimeout(() => {
        copyTimerRef.current = null;
        setCopiedCode(false);
      }, 1800);
    } catch {
      toast.error("Could not copy code");
    }
  };

  return (
    <div className="min-h-svh w-full bg-canvas text-ink flex items-start justify-center px-6 pt-[9svh] sm:pt-[12svh] pb-10">
      <div className="aether-enter w-full max-w-md space-y-6">
        <div className="flex flex-col items-center text-center space-y-3">
          <div className="w-12 h-12 rounded-2xl bg-accent text-on-accent font-extrabold text-lg flex items-center justify-center shadow-accent-glow">
            A
          </div>
          <div>
            <h1 className="text-2xl font-bold tracking-[0.22em]">AETHER</h1>
            <p className="text-xs text-ink-subtle mt-1">
              Self-hosted media server &amp; streaming platform
            </p>
          </div>
        </div>

        <Surface
          variant="card"
          radius="3xl"
          padding="lg"
          className="shadow-modal space-y-5"
        >
          {/* Mode Tabs */}
          <SegmentedTabs
            items={AUTH_TABS}
            value={mode}
            onChange={setMode}
            layout="grid"
            size="md"
            className="w-full bg-canvas"
          />

          {desktopMode && (
            <FormField label="AETHER Server URL" htmlFor="desktop-server-url">
              <Input
                id="desktop-server-url"
                data-testid="desktop-server-url"
                value={serverUrl}
                onChange={(e) => setServerUrl(e.target.value)}
                onBlur={() => {
                  const saved = setServerOrigin(serverUrl);
                  if (saved) setServerUrl(saved);
                }}
                placeholder="http://127.0.0.1:8096"
              />
            </FormField>
          )}

          {mode === "login" && (
            <Form onSubmit={(e) => void handleLogin(e)}>
              <FormField label="Username" htmlFor="login-username">
                <Input
                  id="login-username"
                  data-testid="auth-username"
                  autoComplete="username"
                  value={username}
                  onChange={(e) => setUsername(e.target.value)}
                  placeholder="admin"
                  required
                />
              </FormField>
              <FormField label="Password" htmlFor="login-password">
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
              </FormField>
              <Button
                type="submit"
                variant="accent"
                fullWidth
                disabled={submitting}
                data-testid="auth-submit"
              >
                <Lock className="w-3.5 h-3.5" />{" "}
                <SwapLabel
                  active={submitting ? "Signing in…" : "Sign In"}
                  options={["Sign In", "Signing in…"]}
                />
              </Button>
            </Form>
          )}

          {mode === "register" && (
            <Form onSubmit={(e) => void handleRegister(e)}>
              <Surface
                variant="inset"
                radius="2xl"
                padding="none"
                className="p-3 border-line flex items-center gap-2.5 text-[11px] text-ink-muted"
              >
                <Shield className="w-4 h-4 text-success shrink-0" />
                First registered account automatically receives server Admin
                role.
              </Surface>
              <FormField label="Username" htmlFor="reg-username">
                <Input
                  id="reg-username"
                  data-testid="auth-username"
                  autoComplete="username"
                  value={username}
                  onChange={(e) => setUsername(e.target.value)}
                  placeholder="alex"
                  required
                />
              </FormField>
              <FormField label="Email" htmlFor="reg-email">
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
              </FormField>
              <FormField label="Password (min 8 chars)" htmlFor="reg-password">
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
              </FormField>
              <Button
                type="submit"
                variant="accent"
                fullWidth
                disabled={submitting}
                data-testid="auth-submit"
              >
                <Sparkles className="w-3.5 h-3.5" />{" "}
                <SwapLabel
                  active={submitting ? "Creating account…" : "Create Account"}
                  options={["Create Account", "Creating account…"]}
                />
              </Button>
            </Form>
          )}

          {mode === "device" && (
            <div className="space-y-4 text-center">
              <p className="text-xs text-ink-muted">
                Generate a 4-character TV pairing code and authorize it from any
                signed-in AETHER session under{" "}
                <span className="text-ink font-semibold">Profiles</span>.
              </p>
              <Surface
                variant="inset"
                radius="2xl"
                padding="md"
                className="h-[108px] flex flex-col items-center justify-center border-line-strong space-y-2.5"
              >
                <div className="flex items-center justify-center gap-3">
                  <div
                    className={
                      userCode
                        ? "font-mono tabular-nums text-3xl font-bold tracking-[0.35em] text-ink pl-[0.35em]"
                        : "font-mono tabular-nums text-3xl font-bold tracking-[0.35em] text-ink-faint pl-[0.35em]"
                    }
                  >
                    {userCode ?? "————"}
                  </div>
                  <Button
                    variant="subtle"
                    size="iconSm"
                    disabled={!userCode}
                    tabIndex={userCode ? undefined : -1}
                    aria-hidden={userCode ? undefined : true}
                    onClick={() => void handleCopyCode()}
                    aria-label={copiedCode ? "Copied TV code" : "Copy TV code"}
                    className={
                      userCode
                        ? "p-2 rounded-xl"
                        : "p-2 rounded-xl invisible pointer-events-none"
                    }
                  >
                    {copiedCode ? (
                      <Check className="w-4 h-4 text-success" />
                    ) : (
                      <Copy className="w-4 h-4" />
                    )}
                  </Button>
                </div>
                <div className="font-mono text-[11px] text-ink-subtle truncate max-w-full">
                  <SwapLabel
                    active={
                      !userCode
                        ? "Ready to pair TV client"
                        : !deviceExpired
                          ? "Waiting for authorization…"
                          : "Code expired — generate a new one"
                    }
                    options={[
                      "Ready to pair TV client",
                      "Waiting for authorization…",
                      "Code expired — generate a new one",
                    ]}
                  />
                </div>
              </Surface>
              <Button
                variant="accent"
                fullWidth
                onClick={() => void startDeviceFlow()}
                disabled={submitting}
              >
                <Display className="w-3.5 h-3.5" />{" "}
                <SwapLabel
                  active={userCode ? "Generate New Code" : "Generate TV Code"}
                  options={["Generate TV Code", "Generate New Code"]}
                />
              </Button>
            </div>
          )}
        </Surface>
      </div>
    </div>
  );
}
