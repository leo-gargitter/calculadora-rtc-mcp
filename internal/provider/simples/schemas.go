package simples

const schemaCalcularObservabilidade = `{
  "type": "object",
  "properties": {
    "payload": {
      "type": "object",
      "description": "Operação no formato OperacaoSimplesInput da API oficial (data, tpDoc, CRT, itens etc.), repassada literalmente ao upstream.",
      "additionalProperties": true
    }
  },
  "required": ["payload"],
  "additionalProperties": false
}`

const schemaCalcularNaoAssistido = `{
  "type": "object",
  "properties": {
    "payload": {
      "type": "object",
      "description": "Operação no formato OperacaoSimplesNaoAssistidaInput da API oficial (inclui aliquotasEfetivas), repassada literalmente ao upstream.",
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
      "description": "Código do erro VSN- do Simples Nacional, por exemplo VSN-001."
    }
  },
  "required": ["codigo"],
  "additionalProperties": false
}`

const schemaAtividades = `{
  "type": "object",
  "properties": {
    "data": {
      "type": "string",
      "description": "Data de referência da consulta (YYYY-MM-DD); os lookups de vigência usam esta data, nunca a data corrente do servidor."
    },
    "anexos": {
      "type": "array",
      "items": {"type": "string"},
      "description": "Anexos configurados pelo usuário, em numerais romanos maiúsculos (I..V)."
    },
    "tpDoc": {
      "type": "string",
      "description": "Tipo do documento fiscal (valor da coluna TPDF_TIPO da TIPO_DFE: 55, 65, 91, ...)."
    },
    "cClassTrib": {
      "type": "string",
      "description": "Código de classificação tributária (cClassTrib, 6 dígitos) escolhido pelo consumidor."
    }
  },
  "required": ["data"],
  "additionalProperties": false
}`

const schemaAtividade = `{
  "type": "object",
  "properties": {
    "codigo": {
      "type": "string",
      "description": "Código oficial cAtivSN da atividade (ex.: 09)."
    },
    "data": {
      "type": "string",
      "description": "Data de referência da consulta (YYYY-MM-DD); os lookups de vigência usam esta data, nunca a data corrente do servidor."
    },
    "tpDoc": {
      "type": "string",
      "description": "Tipo do documento fiscal (valor da coluna TPDF_TIPO da TIPO_DFE: 55, 65, 91, ...)."
    },
    "cClassTrib": {
      "type": "string",
      "description": "Código de classificação tributária (cClassTrib, 6 dígitos) escolhido pelo consumidor."
    }
  },
  "required": ["codigo", "data"],
  "additionalProperties": false
}`

const schemaVersao = `{
  "type": "object",
  "properties": {},
  "additionalProperties": false
}`
