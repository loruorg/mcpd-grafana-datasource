import { Button, Combobox, InlineField, Input, MultiCombobox, RadioButtonGroup, Stack } from '@grafana/ui';
import React from 'react';

import { AGGREGATES, groupFields, isSameNumber, NUMBERS, numberFields, SOURCES } from '../fields';
import { type McpdQuery, type Measure, type Source } from '../types';
import { Named } from './Named';

interface Props {
  query: McpdQuery;
  onChange: (change: Partial<McpdQuery>) => void;
}

const OTHER = 'other';
/** mcpd takes at most this many numbers, and this many fields to group by. */
const MOST_NUMBERS = 10;
const MOST_GROUPS = 4;

const FORMATS: Array<{ value: NonNullable<McpdQuery['format']>; label: string; description: string }> = [
  { value: 'series', label: 'Over time', description: 'A line for each group' },
  { value: 'totals', label: 'Totals', description: 'A row for each group, over the whole time range' },
];

export function Numbers({ query, onChange }: Props) {
  const source = query.source ?? 'traces';
  const measures = query.measures ?? [];
  const setMeasure = (i: number, measure: Measure) =>
    onChange({ measures: measures.map((m, j) => (i === j ? measure : m)) });

  const chooseSource = (next: Source) =>
    onChange({ source: next, measures: [NUMBERS[next][0]], groupBy: [], filters: [] });

  return (
    <>
      <Stack direction="row" wrap="wrap" gap={0}>
        <InlineField label="Read" labelWidth={14}>
          <Named name="Read">
            {(id) => (
              <Combobox<Source>
                aria-labelledby={id}
                width={20}
                options={SOURCES}
                value={source}
                onChange={({ value }) => chooseSource(value)}
              />
            )}
          </Named>
        </InlineField>
        <InlineField label="As">
          <RadioButtonGroup
            aria-label="As"
            options={FORMATS}
            value={query.format ?? 'series'}
            onChange={(format) => onChange({ format })}
          />
        </InlineField>
      </Stack>
      <InlineField label="Show" labelWidth={14} grow>
        <Stack direction="row" wrap="wrap" gap={0.5} alignItems="center">
          {measures.map((m, i) => (
            <Number
              key={i}
              source={source}
              measure={m}
              onChange={(next) => setMeasure(i, next)}
              onRemove={
                measures.length > 1 ? () => onChange({ measures: measures.filter((_, j) => j !== i) }) : undefined
              }
            />
          ))}
          <Button
            icon="plus"
            variant="secondary"
            disabled={measures.length >= MOST_NUMBERS}
            onClick={() => {
              const next = NUMBERS[source].find((n) => !measures.some((m) => m.label === n.label));
              if (next) {
                onChange({ measures: [...measures, next] });
              }
            }}
          >
            Number
          </Button>
        </Stack>
      </InlineField>
      <Stack direction="row" wrap="wrap" gap={0}>
        <InlineField
          label="Group by"
          labelWidth={14}
          tooltip="The model and the provider belong to steps: read Steps to group by them. Write metadata.<key> for a value of your own."
        >
          <Named key={source} name="Group by">
            {(id) => (
              <MultiCombobox
                aria-labelledby={id}
                width={44}
                options={groupFields(source).map(({ value, label }) => ({ value, label }))}
                createCustomValue
                value={query.groupBy ?? []}
                placeholder="Nothing"
                onChange={(chosen) => onChange({ groupBy: chosen.slice(0, MOST_GROUPS).map((c) => c.value) })}
              />
            )}
          </Named>
        </InlineField>
        {(query.groupBy?.length ?? 0) > 0 && (
          <InlineField
            label="Limit"
            tooltip="How many groups to show, the largest first by the first number. 200 at most."
          >
            <Input
              aria-label="Limit"
              type="number"
              min={1}
              max={200}
              width={10}
              defaultValue={query.limit}
              placeholder="20"
              onBlur={(e) => onChange({ limit: e.currentTarget.valueAsNumber || undefined })}
            />
          </InlineField>
        )}
      </Stack>
    </>
  );
}

interface NumberProps {
  source: Source;
  measure: Measure;
  onChange: (measure: Measure) => void;
  onRemove?: () => void;
}

/** One number: a usual one by its name, or any function over any field. */
function Number({ source, measure, onChange, onRemove }: NumberProps) {
  const usual = NUMBERS[source];
  const at = usual.findIndex((n) => isSameNumber(n, measure));
  const options = [
    ...usual.map((n, i) => ({ value: String(i), label: n.label ?? n.agg })),
    { value: OTHER, label: 'Another number' },
  ];
  const own = (change: Partial<Measure>): Measure => {
    const next = { ...measure, ...change, label: undefined };
    return next.agg === 'count' ? { agg: 'count' } : next;
  };
  return (
    <Stack direction="row" gap={0.25} alignItems="center">
      <Named name="Number">
        {(id) => (
          <Combobox
            aria-labelledby={id}
            width={26}
            options={options}
            value={at < 0 ? OTHER : String(at)}
            onChange={({ value }) =>
              onChange(value === OTHER ? { agg: 'max', field: numberFields(source)[0].value } : usual[+value])
            }
          />
        )}
      </Named>
      {at < 0 && (
        <>
          <Named name="Function">
            {(id) => (
              <Combobox
                aria-labelledby={id}
                width={18}
                options={AGGREGATES}
                value={measure.agg}
                onChange={({ value }) => onChange(own({ agg: value }))}
              />
            )}
          </Named>
          {measure.agg !== 'count' && (
            <Named name="Field of the number">
              {(id) => (
                <Combobox
                  aria-labelledby={id}
                  width={24}
                  options={[
                    ...numberFields(source),
                    ...(measure.agg === 'count_distinct' ? groupFields(source) : []),
                  ].map(({ value, label }) => ({ value, label }))}
                  createCustomValue
                  value={measure.field ?? null}
                  onChange={({ value }) => onChange(own({ field: value }))}
                />
              )}
            </Named>
          )}
        </>
      )}
      {onRemove && (
        <Button aria-label="Remove this number" icon="times" variant="secondary" fill="text" onClick={onRemove} />
      )}
    </Stack>
  );
}
