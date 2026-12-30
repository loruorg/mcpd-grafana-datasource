import { CoreApp, type QueryEditorProps } from '@grafana/data';
import { Combobox, InlineField, InlineSwitch, Input, RadioButtonGroup, Stack } from '@grafana/ui';
import React, { type ChangeEvent, useEffect } from 'react';

import { type DataSource } from '../datasource';
import { type McpdOptions, type McpdQuery, type QueryType } from '../types';
import { Filters } from './Filters';
import { Named } from './Named';
import { Numbers } from './Numbers';

type Props = QueryEditorProps<DataSource, McpdQuery, McpdOptions>;

const KINDS: Array<{ value: QueryType; label: string; description: string }> = [
  { value: 'numbers', label: 'Numbers', description: 'Runs, failures, cost, tokens, durations and scores' },
  { value: 'runs', label: 'Runs', description: 'A table of runs' },
  { value: 'run', label: 'One run', description: 'One run as a trace' },
  { value: 'monitors', label: 'Monitors', description: 'What the monitors of mcpd say' },
];

const SORTS = [
  { value: 'start_time', label: 'Start' },
  { value: 'cost', label: 'Cost' },
  { value: 'duration', label: 'Duration' },
  { value: 'tokens', label: 'Tokens' },
  { value: 'span_count', label: 'Steps' },
  { value: 'score', label: 'Score' },
];

const ORDERS: Array<{ value: 'desc' | 'asc'; label: string }> = [
  { value: 'desc', label: 'Highest first' },
  { value: 'asc', label: 'Lowest first' },
];

export function QueryEditor({ query, onChange, onRunQuery, datasource, app }: Props) {
  useEffect(() => {
    // Grafana gives a new panel an empty query when only its data source changes.
    if (!query.queryType) {
      onChange({ ...datasource.getDefaultQuery(app ?? CoreApp.Unknown), ...query });
      onRunQuery();
    }
  }, [app, datasource, onChange, onRunQuery, query]);

  const kind = query.queryType ?? 'numbers';
  const change = (part: Partial<McpdQuery>) => {
    onChange({ ...query, ...part });
    onRunQuery();
  };
  const filters = (
    <Filters
      datasource={datasource}
      source={kind === 'runs' ? 'traces' : (query.source ?? 'traces')}
      project={query.project}
      filters={query.filters ?? []}
      onChange={(next) => change({ filters: next })}
    />
  );

  return (
    <Stack direction="column" gap={0}>
      <InlineField label="Query" labelWidth={14}>
        <RadioButtonGroup
          aria-label="Query"
          options={KINDS}
          value={kind}
          onChange={(queryType) => change({ queryType, limit: undefined })}
        />
      </InlineField>

      {kind === 'numbers' && (
        <>
          <Numbers query={query} onChange={change} />
          {filters}
          <Stack direction="row" wrap="wrap" gap={0}>
            {query.format !== 'totals' && (
              <>
                <InlineField
                  label="Interval"
                  labelWidth={14}
                  tooltip="The time that each point covers, such as 5m, 1h or 1d. Empty, it is the interval of the panel."
                >
                  <Input
                    aria-label="Interval"
                    width={16}
                    defaultValue={query.bucket}
                    placeholder="$__interval"
                    onBlur={(e) => change({ bucket: e.currentTarget.value.trim() || undefined })}
                  />
                </InlineField>
                <InlineField label="Legend" tooltip="Such as {{model}}. {{measure}} is the name of the number.">
                  <Input
                    aria-label="Legend"
                    width={28}
                    defaultValue={query.legend}
                    placeholder="The group"
                    onBlur={(e) => change({ legend: e.currentTarget.value || undefined })}
                  />
                </InlineField>
              </>
            )}
            <More query={query} change={change} defaultProject={datasource.project} />
          </Stack>
        </>
      )}

      {kind === 'runs' && (
        <>
          {filters}
          <Stack direction="row" wrap="wrap" gap={0}>
            <InlineField label="Sort by" labelWidth={14}>
              <Named name="Sort by">
                {(id) => (
                  <Combobox
                    aria-labelledby={id}
                    width={16}
                    options={SORTS}
                    value={query.sort ?? 'start_time'}
                    onChange={({ value }) => change({ sort: value })}
                  />
                )}
              </Named>
            </InlineField>
            <InlineField>
              <Named name="Order">
                {(id) => (
                  <Combobox<'desc' | 'asc'>
                    aria-labelledby={id}
                    width={18}
                    options={ORDERS}
                    value={query.order ?? 'desc'}
                    onChange={({ value }) => change({ order: value })}
                  />
                )}
              </Named>
            </InlineField>
            <InlineField label="Limit" tooltip="How many runs to list, 500 at most.">
              <Input
                aria-label="Limit"
                type="number"
                min={1}
                max={500}
                width={10}
                defaultValue={query.limit}
                placeholder="50"
                onBlur={(e) => change({ limit: e.currentTarget.valueAsNumber || undefined })}
              />
            </InlineField>
            {datasource.showsContent && (
              <InlineField label="Question and answer">
                <InlineSwitch
                  aria-label="Question and answer"
                  value={query.preview ?? false}
                  onChange={(e: ChangeEvent<HTMLInputElement>) => change({ preview: e.target.checked })}
                />
              </InlineField>
            )}
            <More query={query} change={change} defaultProject={datasource.project} />
          </Stack>
        </>
      )}

      {kind === 'run' && (
        <InlineField label="Trace ID" labelWidth={14} tooltip="The table of runs has it in its last column.">
          <Input
            key={query.traceId}
            aria-label="Trace ID"
            width={50}
            defaultValue={query.traceId}
            placeholder="32 characters, or $variable"
            onBlur={(e) => change({ traceId: e.currentTarget.value.trim() })}
          />
        </InlineField>
      )}

      {kind === 'monitors' && (
        <Stack direction="row" wrap="wrap" gap={0}>
          <InlineField label="Show" labelWidth={14}>
            <RadioButtonGroup
              aria-label="Show"
              options={[
                { value: false, label: 'Now' },
                { value: true, label: 'When they fired' },
              ]}
              value={query.history ?? false}
              onChange={(history) => change({ history })}
            />
          </InlineField>
          <More query={query} change={change} defaultProject={datasource.project} />
        </Stack>
      )}
    </Stack>
  );
}

interface MoreProps {
  query: McpdQuery;
  change: (part: Partial<McpdQuery>) => void;
  defaultProject: string;
}

function More({ query, change, defaultProject }: MoreProps) {
  return (
    <>
      <InlineField label="Project" tooltip="Another project than the one in the settings of the data source.">
        <Input
          aria-label="Project"
          width={20}
          defaultValue={query.project}
          placeholder={defaultProject}
          onBlur={(e) => change({ project: e.currentTarget.value.trim() || undefined })}
        />
      </InlineField>
      {query.queryType !== 'monitors' && (
        <InlineField
          label="JSON filter"
          tooltip='A filter of mcpd, for questions that the conditions cannot ask, such as {"or": [...]}. The Runs screen of mcpd copies one.'
        >
          <Input
            aria-label="JSON filter"
            width={30}
            defaultValue={query.where}
            placeholder='{"or": [...]}'
            onBlur={(e) => change({ where: e.currentTarget.value.trim() || undefined })}
          />
        </InlineField>
      )}
    </>
  );
}
