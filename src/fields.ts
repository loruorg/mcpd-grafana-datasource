import { type Measure, type Op, type Source } from './types';

interface Choice<T extends string> {
  value: T;
  label: string;
  description?: string;
}

export const SOURCES: Array<Choice<Source>> = [
  { value: 'traces', label: 'Runs', description: 'Whole runs of an agent' },
  { value: 'spans', label: 'Steps', description: 'Model calls, tool calls and retrievals in the runs' },
  { value: 'scores', label: 'Scores', description: 'What scorers and judges said' },
  { value: 'feedback', label: 'Feedback', description: 'What people said' },
  { value: 'metrics', label: 'Metrics', description: 'Metric points that your code sent' },
];

const FAILED = { field: 'outcome', op: 'eq', value: 'failed' };
const MODEL_CALL = { field: 'model', op: 'exists', value: true };

const cost: Measure = { agg: 'sum', field: 'cost', label: 'Cost' };
const tokens: Measure[] = [
  { agg: 'sum', field: 'input_tokens', label: 'Input tokens' },
  { agg: 'sum', field: 'output_tokens', label: 'Output tokens' },
  { agg: 'sum', field: 'total_tokens', label: 'Tokens' },
];
const durations: Measure[] = [
  { agg: 'p50', field: 'duration_ms', label: 'Median duration' },
  { agg: 'p90', field: 'duration_ms', label: 'p90 duration' },
  { agg: 'p95', field: 'duration_ms', label: 'p95 duration' },
  { agg: 'p99', field: 'duration_ms', label: 'p99 duration' },
];

/** The numbers people ask for, for each source. The first one is what a new query shows. */
export const NUMBERS: Record<Source, Measure[]> = {
  traces: [
    { agg: 'count', label: 'Runs' },
    { agg: 'count', label: 'Failed runs', filter: FAILED },
    { agg: 'share', label: 'Failure rate', filter: FAILED },
    cost,
    { agg: 'mean', field: 'cost', label: 'Mean cost of a run' },
    ...tokens,
    ...durations,
    { agg: 'mean', field: 'min_score', label: 'Mean of the lowest score' },
    { agg: 'count_distinct', field: 'user_id', label: 'Users' },
    { agg: 'count_distinct', field: 'session_id', label: 'Sessions' },
    { agg: 'sum', field: 'tool_count', label: 'Tool calls' },
  ],
  spans: [
    { agg: 'count', label: 'Steps' },
    { agg: 'count', label: 'Model calls', filter: MODEL_CALL },
    { agg: 'count', label: 'Failed steps', filter: FAILED },
    { agg: 'share', label: 'Failure rate', filter: FAILED },
    cost,
    ...tokens,
    ...durations,
    { agg: 'p95', field: 'time_to_first_token_ms', label: 'p95 time to first token' },
  ],
  scores: [
    { agg: 'mean', field: 'value', label: 'Mean score' },
    { agg: 'min', field: 'value', label: 'Lowest score' },
    { agg: 'p50', field: 'value', label: 'Median score' },
    { agg: 'count', label: 'Scores' },
  ],
  feedback: [
    { agg: 'count', label: 'Feedback' },
    { agg: 'mean', field: 'rating', label: 'Mean rating' },
    { agg: 'count_distinct', field: 'author_id', label: 'People' },
  ],
  metrics: [
    { agg: 'mean', field: 'value', label: 'Mean' },
    { agg: 'sum', field: 'value', label: 'Sum' },
    { agg: 'max', field: 'value', label: 'Highest' },
    { agg: 'p95', field: 'value', label: 'p95' },
    { agg: 'count', label: 'Points' },
  ],
};

export const AGGREGATES: Array<Choice<string>> = [
  { value: 'count', label: 'Count' },
  { value: 'count_distinct', label: 'Count different' },
  { value: 'sum', label: 'Sum' },
  { value: 'mean', label: 'Mean' },
  { value: 'min', label: 'Lowest' },
  { value: 'max', label: 'Highest' },
  { value: 'p50', label: 'Median' },
  { value: 'p90', label: 'p90' },
  { value: 'p95', label: 'p95' },
  { value: 'p99', label: 'p99' },
];

/** What a field holds. It decides where the field can be used. */
type Holds = 'name' | 'number' | 'text';

interface Field {
  value: string;
  label: string;
  holds: Holds;
}

const name = (value: string, label: string): Field => ({ value, label, holds: 'name' });
const number = (value: string, label: string): Field => ({ value, label, holds: 'number' });

const CONTEXT = [
  name('environment', 'Environment'),
  name('release', 'Release'),
  name('user_id', 'User'),
  name('session_id', 'Session'),
  name('thread_id', 'Thread'),
  name('service_name', 'Service'),
  name('service_version', 'Service version'),
  name('resource_id', 'Resource'),
  name('tag', 'Tag'),
  name('experiment_id', 'Experiment'),
  name('project', 'Project'),
];

const MEASURED = [
  number('duration_ms', 'Duration (ms)'),
  number('cost', 'Cost'),
  number('input_tokens', 'Input tokens'),
  number('output_tokens', 'Output tokens'),
  number('total_tokens', 'Tokens'),
];

const RUN_ONLY = [
  number('span_count', 'Steps'),
  number('error_count', 'Failed steps'),
  number('model_count', 'Model calls'),
  number('tool_count', 'Tool calls'),
  number('min_score', 'Lowest score'),
];

const STEP_ONLY = [
  name('model', 'Model'),
  name('provider', 'Provider'),
  name('entity_name', 'Agent or tool'),
  name('entity_kind', 'Kind of agent or tool'),
  name('tool_version', 'Tool version'),
  name('mcp_server', 'MCP server'),
  name('finish_reason', 'Finish reason'),
];

const TEXT: Field = { value: 'text', label: 'Words in the texts', holds: 'text' };
const OUTCOME = name('outcome', 'Outcome');

/** The fields each source has of its own. */
const FIELDS: Record<Source, Field[]> = {
  traces: [name('name', 'Agent (name of the run)'), OUTCOME, ...CONTEXT, ...MEASURED, ...RUN_ONLY, TEXT],
  spans: [
    ...STEP_ONLY,
    name('name', 'Name of the step'),
    name('kind', 'Kind of step'),
    OUTCOME,
    ...CONTEXT,
    ...MEASURED,
    number('time_to_first_token_ms', 'Time to first token (ms)'),
    TEXT,
  ],
  scores: [
    name('scorer_id', 'Scorer'),
    name('scorer_version', 'Scorer version'),
    name('label', 'Label'),
    name('source', 'Where it was scored'),
    name('environment', 'Environment'),
    name('experiment_id', 'Experiment'),
    name('project', 'Project'),
    number('value', 'Score'),
  ],
  feedback: [
    name('kind', 'Kind'),
    name('value', 'Value'),
    name('author_kind', 'Who gave it'),
    name('environment', 'Environment'),
    name('project', 'Project'),
    number('rating', 'Rating'),
  ],
  metrics: [
    name('name', 'Metric'),
    name('kind', 'Kind'),
    name('unit', 'Unit'),
    name('environment', 'Environment'),
    name('project', 'Project'),
    number('value', 'Value'),
  ],
};

export const groupFields = (source: Source) => FIELDS[source].filter((f) => f.holds === 'name');

export const numberFields = (source: Source) => FIELDS[source].filter((f) => f.holds === 'number');

/** A run can also be filtered by what one of its steps did, and a step by its run. */
export const filterFields = (source: Source): Field[] => {
  switch (source) {
    case 'traces':
      return [...FIELDS.traces, ...STEP_ONLY];
    case 'spans':
      return [...FIELDS.spans, ...RUN_ONLY];
    default:
      return FIELDS[source];
  }
};

/** The source that lists the values of a field, for a filter on another source. */
export const homeOf = (field: string, source: Source): Source => {
  const named = (fields: Field[]) => fields.some((f) => f.value === field);
  if (source === 'traces' && (named(STEP_ONLY) || field.startsWith('attributes.'))) {
    return 'spans';
  }
  return source === 'spans' && named(RUN_ONLY) ? 'traces' : source;
};

export const OPERATORS: Array<Choice<Op>> = [
  { value: 'eq', label: '=', description: 'Is one of these' },
  { value: 'ne', label: '!=', description: 'Is none of these, or has no value' },
  { value: 'gt', label: '>' },
  { value: 'gte', label: '>=' },
  { value: 'lt', label: '<' },
  { value: 'lte', label: '<=' },
  { value: 'contains', label: 'contains' },
  { value: 'starts_with', label: 'starts with' },
  { value: 'exists', label: 'has a value' },
  { value: 'not_exists', label: 'has no value' },
];

export const takesValue = (op: Op) => op !== 'exists' && op !== 'not_exists';

export const isSameNumber = (a: Measure, b: Measure) =>
  a.agg === b.agg && a.field === b.field && JSON.stringify(a.filter) === JSON.stringify(b.filter);
