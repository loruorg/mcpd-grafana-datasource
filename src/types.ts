import { type DataSourceJsonData } from '@grafana/data';
import { type DataQuery } from '@grafana/schema';

/** What a query reads, as mcpd names it. */
export type Source = 'traces' | 'spans' | 'scores' | 'feedback' | 'metrics';

/** What a query answers with. `values` is for variables and filter boxes only. */
export type QueryType = 'numbers' | 'runs' | 'run' | 'monitors' | 'values';

/** A filter in the JSON of mcpd. */
export type Where = Record<string, unknown>;

/** One number, in the form that mcpd takes it. */
export interface Measure {
  agg: string;
  field?: string;
  label?: string;
  filter?: Where;
}

export type Op = 'eq' | 'ne' | 'gt' | 'gte' | 'lt' | 'lte' | 'contains' | 'starts_with' | 'exists' | 'not_exists';

export interface Condition {
  field: string;
  op: Op;
  values: string[];
}

export interface McpdQuery extends DataQuery {
  queryType?: QueryType;
  /** Another project than the one of the data source. */
  project?: string;
  source?: Source;
  filters?: Condition[];
  where?: string;
  limit?: number;

  measures?: Measure[];
  groupBy?: string[];
  format?: 'series' | 'totals';
  bucket?: string;
  legend?: string;

  sort?: string;
  order?: 'asc' | 'desc';
  preview?: boolean;

  traceId?: string;

  history?: boolean;

  field?: string;
}

export interface McpdOptions extends DataSourceJsonData {
  project?: string;
  /** Where people open mcpd, when Grafana reaches it at another address. */
  appUrl?: string;
  /** Lets prompts, answers, tool data and error texts out of the backend. */
  showContent?: boolean;
  enableSecureSocksProxy?: boolean;
}

export interface McpdSecrets {
  apiKey?: string;
}
