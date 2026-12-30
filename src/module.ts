import { DataSourcePlugin } from '@grafana/data';

import { ConfigEditor } from './components/ConfigEditor';
import { QueryEditor } from './components/QueryEditor';
import { DataSource } from './datasource';
import { type McpdOptions, type McpdQuery, type McpdSecrets } from './types';

export const plugin = new DataSourcePlugin<DataSource, McpdQuery, McpdOptions, McpdSecrets>(DataSource)
  .setConfigEditor(ConfigEditor)
  .setQueryEditor(QueryEditor);
