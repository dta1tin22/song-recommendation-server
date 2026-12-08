import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";

import { ApiError } from "@/features/auth/api";
import { useAuth } from "@/features/auth/auth-context";

import { deleteAvatar, fetchAvatar, uploadAvatar } from "./api/avatar";
import { AvatarContext, type AvatarContextValue } from "./avatar-context";
import { resizeAvatar } from "./lib/resize-avatar";

/** One copy of the picture, shared by the top bar and the profile page. */
export function AvatarProvider({ children }: { children: ReactNode }) {
  const { accessToken, user, refresh } = useAuth();
  const userId = user?.id;
  const [avatar, setAvatar] = useState<{ userId: number; url: string | null } | null>(null);
  const loading = useRef<AbortController | null>(null);

  // Tied to its owner, so another account never sees the previous picture.
  const url = accessToken && avatar && avatar.userId === userId ? avatar.url : null;

  const show = useCallback((owner: number, image: Blob | null) => {
    setAvatar({ userId: owner, url: image ? URL.createObjectURL(image) : null });
  }, []);

  // Release each object URL once it is replaced.
  const storedUrl = avatar?.url;
  useEffect(
    () => () => {
      if (storedUrl) URL.revokeObjectURL(storedUrl);
    },
    [storedUrl],
  );

  useEffect(() => {
    if (!accessToken || userId === undefined) return;

    const controller = new AbortController();
    loading.current = controller;

    fetchAvatar(accessToken, controller.signal)
      .then((image) => {
        if (!controller.signal.aborted) show(userId, image);
      })
      // The initials stand in when the picture cannot be loaded.
      .catch(() => {});

    return () => controller.abort();
  }, [accessToken, userId, show]);

  /** Runs a change, renewing an expired access token once. */
  const change = useCallback(
    async (call: (token: string) => Promise<void>) => {
      if (!accessToken) throw new Error("not signed in");
      // A load still in flight would overwrite the result with the old picture.
      loading.current?.abort();

      try {
        await call(accessToken);
      } catch (error) {
        if (!(error instanceof ApiError && error.status === 401)) throw error;
        const renewed = await refresh();
        if (!renewed) throw error;
        await call(renewed);
      }
    },
    [accessToken, refresh],
  );

  const value = useMemo<AvatarContextValue>(
    () => ({
      url,
      upload: async (file) => {
        if (userId === undefined) return;
        const image = await resizeAvatar(file);
        await change((token) => uploadAvatar(token, image));
        show(userId, image);
      },
      remove: async () => {
        if (userId === undefined) return;
        await change(deleteAvatar);
        show(userId, null);
      },
    }),
    [url, userId, change, show],
  );

  return <AvatarContext.Provider value={value}>{children}</AvatarContext.Provider>;
}
