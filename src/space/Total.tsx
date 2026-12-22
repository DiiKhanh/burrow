import { bytesParts } from "../format";
import type { SpaceItem } from "../mygo";
import { hasSize } from "./results";

type Props = { bytes: number; label: (unit: string) => string; items: readonly SpaceItem[] };

/**
 * A Measure's big number, its unit leading the label: "146 GB measured on
 * this Mac". Nothing when none of the items has a size: 0 would be one.
 */
export function Total({ bytes, label, items }: Props) {
  if (items.length > 0 && !items.some(hasSize)) return null;
  const { value, unit } = bytesParts(bytes);
  return (
    <p className="tabular font-bold text-metric leading-10">
      {value} <span className="text-ink-muted text-subhead">{label(unit)}</span>
    </p>
  );
}
