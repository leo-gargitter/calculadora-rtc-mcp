package catalogo

const schemaBuscar = `{
  "type": "object",
  "properties": {
    "dominio": {
      "type": "string",
      "enum": ["ncm", "nbs", "municipio", "uf", "atividade-simples", "cst", "cclasstrib", "fundamentacao", "aliquota", "reducao", "versao-base"],
      "description": "Domínio do catálogo local a buscar."
    },
    "termo": {
      "type": "string",
      "description": "Texto a buscar no código ou na descrição oficial."
    },
    "data": {
      "type": "string",
      "description": "Data de referência (YYYY-MM-DD) para filtrar vigência. Default: data atual em UTC."
    },
    "limite": {
      "type": "integer",
      "minimum": 1,
      "maximum": 50,
      "default": 8,
      "description": "Máximo de itens devolvidos (default 8, máximo 50)."
    }
  },
  "required": ["dominio", "termo"],
  "additionalProperties": false
}`

const schemaClassificar = `{
  "type": "object",
  "properties": {
    "ncm": {
      "type": "string",
      "description": "Código NCM da operação (ex.: 22030000). O catálogo casa por prefixo oficial (ex.: 2203)."
    },
    "nbs": {
      "type": "string",
      "description": "Código NBS da operação. Alternativo ao ncm."
    },
    "descricao": {
      "type": "string",
      "description": "Descrição da operação usada para ordenar por aderência às descrições oficiais."
    },
    "data": {
      "type": "string",
      "description": "Data de referência (YYYY-MM-DD) para filtrar vigência. Default: data atual em UTC."
    }
  },
  "anyOf": [{"required": ["ncm"]}, {"required": ["nbs"]}],
  "additionalProperties": false
}`

const schemaAliquotas = `{
  "type": "object",
  "properties": {
    "uf": {
      "type": "string",
      "description": "Sigla (ex.: RS) ou código IBGE (ex.: 43) da UF."
    },
    "municipio": {
      "type": "string",
      "description": "Código IBGE (ex.: 4314902) ou nome exato do município."
    },
    "data": {
      "type": "string",
      "description": "Data de referência (YYYY-MM-DD) para filtrar vigência. Default: data atual em UTC."
    }
  },
  "additionalProperties": false
}`

const schemaSchemaOperacao = `{
  "type": "object",
  "properties": {
    "perfil": {
      "type": "string",
      "enum": ["regime-geral", "simples-assistido", "simples-nao-assistido", "nfse"],
      "description": "Perfil de operação cujo schema compacto será devolvido."
    }
  },
  "required": ["perfil"],
  "additionalProperties": false
}`

const schemaValidarOperacao = `{
  "type": "object",
  "properties": {
    "perfil": {
      "type": "string",
      "enum": ["regime-geral", "simples-assistido", "simples-nao-assistido", "nfse"],
      "description": "Perfil de operação usado na pré-validação local."
    },
    "payload": {
      "type": "object",
      "description": "Operação a validar, no formato do perfil informado.",
      "additionalProperties": true
    }
  },
  "required": ["perfil", "payload"],
  "additionalProperties": false
}`
