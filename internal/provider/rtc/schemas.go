package rtc

const schemaCalcular = `{
  "type": "object",
  "properties": {
    "payload": {
      "type": "object",
      "description": "Operação no formato OperacaoInput da API oficial (itens, dhFatoGerador, municipio, uf etc.), repassada literalmente ao upstream.",
      "additionalProperties": true
    }
  },
  "required": ["payload"],
  "additionalProperties": false
}`

const schemaObservabilidade = `{
  "type": "object",
  "properties": {
    "payload": {
      "type": "object",
      "description": "Operação no formato OperacaoInput da API oficial, repassada literalmente ao upstream de observabilidade.",
      "additionalProperties": true
    }
  },
  "required": ["payload"],
  "additionalProperties": false
}`

const schemaExplicarErro = `{
  "type": "object",
  "properties": {
    "codigo": {
      "type": "string",
      "description": "Código do erro catalogado, por exemplo REG-011."
    }
  },
  "required": ["codigo"],
  "additionalProperties": false
}`

const schemaBaseCalculo = `{
  "type": "object",
  "properties": {
    "documento": {
      "type": "string",
      "enum": ["nfe", "nfse"],
      "default": "nfe",
      "description": "nfe usa /base-calculo-unificada (NF-e/NFC-e); nfse usa /base-calculo-unificada-nfse."
    },
    "payload": {
      "type": "object",
      "description": "Campos de entrada da base de cálculo unificada, repassados literalmente ao upstream.",
      "additionalProperties": true
    }
  },
  "required": ["payload"],
  "additionalProperties": false
}`

const schemaXMLGerar = `{
  "type": "object",
  "properties": {
    "tipo": {
      "type": "string",
      "description": "Tipo do documento: nfe, nfce, cte, cte-simplificado, bpe ou nf3e."
    },
    "payload": {
      "type": "object",
      "description": "Resultado de cálculo (ROCDomain) repassado literalmente ao upstream para geração do XML.",
      "additionalProperties": true
    }
  },
  "required": ["tipo", "payload"],
  "additionalProperties": false
}`

const schemaXMLValidar = `{
  "type": "object",
  "properties": {
    "tipo": {
      "type": "string",
      "description": "Tipo do documento XML: nfe, nfce, nfse, cte, cte-simplificado, bpe ou nf3e."
    },
    "subtipo": {
      "type": "string",
      "enum": ["grupo", "nota"],
      "description": "Subtipo do XML: grupo (apenas grupos de tributação) ou nota (documento completo)."
    },
    "xml": {
      "type": "string",
      "description": "Conteúdo XML literal a validar contra o XSD oficial."
    }
  },
  "required": ["tipo", "subtipo", "xml"],
  "additionalProperties": false
}`

const schemaReferencia = `{
  "type": "object",
  "properties": {
    "conjunto": {
      "type": "string",
      "enum": ["ncm", "nbs", "cst-cclasstrib", "fundamentacoes", "aliquota-uniao", "aliquota-uf", "aliquota-municipio"],
      "description": "Conjunto de dados abertos a consultar."
    },
    "data": {
      "type": "string",
      "description": "Data de referência no formato ISO 8601 (YYYY-MM-DD). Default: data atual em UTC."
    },
    "filtros": {
      "type": "object",
      "description": "Parâmetros de consulta repassados ao upstream (ncm, nbs, siglaDfe, codigoUf, codigoMunicipio etc.), inclusive paginação quando suportada.",
      "additionalProperties": {"type": "string"}
    }
  },
  "required": ["conjunto"],
  "additionalProperties": false
}`

const schemaAliquotaEnte = `{
  "type": "object",
  "properties": {
    "ente": {
      "type": "string",
      "enum": ["uf", "municipio", "uniao"],
      "description": "Ente federativo da alíquota: 'uf' (IBS estadual), 'municipio' (IBS municipal) ou 'uniao' (CBS federal)."
    },
    "uf": {
      "type": "string",
      "description": "Sigla da UF (ex.: RS), exigida quando ente='uf' e codigoUf não for informado. A sigla é convertida ao código IBGE da UF (codigoUf) que o upstream exige; um código numérico também é aceito."
    },
    "codigoUf": {
      "type": ["string", "integer"],
      "description": "Código IBGE da UF (ex.: 43 para RS), alternativo à sigla em 'uf'. Tem precedência sobre 'uf'."
    },
    "codigoMunicipio": {
      "type": ["string", "integer"],
      "description": "Código IBGE do município (ex.: 4314902 para Porto Alegre), exigido quando ente='municipio'."
    },
    "data": {
      "type": "string",
      "description": "Data de referência no formato ISO 8601 (YYYY-MM-DD). Default: data atual em UTC."
    }
  },
  "required": ["ente"],
  "additionalProperties": false
}`

const schemaFundamentacaoLegal = `{
  "type": "object",
  "properties": {
    "data": {
      "type": "string",
      "description": "Data de referência no formato ISO 8601 (YYYY-MM-DD) das fundamentações vigentes. Default: data atual em UTC."
    }
  },
  "additionalProperties": false
}`

const schemaDoctor = `{
  "type": "object",
  "properties": {},
  "additionalProperties": false
}`
