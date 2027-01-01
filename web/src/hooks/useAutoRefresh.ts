import { useState } from 'react';

const EVERY = 10_000;

/** Whether a list refreshes by itself. This is off again when the page is opened the next time. */
export default function useAutoRefresh() {
  const [isOn, setIsOn] = useState(false);
  return { isOn, setIsOn, interval: isOn ? EVERY : (false as const) };
}
