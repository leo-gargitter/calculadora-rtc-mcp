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

const schemaCompararRegimes = `{
  "type": "object",
  "properties": {
    "baseCalculo": {
      "type": "number",
      "description": "Base de cálculo da operação, repassada sem arredondamento ao motor oficial."
    },
    "data": {
      "type": "string",
      "description": "Data do fato gerador no formato AAAA-MM-DD."
    },
    "municipio": {
      "type": "integer",
      "description": "Código do município (IBGE), por exemplo 4314902."
    },
    "uf": {
      "type": "string",
      "description": "Sigla da UF, por exemplo RS."
    },
    "natureza": {
      "type": "string",
      "enum": ["BEM", "SERVICO"],
      "description": "BEM usa NF-e (tpDoc 55); SERVICO usa NFS-e (tpDoc 91)."
    },
    "ncm": {
      "type": "string",
      "description": "Código NCM para operações com bem."
    },
    "nbs": {
      "type": "string",
      "description": "Código NBS para operações com serviço."
    },
    "descricao": {
      "type": "string",
      "description": "Descrição livre da operação (informativa)."
    },
    "cst": {
      "type": "string",
      "description": "Código de situação tributária do IBS/CBS (3 dígitos)."
    },
    "cClassTrib": {
      "type": "string",
      "description": "Código de classificação tributária do IBS/CBS (6 dígitos)."
    },
    "aliquotasEfetivasSimples": {
      "type": "object",
      "description": "Alíquotas efetivas do Simples Nacional. Sem este bloco a comparação devolve status PARCIAL com o resultado do regime regular.",
      "properties": {
        "anexo": {
          "type": "string",
          "enum": ["anexoI", "anexoII", "anexoIII", "anexoIV", "anexoV"]
        },
        "pCBSSN": {
          "type": ["string", "number"],
          "description": "Alíquota efetiva da CBS no Simples, em pontos percentuais."
        },
        "pIBSSN": {
          "type": ["string", "number"],
          "description": "Alíquota efetiva do IBS no Simples, em pontos percentuais."
        },
        "fatorR": {
          "type": "boolean",
          "description": "Fator R do Simples: true quando igual ou superior a 28%."
        }
      },
      "required": ["anexo", "pCBSSN", "pIBSSN"],
      "additionalProperties": false
    },
    "aliquotasNominais": {
      "type": "object",
      "description": "Alíquotas nominais do regime regular. Campos faltantes são buscados em /dados-abertos/aliquota-uf, /aliquota-municipio e /aliquota-uniao.",
      "properties": {
        "cbs": {
          "type": ["string", "number"],
          "description": "Alíquota nominal da CBS (%)."
        },
        "ibsEstadual": {
          "type": ["string", "number"],
          "description": "Alíquota nominal do IBS estadual (%)."
        },
        "ibsMunicipal": {
          "type": ["string", "number"],
          "description": "Alíquota nominal do IBS municipal (%)."
        }
      },
      "additionalProperties": false
    }
  },
  "required": ["baseCalculo", "data", "municipio", "uf", "natureza"],
  "additionalProperties": false
}`

const schemaDoctor = `{
  "type": "object",
  "properties": {},
  "additionalProperties": false
}`
