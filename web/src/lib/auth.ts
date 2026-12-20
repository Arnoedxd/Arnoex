import { MOCK } from "@/lib/mock/enabled";

const TOKEN_KEY = "arnoex_token";
const LEGACY_TOKEN_KEY = "arnoex_token";
const COOKIE_MAX_AGE = 7 * 24 * 60 * 60; // 7 天（秒）

export interface CurrentUser {
  id: string;
  name: string;
  username: string;
  email: string;
  avatar: string;
  role: string;
}

export const auth = {
  getToken(): string | null {
    if (typeof window === "undefined") return null;
    // Mock demo：无真实登录，返回一个假 token 让路由守卫放行、直接进主界面。
    const stored = localStorage.getItem(TOKEN_KEY) ?? localStorage.getItem(LEGACY_TOKEN_KEY);
    if (stored) {
      if (!localStorage.getItem(TOKEN_KEY)) {
        localStorage.setItem(TOKEN_KEY, stored);
        document.cookie = `${TOKEN_KEY}=${encodeURIComponent(stored)}; path=/; max-age=${COOKIE_MAX_AGE}; SameSite=Lax`;
        localStorage.removeItem(LEGACY_TOKEN_KEY);
        document.cookie = `${LEGACY_TOKEN_KEY}=; path=/; max-age=0`;
      }
      return stored;
    }
    return MOCK ? "mock-demo" : null;
  },

  setToken(token: string): void {
    localStorage.setItem(TOKEN_KEY, token);
    // 同步写 cookie 供同源图片/SSE/下载请求复用
    document.cookie = `${TOKEN_KEY}=${encodeURIComponent(token)}; path=/; max-age=${COOKIE_MAX_AGE}; SameSite=Lax`;
  },

  clearToken(): void {
    localStorage.removeItem(TOKEN_KEY);
    document.cookie = `${TOKEN_KEY}=; path=/; max-age=0`;
    localStorage.removeItem(LEGACY_TOKEN_KEY);
    document.cookie = `${LEGACY_TOKEN_KEY}=; path=/; max-age=0`;
  },

  // 从 JWT payload 的 sub 字段解析当前用户，仅用于展示，不做签名验证。
  getCurrentUser(): CurrentUser | null {
    const token = this.getToken();
    if (!token) return null;
    try {
      const parts = token.split(".");
      if (parts.length !== 3) return null;
      // base64url → base64
      const payload = JSON.parse(atob(parts[1].replace(/-/g, "+").replace(/_/g, "/")));
      const rawUsername: string = payload.sub ?? "Arnoex";
      // Old tokens signed before the rename carry sub="ARNOEX". Keep those
      // sessions valid (same cookie/localStorage key) while showing the new
      // brand name everywhere in the interface.
      const username = rawUsername.toUpperCase() === "ARNOEX" ? "Arnoex" : rawUsername;
      return { id: "1", name: username, username, email: "", avatar: "", role: "operator" };
    } catch {
      return null;
    }
  },
};
