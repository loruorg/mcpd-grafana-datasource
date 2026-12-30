// Writes six hours of runs of four invented agents to a running mcpd, for the
// development environment and the end-to-end tests. With `live` it then adds a
// run every few seconds.
//
//   node dev/seed.mjs http://localhost:4317 [ingest key] [live]

import { createHash } from 'node:crypto';

const [endpoint = 'http://localhost:4317', key = '', mode = ''] = process.argv.slice(2);
const HOUR = 3_600_000;

/** The same runs each time, so that a second start changes nothing. */
let state = 42;
const random = () => {
  state = (state * 1_103_515_245 + 12_345) % 2_147_483_648;
  return state / 2_147_483_648;
};
const pick = (list) => list[Math.floor(random() * list.length)];
const between = (low, high) => low + random() * (high - low);
const id = (text, length) => createHash('sha256').update(text).digest('hex').slice(0, length);

const AGENTS = [
  { name: 'support_agent', model: 'gpt-4o', provider: 'openai', tool: 'lookup_order', fails: 0.05, share: 5 },
  { name: 'refund_agent', model: 'gpt-4o-mini', provider: 'openai', tool: 'returns_policy', fails: 0.16, share: 3 },
  {
    name: 'research_agent',
    model: 'claude-sonnet-4-5',
    provider: 'anthropic',
    tool: 'web_search',
    fails: 0.03,
    share: 2,
  },
  { name: 'triage_agent', model: 'gpt-4o-mini', provider: 'openai', tool: 'read_ticket', fails: 0.02, share: 6 },
];
const WEIGHTED = AGENTS.flatMap((a) => Array.from({ length: a.share }, () => a));

function runAt(start, n) {
  const agent = pick(WEIGHTED);
  const trace = id(`run-${n}-${start}`, 32);
  const release = start > Date.now() - 2 * HOUR ? '2.4.0' : '2.3.1';
  const failed = random() < agent.fails * (release === '2.4.0' && agent.name === 'refund_agent' ? 2.5 : 1);
  const user = `customer-${Math.floor(between(1, 40))}`;
  const correlation = {
    project: 'default',
    environment: random() < 0.85 ? 'production' : 'staging',
    service_name: agent.name.replace('_', '-'),
    service_version: release,
    release,
    user_id: user,
    session_id: `session-${user}-${Math.floor(start / HOUR)}`,
  };
  const at = (ms) => new Date(start + ms).toISOString();
  const span = (step, parent, name, kind, from, to, rest) => ({
    trace_id: trace,
    span_id: id(`${trace}-${step}`, 16),
    parent_span_id: parent === null ? undefined : id(`${trace}-${parent}`, 16),
    name,
    kind,
    status: 'ok',
    start_time: at(from),
    end_time: at(to),
    is_root: parent === null,
    is_event: false,
    correlation,
    received_at: at(to),
    ...rest,
  });
  const call = (step, from, to, input, output, reason) =>
    span(step, 0, `chat ${agent.model}`, 'model_generation', from, to, {
      model: agent.model,
      provider: agent.provider,
      entity_kind: 'model',
      entity_name: agent.model,
      finish_reason: reason,
      time_to_first_token_ms: Math.min(to - from, between(180, 700)),
      usage: {
        input_tokens: input,
        output_tokens: output,
        input_details: { cache_read: Math.floor(input * 0.6) },
      },
      input: [{ role: 'user', content: `Order ${1000 + (n % 9000)}: where is my parcel?` }],
      output: { role: 'assistant', content: reason === 'stop' ? 'It arrives on Friday.' : 'I will look that up.' },
    });

  const first = between(400, 2200);
  const tool = first + between(40, 900);
  const second = tool + between(500, 3000) * (agent.name === 'research_agent' ? 2.5 : 1);
  const input = Math.floor(between(900, 5200)) * (agent.name === 'research_agent' ? 4 : 1);
  const error = { message: 'The order service did not answer in 800 ms', kind: 'TimeoutError', retryable: true };
  const spans = [
    span(0, null, agent.name, 'agent_run', 0, failed ? tool + 20 : second + 15, {
      entity_kind: 'agent',
      entity_name: agent.name,
      status: failed ? 'error' : 'ok',
      error: failed ? error : undefined,
      tags: [agent.name === 'triage_agent' ? 'internal' : 'customer'],
      input: `Order ${1000 + (n % 9000)}: where is my parcel?`,
      output: failed ? undefined : 'It arrives on Friday.',
    }),
    call(1, 10, first, input, Math.floor(between(20, 90)), 'tool_calls'),
    span(2, 0, agent.tool, 'tool_call', first + 5, tool, {
      entity_kind: 'tool',
      entity_name: agent.tool,
      tool_version: release === '2.4.0' ? '1.1.0' : '1.0.0',
      status: failed ? 'error' : 'ok',
      error: failed ? error : undefined,
      input: { order: 1000 + (n % 9000) },
      output: failed ? undefined : { status: 'in transit', expected: 'Friday' },
    }),
  ];
  if (!failed) {
    spans.push(call(3, tool + 10, second, input + 300, Math.floor(between(80, 700)), 'stop'));
  }
  const score = (scorer, low, high) => ({
    score_id: id(`${trace}-${scorer}`, 32),
    trace_id: trace,
    scorer_id: scorer,
    source: 'live',
    value: Number(between(low, high).toFixed(3)),
    min: 0,
    max: 1,
    timestamp: at(second + 500),
    correlation,
  });
  const scores = failed
    ? []
    : [score('answer_relevance', 0.7, 1), score('faithfulness', release === '2.4.0' ? 0.45 : 0.75, 1)];
  return { spans, scores };
}

async function send(batch) {
  const headers = { 'content-type': 'application/json', ...(key && { authorization: `Bearer ${key}` }) };
  const answer = await fetch(`${endpoint}/v1/ingest`, { method: 'POST', headers, body: JSON.stringify(batch) });
  const body = await answer.text();
  if (!answer.ok || JSON.parse(body).rejected > 0) {
    throw new Error(`mcpd did not take the runs (HTTP ${answer.status}): ${body.slice(0, 500)}`);
  }
}

/** A monitor that fires on these runs. A daemon with keys refuses it to an ingest key. */
async function watch() {
  const monitor = {
    name: 'Agents fail too often',
    watch: 'error_rate',
    compare: 'above',
    threshold: 0.01,
    window_seconds: 7200,
    min_samples: 5,
  };
  const at = `${endpoint}/v1/api/monitors?project=default`;
  const there = await fetch(at).then((answer) => (answer.ok ? answer.json() : null));
  if (there && !there.some((state) => state.monitor.name === monitor.name)) {
    const headers = { 'content-type': 'application/json' };
    const answer = await fetch(at, { method: 'POST', headers, body: JSON.stringify(monitor) });
    console.log(`Monitor: HTTP ${answer.status}`);
  }
}

/** Waits until mcpd answers: the container starts at the same time as this one. */
async function ready() {
  for (let attempt = 0; attempt < 60; attempt++) {
    const answer = await fetch(`${endpoint}/readyz`).catch(() => null);
    if (answer?.ok) {
      return;
    }
    await new Promise((done) => setTimeout(done, 1000));
  }
  throw new Error(`mcpd at ${endpoint} did not answer in a minute`);
}

await ready();
const now = Date.now();
let batch = { spans: [], scores: [] };
let count = 0;
for (let time = now - 6 * HOUR; time < now - 10_000; count++) {
  const { spans, scores } = runAt(Math.floor(time), count);
  batch.spans.push(...spans);
  batch.scores.push(...scores);
  if (batch.spans.length > 800) {
    await send(batch);
    batch = { spans: [], scores: [] };
  }
  // Busier in the middle of the window, as a working day is.
  time += between(8_000, 45_000) * (1.6 - Math.sin(((time - now + 6 * HOUR) / (6 * HOUR)) * Math.PI));
}
await send(batch);
console.log(`Wrote ${count} runs to ${endpoint}`);
await watch();

while (mode === 'live') {
  await new Promise((done) => setTimeout(done, 5000));
  // A daemon that is busy or restarts is no reason to stop.
  await send(runAt(Date.now() - 8000, count++)).catch((error) => console.error(error.message));
}
