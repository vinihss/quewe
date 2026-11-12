-- Revert office.raggai to pre-write contract (best-effort: removes memorize from enum by restoring v1-like shape; version decremented).
UPDATE capabilities SET
  version = GREATEST(version - 1, 1),
  description = 'Consulta/gestão da memória híbrida raggai (HTTP API: search, records, graph, snapshots).',
  contract_schema = '{
    "type":"object",
    "required":["action"],
    "properties":{
      "action":{"type":"string","enum":["status","domains","search","records","graph","graph.audit","snapshot.list","snapshot.create","rollback"]},
      "domain":{"type":"string"},"all":{"type":"boolean"},"query":{"type":"string"},
      "keywords":{"type":"array","items":{"type":"string"}},"domains":{"type":"array","items":{"type":"string"}},
      "limit":{"type":"integer","minimum":1,"maximum":200},"offset":{"type":"integer","minimum":0},
      "type":{"type":"string"},"q":{"type":"string"},"description":{"type":"string"},"version_id":{"type":"string"}
    },
    "allOf":[
      {"if":{"properties":{"action":{"const":"search"}}},"then":{"anyOf":[{"required":["query"]},{"required":["keywords"]}]}},
      {"if":{"properties":{"action":{"const":"rollback"}}},"then":{"required":["version_id"]}}
    ],
    "additionalProperties":false
  }'::jsonb,
  params_schema = '{
    "type":"object","required":["action"],
    "properties":{
      "action":{"type":"string","enum":["status","domains","search","records","graph","graph.audit","snapshot.list","snapshot.create","rollback"]},
      "domain":{"type":"string"},"all":{"type":"boolean"},"query":{"type":"string"},
      "keywords":{"type":"array","items":{"type":"string"}},"domains":{"type":"array","items":{"type":"string"}},
      "limit":{"type":"integer"},"offset":{"type":"integer"},"type":{"type":"string"},"q":{"type":"string"},
      "description":{"type":"string"},"version_id":{"type":"string"}
    }
  }'::jsonb,
  updated_at = now()
WHERE name = 'office.raggai' AND builtin = TRUE;
