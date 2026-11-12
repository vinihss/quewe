-- Extend office.raggai with write/coordination action (memorize) for domain-specific control records.
UPDATE capabilities SET
  version = GREATEST(version, 1) + 1,
  description = 'Consulta/gestão da memória híbrida raggai (HTTP API: search, records, memorize, graph, snapshots).',
  contract_schema = '{
    "type":"object",
    "required":["action"],
    "properties":{
      "action":{"type":"string","enum":["status","domains","search","records","graph","graph.audit","snapshot.list","snapshot.create","rollback","memorize"]},
      "domain":{"type":"string"},
      "all":{"type":"boolean"},
      "query":{"type":"string"},
      "keywords":{"type":"array","items":{"type":"string"}},
      "domains":{"type":"array","items":{"type":"string"}},
      "limit":{"type":"integer","minimum":1,"maximum":200},
      "offset":{"type":"integer","minimum":0},
      "type":{"type":"string"},
      "q":{"type":"string"},
      "description":{"type":"string"},
      "version_id":{"type":"string"},
      "rawText":{"type":"string","description":"Texto a memorizar (memorize)"},
      "text":{"type":"string","description":"Alias de rawText (memorize)"},
      "entity":{"type":"string"},
      "relation":{"type":"string"},
      "target":{"type":"string"},
      "path":{"type":"string"},
      "id":{"type":"string"},
      "meta":{"type":"object"}
    },
    "allOf":[
      {"if":{"properties":{"action":{"const":"search"}}},"then":{"anyOf":[{"required":["query"]},{"required":["keywords"]}]}},
      {"if":{"properties":{"action":{"const":"rollback"}}},"then":{"required":["version_id"]}},
      {"if":{"properties":{"action":{"const":"memorize"}}},"then":{"anyOf":[{"required":["rawText"]},{"required":["text"]}]}}
    ],
    "additionalProperties":false
  }'::jsonb,
  params_schema = '{
    "type":"object",
    "required":["action"],
    "properties":{
      "action":{"type":"string","enum":["status","domains","search","records","graph","graph.audit","snapshot.list","snapshot.create","rollback","memorize"]},
      "domain":{"type":"string"},"all":{"type":"boolean"},"query":{"type":"string"},
      "keywords":{"type":"array","items":{"type":"string"}},"domains":{"type":"array","items":{"type":"string"}},
      "limit":{"type":"integer"},"offset":{"type":"integer"},"type":{"type":"string"},"q":{"type":"string"},
      "description":{"type":"string"},"version_id":{"type":"string"},
      "rawText":{"type":"string"},"text":{"type":"string"},"entity":{"type":"string"},"relation":{"type":"string"},
      "target":{"type":"string"},"path":{"type":"string"},"id":{"type":"string"},"meta":{"type":"object"}
    }
  }'::jsonb,
  updated_at = now()
WHERE name = 'office.raggai' AND builtin = TRUE;
