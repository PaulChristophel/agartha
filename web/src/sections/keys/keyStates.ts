export const KEY_STATES = ['accepted', 'denied', 'pending', 'rejected'] as const;
export type KeyState = (typeof KEY_STATES)[number];
