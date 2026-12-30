import { CoreApp, type DataSourceInstanceSettings, type ScopedVars } from '@grafana/data';

import { DataSource } from './datasource';
import { filterFields, homeOf, NUMBERS } from './fields';
import { type McpdOptions, type McpdQuery } from './types';

/** The variables of a dashboard, in the few forms that a query meets. */
const held: Record<string, string | string[]> = { model: ['gpt-4o', 'o3, mini'], environment: '$__all', id: 'abc' };

// The editor of variables loads all of @grafana/ui, which takes a minute.
jest.mock('./variables', () => ({ McpdVariableSupport: class {} }));

jest.mock('@grafana/runtime', () => ({
  DataSourceWithBackend: class {},
  config: {},
  getTemplateSrv: () => ({
    getVariables: () => Object.entries(held).map(([name, value]) => ({ name, current: { value } })),
    replace: (text = '', _: ScopedVars, format?: (value: string | string[]) => string) =>
      text.replace(/\$\{?(\w+)\}?/g, (whole, name: string) => {
        const value = held[name];
        if (value === undefined) {
          return whole;
        }
        return format ? format(value) : `{${[value].flat().join(',')}}`.replace(/^\{([^,]*)\}$/, '$1');
      }),
  }),
}));

const make = (jsonData: McpdOptions = {}) => new DataSource({ jsonData } as DataSourceInstanceSettings<McpdOptions>);

const query = (part: Partial<McpdQuery>): McpdQuery => ({ refId: 'A', queryType: 'numbers', ...part });

describe('variables in a query', () => {
  it('turns several values into a list, commas and all', () => {
    const filled = make().applyTemplateVariables(
      query({ filters: [{ field: 'model', op: 'eq', values: ['$model'] }] }),
      {}
    );
    expect(filled.filters).toEqual([{ field: 'model', op: 'eq', values: ['gpt-4o', 'o3, mini'] }]);
  });

  it('drops the condition when "All" is chosen', () => {
    for (const written of ['$environment', '${environment}', '[[environment]]']) {
      const filled = make().applyTemplateVariables(
        query({ filters: [{ field: 'environment', op: 'eq', values: [written] }] }),
        {}
      );
      expect(filled.filters?.[0].values).toEqual(['*']);
    }
  });

  it('fills in the trace ID and leaves $__interval to the backend', () => {
    const filled = make().applyTemplateVariables(
      query({ queryType: 'run', traceId: '$id', bucket: '$__interval' }),
      {}
    );
    expect(filled.traceId).toBe('abc');
    expect(filled.bucket).toBe('$__interval');
  });

  it('adds the ad hoc filters of the dashboard', () => {
    const filled = make().applyTemplateVariables(query({}), {}, [
      { key: 'release', operator: '!=', value: '2.4.0' },
      { key: 'model', operator: '=|', value: 'a', values: ['a', 'b'] },
      { key: 'name', operator: '=~', value: 'x' },
    ]);
    expect(filled.filters).toEqual([
      { field: 'release', op: 'ne', values: ['2.4.0'] },
      { field: 'model', op: 'eq', values: ['a', 'b'] },
    ]);
  });
});

describe('which queries run', () => {
  it('waits for what a query needs', () => {
    const source = make();
    expect(source.filterQuery(query({ queryType: 'run', traceId: ' ' }))).toBe(false);
    expect(source.filterQuery(query({ measures: [] }))).toBe(false);
    expect(source.filterQuery(query({ queryType: 'runs' }))).toBe(true);
    expect(source.filterQuery({ refId: 'A', ...source.getDefaultQuery(CoreApp.Dashboard) })).toBe(true);
  });
});

describe('fields', () => {
  it('names each number once for a source, because mcpd refuses a name twice', () => {
    for (const numbers of Object.values(NUMBERS)) {
      const names = numbers.map((n) => n.label);
      expect(new Set(names).size).toBe(names.length);
    }
  });

  it('finds the values of a step field among the steps', () => {
    expect(homeOf('model', 'traces')).toBe('spans');
    expect(homeOf('release', 'spans')).toBe('spans');
    expect(homeOf('tool_count', 'spans')).toBe('traces');
    expect(homeOf('metadata.tier', 'scores')).toBe('scores');
    expect(filterFields('traces').map((f) => f.value)).toContain('model');
  });
});
