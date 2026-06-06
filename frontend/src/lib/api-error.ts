export function getErrorMessage(error: unknown, fallback: string) {
  const response = (error as { response?: { data?: { msg?: string } } })?.response;
  const message = response?.data?.msg?.trim();
  return message || fallback;
}
