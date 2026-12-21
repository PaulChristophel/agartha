/** Whether an address is for SSH, such as git@host:path. */
export const isSSH = (url: string) =>
  /^ssh:\/\//.test(url.trim()) || /^[^/:\s]+:(?!\/\/)/.test(url.trim());
