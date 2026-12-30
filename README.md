# mcpd data source for Grafana

Shows what your AI agents do in Grafana: runs, failures, tokens, cost, durations and scores, read from
[mcpd](https://mcpd.sh). You can put an alert rule on any of these numbers, and open one run as a trace.

![A Grafana dashboard with the runs, the failure rate and the cost of four agents, the cost of each model over time, and a table of the most expensive runs](https://raw.githubusercontent.com/loruorg/mcpd-grafana-datasource/main/src/img/agents-dashboard.png)

mcpd records each run of an agent, with its model calls and tool calls. It is open source and runs on your own machine
as one binary, or [hosted](https://mcpd.sh/app).

## Install

You need Grafana 12.4 or later and mcpd 0.2.0 or later.

The plugin is not in Grafana's catalogue yet, and it is not signed. Grafana loads it when you allow its id. In Docker:

```sh
docker run -d -p 3000:3000 \
  -e GF_PLUGINS_ALLOW_LOADING_UNSIGNED_PLUGINS=mcpd-mcpd-datasource \
  -e GF_PLUGINS_PREINSTALL_SYNC=mcpd-mcpd-datasource@1.0.0@https://github.com/loruorg/mcpd-grafana-datasource/releases/download/v1.0.0/mcpd-mcpd-datasource-1.0.0.zip \
  grafana/grafana
```

On a server, install it with Grafana's own command:

```sh
grafana cli --pluginUrl https://github.com/loruorg/mcpd-grafana-datasource/releases/download/v1.0.0/mcpd-mcpd-datasource-1.0.0.zip plugins install mcpd-mcpd-datasource
```

Then allow it in `grafana.ini` and restart Grafana:

```ini
[plugins]
allow_loading_unsigned_plugins = mcpd-mcpd-datasource
```

Grafana Cloud takes only signed plugins, so it cannot load this one yet.

## Connect

Open Connections > Data sources > Add data source > mcpd.

| Setting             | What to fill in                                                                                       |
| ------------------- | ----------------------------------------------------------------------------------------------------- |
| URL                 | Where the Grafana server reaches mcpd. For hosted mcpd: `https://api.mcpd.sh`                         |
| Read key            | A key with the read scope. Empty when your mcpd has no keys                                           |
| Project             | The project to read, `default` when empty. Several with commas between them, or `*` for all           |
| Address for links   | Where people open mcpd in a browser, when that is another address than the URL                        |
| Prompts and answers | Off, texts never leave the Grafana server. On, everyone who can use the data source can read them     |

"Save & test" says what is wrong when mcpd does not answer, does not know the key or has no data for the project.

To provision it from a file, with the variables that mcpd's SDKs use:

```yaml
apiVersion: 1
datasources:
  - name: mcpd
    type: mcpd-mcpd-datasource
    access: proxy
    url: $MCPD_ENDPOINT
    jsonData:
      project: $MCPD_PROJECT
    secureJsonData:
      apiKey: $MCPD_API_KEY
```

## Dashboards

The Dashboards tab of the data source has two to import:

- "Agents: cost and failures": what the agents and models cost, how often runs fail, how long they take, their scores,
  and the runs to look at first.
- "mcpd daemon": how an mcpd that you run yourself is doing. It reads mcpd's `/metrics` from your Prometheus.

## Queries

- Numbers: counts, sums, means and quantiles of runs, steps, scores, feedback or metrics, over time or as totals. Group
  them by agent, user, environment, release, tag or `metadata.<key>`. The model and the provider belong to steps, so read
  Steps to group by them.
- Runs: a table. The name opens the run in mcpd, and the trace ID opens it as a trace in Grafana.
- One run: the trace, with the model, tokens, cost and scores on each step.
- Monitors: what mcpd's own monitors say now, or when they fired. Use the second one as an annotation.

Conditions take template variables, and "All" removes the condition. Variables list the values of a field in the time
range of the dashboard. mcpd stores user ids as digests, so filter on a user with the plain id that your agent sent.

## Alert rules

Any Numbers query works in an alert rule. For one alert for each model, group by the model and choose Totals:
[this rule](https://github.com/loruorg/mcpd-grafana-datasource/blob/main/provisioning/alerting/cost.yml) fires when a
model costs more than a cent in 15 minutes. A count or a sum over time is 0 when nothing ran, so the rule does not go to
"No data".

## Privacy

The key stays on the Grafana server, encrypted by Grafana. The plugin asks your mcpd and nothing else, and it has no
telemetry. With "Prompts and answers" off, its backend leaves out prompts, answers, tool data, log lines and error
texts. The kind of an error stays, such as `TimeoutError`.

## Development

[CONTRIBUTING.md](CONTRIBUTING.md) starts Grafana, mcpd and test data with one command. Questions go to the
[issues](https://github.com/loruorg/mcpd-grafana-datasource/issues) or hi@mcpd.sh. The guide is at
[mcpd.sh/integrations/grafana](https://mcpd.sh/integrations/grafana).

## Star History

<a href="https://gitdebt.com/loruorg/mcpd-grafana-datasource?ref=readme">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.gitdebt.com/api/repos/loruorg/mcpd-grafana-datasource/chart.svg?theme=dark&animate=1" />
    <img alt="Cumulative GitHub stars for loruorg/mcpd-grafana-datasource over time" src="https://api.gitdebt.com/api/repos/loruorg/mcpd-grafana-datasource/chart.svg?theme=light&animate=1" />
  </picture>
</a>

## Contributors

<a href="https://gitdebt.com/loruorg/mcpd-grafana-datasource?ref=readme">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.gitdebt.com/api/repos/loruorg/mcpd-grafana-datasource/stats/contributors.svg?theme=dark&animate=1" />
    <img alt="Everyone who has landed commits in loruorg/mcpd-grafana-datasource, ranked by commit count" src="https://api.gitdebt.com/api/repos/loruorg/mcpd-grafana-datasource/stats/contributors.svg?theme=light&animate=1" />
  </picture>
</a>

## Licence

[Apache-2.0](LICENSE)
