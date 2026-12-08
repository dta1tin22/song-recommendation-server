import { toApiError } from "@/features/auth/api";

const AVATAR_URL = "/api/v1/account/avatar";

async function request(accessToken: string, init: RequestInit): Promise<Response> {
  const response = await fetch(AVATAR_URL, {
    ...init,
    headers: { ...init.headers, Authorization: `Bearer ${accessToken}` },
    cache: "no-store",
  });
  // 404 only means "no avatar yet".
  if (!response.ok && !(response.status === 404 && !init.method)) {
    throw await toApiError(response);
  }

  return response;
}

/** The signed-in user's picture, or null when there is none. */
export async function fetchAvatar(accessToken: string, signal: AbortSignal): Promise<Blob | null> {
  const response = await request(accessToken, { signal });
  return response.ok ? response.blob() : null;
}

export async function uploadAvatar(accessToken: string, image: Blob): Promise<void> {
  await request(accessToken, {
    method: "PUT",
    headers: { "Content-Type": image.type },
    body: image,
  });
}

export async function deleteAvatar(accessToken: string): Promise<void> {
  await request(accessToken, { method: "DELETE" });
}
