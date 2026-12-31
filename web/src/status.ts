export function isReady(
  conditions?: { type: string; status: string }[],
): boolean {
  return (
    conditions?.some((c) => c.type === "Ready" && c.status === "True") ?? false
  );
}
