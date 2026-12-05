import { Chip, Stack } from "@mui/material";

export interface FilterOption<V extends string> {
  value: V;
  label: string;
}

/** Single-choice filter as a row of chips; scrolls sideways on narrow screens. */
export function FilterChips<V extends string>({
  options,
  value,
  onChange,
  label,
}: {
  options: FilterOption<V>[];
  value: V;
  onChange: (value: V) => void;
  label: string;
}) {
  return (
    <Stack
      role="radiogroup"
      aria-label={label}
      direction="row"
      spacing={1}
      sx={{ overflowX: "auto", pb: 0.5, mb: 1.5, scrollbarWidth: "none", "&::-webkit-scrollbar": { display: "none" } }}
    >
      {options.map((o) => {
        const selected = o.value === value;
        return (
          <Chip
            key={o.value}
            role="radio"
            aria-checked={selected}
            label={o.label}
            clickable
            color={selected ? "primary" : "default"}
            variant={selected ? "filled" : "outlined"}
            onClick={() => onChange(o.value)}
            sx={{ flexShrink: 0 }}
          />
        );
      })}
    </Stack>
  );
}
