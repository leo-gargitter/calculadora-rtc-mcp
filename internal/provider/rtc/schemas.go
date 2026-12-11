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

const schemaNfseBaseCalculo = `{
  "type": "object",
  "properties": {
    "anoFatoGerador": {
      "type": "integer",
      "minimum": 1,
      "description": "Ano do fato gerador da NFS-e. A partir de 2027 o upstream proíbe iss, pis e cofins."
    },
    "valorServico": {
      "type": "number",
      "exclusiveMinimum": 0,
      "description": "Valor do serviço prestado, em reais."
    },
    "descontoIncondicional": {
      "type": "number",
      "minimum": 0,
      "description": "Desconto incondicional, em reais. Default do upstream: 0,00."
    },
    "vCalcReeRepRes": {
      "type": "number",
      "minimum": 0,
      "description": "Valor de reembolso, repasse ou ressarcimento já tributado e fora da base, em reais."
    },
    "vCalcDedRedIBSCBS": {
      "type": "number",
      "minimum": 0,
      "description": "Valor de dedução/redução da base do IBS e da CBS (locação, cessão onerosa, arrendamento, serviços médicos), em reais."
    },
    "iss": {
      "type": "number",
      "minimum": 0,
      "description": "ISS informado. Proibido a partir de 2027; o upstream rejeita a entrada."
    },
    "pis": {
      "type": "number",
      "minimum": 0,
      "description": "PIS informado. Proibido a partir de 2027; o upstream rejeita a entrada."
    },
    "cofins": {
      "type": "number",
      "minimum": 0,
      "description": "COFINS informada. Proibido a partir de 2027; o upstream rejeita a entrada."
    }
  },
  "required": ["anoFatoGerador", "valorServico"],
  "additionalProperties": false
}`

const schemaNfseLocalOperacao = `{
  "type": "object",
  "properties": {
    "cIndOp": {
      "type": "string",
      "description": "Código do Indicador de Operação da NFS-e (6 dígitos). Ex.: 100301."
    },
    "dataOcorrenciaFatoGerador": {
      "type": "string",
      "description": "Data de ocorrência do fato gerador no padrão ISO 8601 (YYYY-MM-DD)."
    }
  },
  "required": ["cIndOp", "dataOcorrenciaFatoGerador"],
  "additionalProperties": false
}`

const schemaNfseIndicadores = `{
  "type": "object",
  "properties": {
    "dataOcorrenciaFatoGerador": {
      "type": "string",
      "description": "Data de ocorrência do fato gerador no padrão ISO 8601 (YYYY-MM-DD). Obrigatória na listagem; ignorada quando payload é enviado."
    },
    "nbs": {
      "type": "string",
      "description": "Código NBS (9 dígitos) opcional na listagem; acrescenta prestacaoServicoOnerosa e adquirenteExterior ao resultado."
    },
    "payload": {
      "type": "object",
      "description": "Quando informado, valida a combinação (cIndOp, cClassTrib, nbs, dataOcorrenciaFatoGerador e cTribNac opcional) em POST /indicador-operacao/validate, em vez de listar os indicadores.",
      "additionalProperties": true
    }
  },
  "additionalProperties": false
}`

const schemaNfseSituacoesNBS = `{
  "type": "object",
  "properties": {
    "nbs": {
      "type": "string",
      "description": "Código NBS sem formatação (9 dígitos). Ex.: 101061100."
    },
    "data": {
      "type": "string",
      "description": "Data de referência no padrão ISO 8601 (YYYY-MM-DD)."
    }
  },
  "additionalProperties": false
}`

const schemaDoctor = `{
  "type": "object",
  "properties": {},
  "additionalProperties": false
}`

const schemaOperacaoCompleta = `{
  "type": "object",
  "description": "Descreva a operação uma única vez: a tool resolve o código no catálogo, classifica, valida localmente e calcula no motor oficial. Use quando o usuário descreve a operação sem informar todos os códigos.",
  "properties": {
    "descricao": {
      "type": "string",
      "description": "Descrição da operação em linguagem natural (ex.: café torrado, venda de cerveja, consultoria)."
    },
    "ncm": {
      "type": "string",
      "description": "Código NCM, quando já conhecido. Alternativo ao nbs."
    },
    "nbs": {
      "type": "string",
      "description": "Código NBS, quando já conhecido. Alternativo ao ncm."
    },
    "baseCalculo": {
      "type": "number",
      "minimum": 0,
      "description": "Base de cálculo de CBS e IBS da operação."
    },
    "data": {
      "type": "string",
      "description": "Data do fato gerador no formato AAAA-MM-DD (ex.: 2027-03-15)."
    },
    "municipio": {
      "type": "integer",
      "description": "Código IBGE do município, opcional."
    },
    "uf": {
      "type": "string",
      "description": "Sigla da UF com duas letras, opcional (ex.: RS)."
    },
    "aliquotasNominais": {
      "type": "object",
      "description": "Alíquotas nominais em pontos percentuais. Defaults: cbs=8.8, ibsEstadual=0.05, ibsMunicipal=0.05.",
      "properties": {
        "cbs": {
          "type": "number",
          "minimum": 0,
          "description": "Alíquota nominal da CBS (%)."
        },
        "ibsEstadual": {
          "type": "number",
          "minimum": 0,
          "description": "Alíquota nominal do IBS estadual (%)."
        },
        "ibsMunicipal": {
          "type": "number",
          "minimum": 0,
          "description": "Alíquota nominal do IBS municipal (%)."
        }
      },
      "additionalProperties": false
    }
  },
  "required": ["descricao", "baseCalculo", "data"],
  "additionalProperties": false
}`
