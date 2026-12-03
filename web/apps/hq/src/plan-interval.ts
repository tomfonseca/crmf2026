export type IntervalUnit = "seconds" | "minutes" | "hours";
const factors = { seconds: 1, minutes: 60, hours: 3600 };

export function intervalFields(seconds?: number): {
  value: string;
  unit: IntervalUnit;
} {
  if (seconds == null) return { value: "", unit: "minutes" };
  const unit =
    seconds % 3600 === 0 ? "hours" : seconds % 60 === 0 ? "minutes" : "seconds";
  return { value: String(seconds / factors[unit]), unit };
}

export function intervalSeconds(
  value: string,
  unit: string,
  original?: number,
): number {
  const initial = intervalFields(original);
  // Preserve unchanged values exactly, including legacy policy awaiting review.
  if (original != null && value === initial.value && unit === initial.unit)
    return original;
  const factor =
    unit === "seconds" || unit === "minutes" || unit === "hours"
      ? factors[unit]
      : NaN;
  const seconds = Number(value) * factor;
  const rounded = Math.round(seconds);
  if (
    !value.trim() ||
    !Number.isFinite(seconds) ||
    Math.abs(seconds - rounded) > 1e-7 ||
    rounded < 1 ||
    rounded > 2147483647
  )
    throw new Error("Intervalo inválido");
  return rounded;
}

export function syncLabel(seconds: number) {
  if (seconds % 3600 === 0) return `${seconds / 3600} h`;
  if (seconds % 60 === 0) return `${seconds / 60} min`;
  return `${seconds} s`;
}
