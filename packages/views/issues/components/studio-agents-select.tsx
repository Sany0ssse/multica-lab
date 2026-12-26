"use client";

import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@multica/ui/components/ui/select";

export type Choice = { id: string; label: string; offline?: boolean };

export function Assignment({ name, choices, value, onChange, disabled, empty }: {
  name: string;
  choices: Choice[];
  value: string;
  onChange: (value: string) => void;
  disabled: boolean;
  empty: string;
}) {
  const options = [{ value: "", label: empty }, ...choices.map(({ id, label }) => ({ label, value: id }))];
  return (
    <div className="min-w-0 space-y-1">
      <div className="text-label font-medium">{name}</div>
      <Select items={options} disabled={disabled} value={options.some((item) => item.value === value) ? value : ""}
        onValueChange={(next) => onChange(next ?? "")}>
        <SelectTrigger aria-label={name} className="w-full min-w-0">
          <SelectValue className="truncate" />
        </SelectTrigger>
        <SelectContent>
          {options.map((item) => <SelectItem key={item.value} value={item.value}>{item.label}</SelectItem>)}
        </SelectContent>
      </Select>
    </div>
  );
}
