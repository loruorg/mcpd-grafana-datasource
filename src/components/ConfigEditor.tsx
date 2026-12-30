import { type DataSourcePluginOptionsEditorProps } from '@grafana/data';
import { config } from '@grafana/runtime';
import { FieldSet, InlineField, InlineSwitch, Input, SecretInput, SecureSocksProxySettings } from '@grafana/ui';
import React, { type ChangeEvent } from 'react';

import { type McpdOptions, type McpdSecrets } from '../types';

type Props = DataSourcePluginOptionsEditorProps<McpdOptions, McpdSecrets>;

const LABEL = 24;
const INPUT = 50;

export function ConfigEditor({ options, onOptionsChange }: Props) {
  const { jsonData, secureJsonData, secureJsonFields } = options;
  const setJson = (change: Partial<McpdOptions>) =>
    onOptionsChange({ ...options, jsonData: { ...jsonData, ...change } });

  return (
    <>
      <FieldSet label="Connection">
        <InlineField
          label="URL"
          labelWidth={LABEL}
          tooltip="Where the Grafana server reaches mcpd. For hosted mcpd it is https://api.mcpd.sh."
        >
          <Input
            id="mcpd-url"
            width={INPUT}
            value={options.url}
            placeholder="http://localhost:4317"
            onChange={(e: ChangeEvent<HTMLInputElement>) => onOptionsChange({ ...options, url: e.target.value })}
          />
        </InlineField>
        <InlineField
          label="Read key"
          labelWidth={LABEL}
          tooltip="A key with the read scope. It stays on the Grafana server. Leave it empty when mcpd runs without keys."
        >
          <SecretInput
            id="mcpd-key"
            width={INPUT}
            isConfigured={Boolean(secureJsonFields?.apiKey)}
            value={secureJsonData?.apiKey ?? ''}
            placeholder="Empty when mcpd has no keys"
            onChange={(e: ChangeEvent<HTMLInputElement>) =>
              onOptionsChange({ ...options, secureJsonData: { apiKey: e.target.value } })
            }
            onReset={() =>
              onOptionsChange({
                ...options,
                secureJsonFields: { ...secureJsonFields, apiKey: false },
                secureJsonData: { apiKey: '' },
              })
            }
          />
        </InlineField>
        <InlineField
          label="Project"
          labelWidth={LABEL}
          tooltip="The mcpd project to read. Several with commas between them, or * for every project that the key reaches."
        >
          <Input
            id="mcpd-project"
            width={INPUT}
            value={jsonData.project ?? ''}
            placeholder="default"
            onChange={(e: ChangeEvent<HTMLInputElement>) => setJson({ project: e.target.value })}
          />
        </InlineField>
        {config.secureSocksDSProxyEnabled && (
          <SecureSocksProxySettings options={options} onOptionsChange={onOptionsChange} />
        )}
      </FieldSet>
      <FieldSet label="In Grafana">
        <InlineField
          label="Address for links"
          labelWidth={LABEL}
          tooltip="Where people open mcpd in a browser. Fill it in when that is another address than the URL above."
        >
          <Input
            id="mcpd-app-url"
            width={INPUT}
            value={jsonData.appUrl ?? ''}
            placeholder="The same as the URL"
            onChange={(e: ChangeEvent<HTMLInputElement>) => setJson({ appUrl: e.target.value })}
          />
        </InlineField>
        <InlineField
          label="Prompts and answers"
          labelWidth={LABEL}
          tooltip="Off, the Grafana server never passes on prompts, answers, tool data and error texts. On, everyone who can use this data source can read them."
        >
          <InlineSwitch
            id="mcpd-content"
            value={jsonData.showContent ?? false}
            onChange={(e: ChangeEvent<HTMLInputElement>) => setJson({ showContent: e.target.checked })}
          />
        </InlineField>
      </FieldSet>
    </>
  );
}
