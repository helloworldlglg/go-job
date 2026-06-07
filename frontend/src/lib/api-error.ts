export function getErrorMessage(error: unknown, fallback: string) {
  const response = (error as {
    response?: {
      data?: {
        msg?: string;
        content?: string;
        data?: {
          summary?: string;
          status?: string;
        };
      };
    };
  })?.response;
  const payload = response?.data;
  const summary = payload?.data?.summary?.trim();
  const msg = payload?.msg?.trim();
  const content = payload?.content?.trim();
  const status = payload?.data?.status?.trim();
  return summary || msg || content || status || fallback;
}
