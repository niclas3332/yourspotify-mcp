import { useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router";
import { setPublicToken } from "@/api/client";
import { api } from "@/api/endpoints";
import { Spinner } from "@/components/States";

/** POST /api/logout (204), then /login. */
export default function Logout() {
  const { t } = useTranslation("layout");
  const navigate = useNavigate();
  const queryClient = useQueryClient();

  useEffect(() => {
    let cancelled = false;
    async function run() {
      try {
        await api.logout();
      } catch {
        // cookie is gone or server unreachable: continue to the login page
      }
      if (cancelled) return;
      setPublicToken(null);
      localStorage.removeItem("ys-remember-me");
      queryClient.clear();
      queryClient.setQueryData(["me"], { status: false });
      navigate("/login", { replace: true });
    }
    void run();
    return () => {
      cancelled = true;
    };
  }, [navigate, queryClient]);

  return (
    <main className="flex min-h-dvh items-center justify-center">
      <Spinner label={t("logout.loading")} />
    </main>
  );
}
