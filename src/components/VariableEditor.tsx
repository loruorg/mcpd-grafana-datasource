import { type QueryEditorProps } from '@grafana/data';
import { Combobox, InlineField, Input, Stack } from '@grafana/ui';
import React from 'react';

import { type DataSource } from '../datasource';
import { groupFields, SOURCES } from '../fields';
import { type McpdOptions, type McpdQuery, type Source } from '../types';
import { Named } from './Named';

type Props = QueryEditorProps<DataSource, McpdQuery, McpdOptions>;

/** The editor of a variable: which field of what. */
export function VariableEditor({ query, onChange, datasource }: Props) {
  const source = query.source ?? 'spans';
  const change = (part: Partial<McpdQuery>) =>
    onChange({ ...query, queryType: 'values', refId: query.refId || 'variable', source, ...part });
  return (
    <Stack direction="row" wrap="wrap" gap={0}>
      <InlineField label="Values of">
        <Named name="Values of">
          {(id) => (
            <Combobox<Source>
              aria-labelledby={id}
              width={20}
              options={SOURCES}
              value={source}
              onChange={({ value }) => change({ source: value, field: groupFields(value)[0].value })}
            />
          )}
        </Named>
      </InlineField>
      <InlineField label="Field">
        <Named key={source} name="Field">
          {(id) => (
            <Combobox
              aria-labelledby={id}
              width={30}
              options={groupFields(source).map(({ value, label }) => ({ value, label }))}
              createCustomValue
              value={query.field ?? null}
              placeholder="Field, or metadata.<key>"
              onChange={({ value }) => change({ field: value })}
            />
          )}
        </Named>
      </InlineField>
      <InlineField label="Project">
        <Input
          aria-label="Project"
          width={20}
          defaultValue={query.project}
          placeholder={datasource.project}
          onBlur={(e) => change({ project: e.currentTarget.value.trim() || undefined })}
        />
      </InlineField>
    </Stack>
  );
}
