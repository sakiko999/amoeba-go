/**
 * 登录态与密钥：Broadcast Studio 账号保险箱视图。
 * 平台卡片每 4s 从宿主读取 credentials.json 镜像，扫码弹窗每 1.2s 轮询 LoginPoll。
 */

import { useCallback, useEffect, useRef, useState, type ReactElement } from "react";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  BrandIconBox,
  Button,
  CardGridSkeleton,
  ErrorBanner,
  PageHeader,
  PageShell,
  ProgressBar,
  SectionHeader,
  Spinner,
  StatusBadge,
  StatusPill,
  StudioCard,
} from "@demo/ui";
import { LogOut, QrCode, ShieldCheck } from "lucide-react";
import { PlatformIcon, platformCssColor } from "platform-icons";
import {
  errText,
  loginCancel,
  loginPoll,
  loginStart,
  logout,
  status,
  type PlatformStatus,
} from "./host";
import { KeySection } from "./KeySection";
import { LoginDialog, type LoginState } from "./LoginDialog";

export function App(): ReactElement {
  const [platforms, setPlatforms] = useState<PlatformStatus[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [login, setLogin] = useState<LoginState | null>(null);
  const [logoutTarget, setLogoutTarget] = useState<PlatformStatus | null>(null);
  const loginSeq = useRef(0);

  const refresh = useCallback(async () => {
    try {
      const s = await status();
      setPlatforms(s.platforms);
    } catch (e) {
      setError(errText(e));
    }
  }, []);

  useEffect(() => {
    void refresh();
    const timer = setInterval(() => void refresh(), 4000);
    return () => clearInterval(timer);
  }, [refresh]);

  const loginID = login?.platform;
  const loginPhase = login?.phase;
  useEffect(() => {
    if (loginID === undefined || loginPhase !== "qr") return;
    let alive = true;
    const timer = setInterval(() => {
      void (async () => {
        try {
          const r = await loginPoll(loginID);
          if (!alive) return;
          if (r.state === "success") {
            setLogin((cur) =>
              cur === null
                ? cur
                : {
                    ...cur,
                    phase: "success",
                    qr: undefined,
                    message: r.user ? `已登录：${r.user}` : undefined,
                  },
            );
            void refresh();
          } else if (r.state === "expired") {
            setLogin((cur) =>
              cur === null ? cur : { ...cur, phase: "expired", qr: undefined, message: r.message },
            );
          }
        } catch (e) {
          if (alive) {
            setLogin((cur) =>
              cur === null ? cur : { ...cur, phase: "error", message: errText(e) },
            );
          }
        }
      })();
    }, 1200);
    return () => {
      alive = false;
      clearInterval(timer);
    };
  }, [loginID, loginPhase, refresh]);

  const startLogin = async (p: Pick<PlatformStatus, "id" | "label">) => {
    const seq = ++loginSeq.current;
    setError(null);
    setLogin({ platform: p.id, label: p.label, phase: "loading" });
    try {
      const res = await loginStart(p.id);
      if (seq !== loginSeq.current) return;
      if (res.state === "already") {
        setLogin(null);
        await refresh();
        return;
      }
      setLogin({ platform: p.id, label: p.label, phase: "qr", qr: res.qr, qrText: res.qrText });
    } catch (e) {
      if (seq !== loginSeq.current) return;
      setLogin({ platform: p.id, label: p.label, phase: "error", message: errText(e) });
    }
  };

  const closeLogin = () => {
    loginSeq.current++;
    const id = login?.platform;
    setLogin(null);
    if (id !== undefined) void loginCancel(id).catch(() => {});
  };

  const doLogout = async (p: PlatformStatus) => {
    setBusy(p.id);
    setError(null);
    try {
      await logout(p.id);
      await refresh();
    } catch (e) {
      setError(errText(e));
    } finally {
      setBusy(null);
    }
  };

  const loggedInCount = (platforms ?? []).filter((p) => p.loggedIn).length;
  const totalCount = platforms?.length ?? 0;

  return (
    <PageShell innerClassName="gap-7 pb-10">
      <PageHeader
        eyebrow="Account Vault"
        icon={<ShieldCheck className="size-5" />}
        title="登录态与密钥"
        description="登录态直接读取浏览器载具 cookie，扫码成功后自动同步；退出登录会同时清除浏览器 cookie 与本地镜像。B 站、斗鱼经 API 出码，登录后回灌浏览器。"
        actions={
          <StatusPill
            tone={loggedInCount > 0 ? "online" : "idle"}
            pulse={loggedInCount > 0}
          >
            {platforms === null ? (
              <span>正在同步浏览器登录态</span>
            ) : (
              <span className="tabular-nums">
                已登录 {loggedInCount} / {totalCount} 个平台
              </span>
            )}
          </StatusPill>
        }
      />

      {error !== null && <ErrorBanner title="操作失败" message={error} />}

      <section className="space-y-4" aria-label="平台登录态">
        <SectionHeader
          eyebrow="Platform Sessions"
          title="平台登录态"
          count={platforms !== null ? platforms.length : undefined}
        />

        {platforms === null ? (
          <div className="space-y-4">
            <ProgressBar label="正在读取浏览器登录态" />
            <CardGridSkeleton count={6} columns={3} itemHeightClass="h-40" />
          </div>
        ) : (
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {platforms.map((p) => (
              <PlatformSessionCard
                key={p.id}
                platform={p}
                busy={busy === p.id}
                onLogin={() => void startLogin(p)}
                onLogout={() => setLogoutTarget(p)}
              />
            ))}
          </div>
        )}
      </section>

      <KeySection />

      {login !== null && (
        <LoginDialog
          state={login}
          onClose={closeLogin}
          onRefresh={() => void startLogin({ id: login.platform, label: login.label })}
        />
      )}

      <AlertDialog
        open={logoutTarget !== null}
        onOpenChange={(open) => {
          if (!open) setLogoutTarget(null);
        }}
      >
        <AlertDialogContent className="rounded-2xl border-border/80 sm:max-w-md">
          <AlertDialogHeader>
            <AlertDialogTitle>
              退出 {logoutTarget?.label ?? ""} 登录？
            </AlertDialogTitle>
            <AlertDialogDescription>
              将同时清除浏览器载具里该平台的 Cookie 与本地凭据镜像，需要重新扫码才能恢复登录态。
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel className="rounded-xl">取消</AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              className="rounded-xl"
              onClick={() => {
                if (logoutTarget !== null) {
                  const target = logoutTarget;
                  setLogoutTarget(null);
                  void doLogout(target);
                }
              }}
            >
              确认退出
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </PageShell>
  );
}

function PlatformSessionCard({
  platform: p,
  busy,
  onLogin,
  onLogout,
}: {
  platform: PlatformStatus;
  busy: boolean;
  onLogin: () => void;
  onLogout: () => void;
}): ReactElement {
  const color = platformCssColor(p.id, p.color);
  const subText = p.loggedIn
    ? p.user !== undefined && p.user !== ""
      ? `账号 ${p.user}`
      : "浏览器已登录"
    : "浏览器未登录";

  return (
    <StudioCard
      glow
      glowSize="lg"
      accentColor={color}
      className="flex flex-col gap-4 p-5 hover:border-border hover:shadow-md"
    >
      <div className="relative flex items-start gap-3.5">
        <BrandIconBox size="lg" accentColor={color}>
          <PlatformIcon namespace={p.id} />
        </BrandIconBox>

        <div className="min-w-0 flex-1 space-y-1">
          <div className="flex items-center justify-between gap-2">
            <h3 className="truncate text-base font-semibold tracking-tight">
              {p.label}
            </h3>
            <StatusBadge
              tone={p.loggedIn ? "success" : "neutral"}
              label={p.loggedIn ? "已登录" : "未登录"}
            />
          </div>
          <p className="truncate text-xs text-muted-foreground">
            {subText}
            {p.stored ? " · 已同步" : ""}
          </p>
        </div>
      </div>

      <div className="relative mt-auto pt-1">
        {p.loggedIn ? (
          <Button
            size="sm"
            variant="outline"
            className="h-8 w-full gap-1.5 rounded-xl bg-background/50 text-xs"
            onClick={onLogout}
            disabled={busy}
          >
            {busy ? <Spinner className="size-3.5" /> : <LogOut className="size-3.5" />}
            退出登录
          </Button>
        ) : (
          <Button
            size="sm"
            variant="secondary"
            className="h-8 w-full gap-1.5 rounded-xl text-xs"
            onClick={onLogin}
          >
            <QrCode className="size-3.5 text-primary" />
            扫码登录
          </Button>
        )}
      </div>
    </StudioCard>
  );
}
