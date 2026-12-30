# mcpd data source for Grafana

- `pkg/plugin` is the backend. It holds the key, asks mcpd and makes data frames, so alert rules work. Each kind of
  query has a file: `numbers.go`, `runs.go`, `run.go`, `monitors.go`, `values.go` (variables and filter boxes).
- `src` is the editor. It fills in variables and draws forms. It never talks to mcpd.
- `src/fields.ts` has the fields and the usual numbers of each source. A field that belongs to steps only is also in
  `stepFields` of `pkg/plugin/filter.go`.
- With "Prompts and answers" off, no recorded text may leave the backend. `run_test.go` checks it.
- An error says what the reader must change. It never holds the key.
- Use only parts of `@grafana/ui` that Grafana 12.4 has: the plugin gets them from the Grafana that loads it.
- `.config` belongs to `@grafana/create-plugin`. Do not edit it.
- `src/README.md` is the page in Grafana's catalogue. Grafana refuses it with install or build steps in it. The
  README in the root has them.

Release: raise `version` in `package.json` and `package-lock.json`, add it to `CHANGELOG.md`, push, then push the tag
`vX.Y.Z`.
