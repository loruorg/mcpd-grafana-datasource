import { type SelectableValue } from '@grafana/data';
import { getTemplateSrv } from '@grafana/runtime';
import { Button, Combobox, InlineField, Input, MultiCombobox, Stack } from '@grafana/ui';
import React from 'react';

import { type DataSource } from '../datasource';
import { filterFields, homeOf, OPERATORS, takesValue } from '../fields';
import { type Condition, type Op, type Source } from '../types';
import { Named } from './Named';

interface Props {
  datasource: DataSource;
  source: Source;
  project?: string;
  filters: Condition[];
  onChange: (filters: Condition[]) => void;
}

const variables = () =>
  getTemplateSrv()
    .getVariables()
    .map((v) => `$${v.name}`);

export function Filters({ datasource, source, project, filters, onChange }: Props) {
  const fields = filterFields(source).map(({ value, label }) => ({ value, label }));
  const change = (i: number, part: Partial<Condition>) =>
    onChange(filters.map((c, j) => (i === j ? { ...c, ...part } : c)));

  const suggest = (field: string) => async (typed: string) => {
    let held: string[] = [];
    try {
      held = await datasource.getValues({ source: homeOf(field, source), field, project });
    } catch {
      // The box still takes what a person types, and the panel shows the error.
    }
    return [...variables(), ...held]
      .filter((v) => v.toLowerCase().includes(typed.toLowerCase()))
      .map((value) => ({ value, label: value }));
  };

  return (
    <InlineField label="Where" labelWidth={14} grow>
      <Stack direction="column" gap={0.5} alignItems="flex-start">
        {filters.map((c, i) => {
          const several = c.op === 'eq' || c.op === 'ne';
          const chosen: Array<SelectableValue<string> & { value: string }> = c.values
            .filter(Boolean)
            .map((value) => ({ value, label: value }));
          return (
            <Stack key={i} direction="row" wrap="wrap" gap={0.5} alignItems="center">
              <Named name="Field">
                {(id) => (
                  <Combobox
                    aria-labelledby={id}
                    width={28}
                    options={fields}
                    createCustomValue
                    value={c.field || null}
                    placeholder="Field, or metadata.<key>"
                    onChange={({ value }) => change(i, { field: value, values: [] })}
                  />
                )}
              </Named>
              <Named name="Operator">
                {(id) => (
                  <Combobox<Op>
                    aria-labelledby={id}
                    width={16}
                    options={OPERATORS}
                    value={c.op}
                    onChange={({ value }) => change(i, { op: value })}
                  />
                )}
              </Named>
              {takesValue(c.op) && several && (
                <Named key={c.field} name="Value">
                  {(id) => (
                    <MultiCombobox
                      aria-labelledby={id}
                      width={36}
                      options={suggest(c.field)}
                      createCustomValue
                      value={chosen}
                      placeholder="Value or $variable"
                      onChange={(all) => change(i, { values: all.map((v) => v.value) })}
                    />
                  )}
                </Named>
              )}
              {takesValue(c.op) && !several && (
                <Input
                  key={`${c.field} ${c.values[0]}`}
                  aria-label="Value"
                  width={36}
                  defaultValue={c.values[0] ?? ''}
                  placeholder="Value or $variable"
                  onBlur={(e) => change(i, { values: [e.currentTarget.value.trim()] })}
                />
              )}
              <Button
                aria-label="Remove this condition"
                icon="times"
                variant="secondary"
                fill="text"
                onClick={() => onChange(filters.filter((_, j) => j !== i))}
              />
            </Stack>
          );
        })}
        <Button
          icon="plus"
          variant="secondary"
          onClick={() => onChange([...filters, { field: '', op: 'eq', values: [] }])}
        >
          Condition
        </Button>
      </Stack>
    </InlineField>
  );
}
