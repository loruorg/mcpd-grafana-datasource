import {
  type AdHocVariableFilter,
  type AnnotationSupport,
  CoreApp,
  type DataQueryRequest,
  type DataSourceGetTagKeysOptions,
  type DataSourceGetTagValuesOptions,
  type DataSourceInstanceSettings,
  type MetricFindValue,
  type ScopedVars,
  type TimeRange,
  getDefaultTimeRange,
} from '@grafana/data';
import { DataSourceWithBackend, getTemplateSrv } from '@grafana/runtime';
import { lastValueFrom } from 'rxjs';

import { filterFields, homeOf, NUMBERS } from './fields';
import { type Condition, type McpdOptions, type McpdQuery, type Op } from './types';
import { McpdVariableSupport } from './variables';

/** The value that makes a condition fall away. The backend reads it the same way. */
const EVERYTHING = '*';

const AD_HOC_OPERATORS: Record<string, Op> = {
  '=': 'eq',
  '=|': 'eq',
  '!=': 'ne',
  '!=|': 'ne',
  '>': 'gt',
  '<': 'lt',
  '>=': 'gte',
  '<=': 'lte',
};

export class DataSource extends DataSourceWithBackend<McpdQuery, McpdOptions> {
  readonly project: string;
  readonly showsContent: boolean;

  annotations: AnnotationSupport<McpdQuery> = {
    getDefaultQuery: () => ({ queryType: 'monitors', history: true }),
  };

  constructor(settings: DataSourceInstanceSettings<McpdOptions>) {
    super(settings);
    this.project = settings.jsonData.project || 'default';
    this.showsContent = settings.jsonData.showContent ?? false;
    this.variables = new McpdVariableSupport(this);
  }

  getDefaultQuery(app: CoreApp): Partial<McpdQuery> {
    if (app === CoreApp.Explore) {
      return { queryType: 'runs' };
    }
    return { queryType: 'numbers', source: 'traces', measures: [NUMBERS.traces[0]], format: 'series' };
  }

  filterQuery(query: McpdQuery): boolean {
    switch (query.queryType) {
      case 'run':
        return Boolean(query.traceId?.trim());
      case 'values':
        return Boolean(query.field);
      case 'runs':
      case 'monitors':
        return true;
      default:
        return Boolean(query.measures?.length);
    }
  }

  applyTemplateVariables(query: McpdQuery, scopedVars: ScopedVars, adHoc: AdHocVariableFilter[] = []): McpdQuery {
    const fill = (text?: string) => getTemplateSrv().replace(text, scopedVars);
    const filters = [
      ...(query.filters ?? []).map((c) => ({
        ...c,
        field: fill(c.field),
        values: c.values.flatMap((v) => expand(v, scopedVars)),
      })),
      ...adHoc.flatMap(fromAdHoc),
    ];
    return {
      ...query,
      project: fill(query.project),
      filters,
      where: fill(query.where),
      groupBy: query.groupBy?.flatMap((field) => expand(field, scopedVars)).filter(Boolean),
      legend: fill(query.legend),
      bucket: fill(query.bucket),
      traceId: fill(query.traceId),
    };
  }

  /** The values a field held, for a variable or a filter box. */
  async getValues(
    ask: Pick<McpdQuery, 'source' | 'field' | 'project' | 'filters'>,
    range?: TimeRange
  ): Promise<string[]> {
    const window = range ?? getDefaultTimeRange();
    const request: DataQueryRequest<McpdQuery> = {
      requestId: `mcpd-values-${ask.source}-${ask.field}`,
      app: CoreApp.Unknown,
      interval: '1m',
      intervalMs: 60_000,
      range: window,
      scopedVars: {},
      startTime: Date.now(),
      timezone: 'browser',
      targets: [{ ...ask, refId: 'values', queryType: 'values' }],
    };
    const answer = await lastValueFrom(this.query(request));
    const failure = answer.errors?.[0];
    if (failure) {
      throw new Error(failure.data?.message ?? failure.message ?? 'mcpd did not answer');
    }
    const values: unknown[] = answer.data[0]?.fields?.[0]?.values ?? [];
    return values.map(String);
  }

  async getTagKeys(_?: DataSourceGetTagKeysOptions<McpdQuery>): Promise<MetricFindValue[]> {
    return filterFields('traces').map((f) => ({ text: f.label, value: f.value }));
  }

  async getTagValues(options: DataSourceGetTagValuesOptions<McpdQuery>): Promise<MetricFindValue[]> {
    const values = await this.getValues(
      { source: homeOf(options.key, 'traces'), field: options.key },
      options.timeRange
    );
    return values.map((text) => ({ text }));
  }
}

function fromAdHoc(filter: AdHocVariableFilter): Condition[] {
  const op = AD_HOC_OPERATORS[filter.operator];
  if (!filter.key || !op) {
    return [];
  }
  return [{ field: filter.key, op, values: filter.values?.length ? filter.values : [filter.value] }];
}

/** A character that no value holds: mcpd refuses it. */
const SPLIT = '\u0000';

/** A value with a variable in it becomes each of the values that the variable has. */
export function expand(value: string, scopedVars: ScopedVars): string[] {
  const templates = getTemplateSrv();
  if (isAll(value)) {
    return [EVERYTHING];
  }
  return templates
    .replace(value, scopedVars, (held: string | string[]) => (Array.isArray(held) ? held.join(SPLIT) : held))
    .split(SPLIT);
}

/** "All" in a variable means no condition, not a list of every value there was. */
function isAll(value: string): boolean {
  const name = /^(?:\$(\w+)|\$\{(\w+)(?::\w+)?\}|\[\[(\w+)\]\])$/.exec(value)?.slice(1).find(Boolean);
  const variable = getTemplateSrv()
    .getVariables()
    .find((v) => v.name === name);
  if (!variable || !('current' in variable) || !variable.current || !('value' in variable.current)) {
    return false;
  }
  const { value: chosen } = variable.current;
  return Array.isArray(chosen) ? chosen.includes('$__all') : chosen === '$__all';
}
