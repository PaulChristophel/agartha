const MINION =
  /salt\/job\/\d+\/(?:ret|sub)\/([^/]+)|minion\/refresh\/([^/]+)|salt\/beacon\/([^/]+)/;

/** The minion that an event is about, if its tag names one. */
export const minionOf = (tag: string) => tag.match(MINION)?.slice(1).find(Boolean);
