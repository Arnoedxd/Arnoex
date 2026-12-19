import { auth, type CurrentUser } from "@/lib/auth";

const FALLBACK: CurrentUser = { id: "1", name: "Arnoex", username: "arnoex", email: "", avatar: "", role: "operator" };

export function useCurrentUser(): CurrentUser {
  return auth.getCurrentUser() ?? FALLBACK;
}
