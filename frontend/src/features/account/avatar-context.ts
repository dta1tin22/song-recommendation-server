import { createContext, useContext } from "react";

export type AvatarContextValue = {
  /** Object URL of the signed-in user's picture, null when there is none. */
  url: string | null;
  /** Resize and store a picked file. Rejects when it cannot be saved. */
  upload: (file: File) => Promise<void>;
  remove: () => Promise<void>;
};

export const AvatarContext = createContext<AvatarContextValue | null>(null);

export function useAvatar(): AvatarContextValue {
  const context = useContext(AvatarContext);
  if (!context) {
    throw new Error("useAvatar must be used inside <AvatarProvider>");
  }
  return context;
}
