import { CustomVariableSupport, type DataQueryRequest, type DataQueryResponse } from '@grafana/data';
import { type Observable } from 'rxjs';

import { VariableEditor } from './components/VariableEditor';
import { type DataSource } from './datasource';
import { type McpdQuery } from './types';

/** Variables list what a field held in the time range of the dashboard. */
export class McpdVariableSupport extends CustomVariableSupport<DataSource, McpdQuery> {
  editor = VariableEditor;

  constructor(private readonly datasource: DataSource) {
    super();
  }

  query(request: DataQueryRequest<McpdQuery>): Observable<DataQueryResponse> {
    return this.datasource.query({
      ...request,
      targets: request.targets.map((query) => ({ ...query, queryType: 'values', refId: query.refId || 'variable' })),
    });
  }

  getDefaultQuery(): Partial<McpdQuery> {
    return { queryType: 'values', source: 'spans', field: 'model' };
  }
}
