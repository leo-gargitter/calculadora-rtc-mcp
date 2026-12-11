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
    "exigirClassificacaoExplicita": {
      "type": "boolean",
      "default": false,
      "description": "Quando true, uma classificação ambígua no catálogo (vários pares ou todos com redução) devolve status AMBIGUO com os candidatos em vez de assumir o par padrão 000/000001."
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

const schemaNcmVigente = `{
  "type": "object",
  "properties": {
    "data": {
      "type": "string",
      "description": "Data de referência no formato ISO 8601 (YYYY-MM-DD) para validar a vigência. Default: data atual em UTC."
    },
    "ncm": {
      "type": "string",
      "description": "Código NCM exato (sem formatação, ex.: 22030000). Quando informado, consulta apenas esse NCM na data, em vez da lista de vigentes."
    },
    "termo": {
      "type": "string",
      "description": "Termo de busca repassado ao upstream como parâmetro de consulta, quando informado."
    },
    "limite": {
      "type": ["integer", "string"],
      "description": "Limite de resultados repassado ao upstream como parâmetro de consulta, quando informado."
    }
  },
  "additionalProperties": false
}`

const schemaNbsAplicavel = `{
  "type": "object",
  "properties": {
    "cClassTrib": {
      "type": ["string", "integer"],
      "description": "Código da classificação tributária a validar (ex.: 000002)."
    },
    "nbs": {
      "type": ["string", "integer"],
      "description": "Código NBS do serviço (ex.: 101061100)."
    },
    "data": {
      "type": "string",
      "description": "Data de ocorrência do fato gerador no formato ISO 8601 (YYYY-MM-DD). Default: data atual em UTC."
    },
    "dataOcorrenciaFatoGerador": {
      "type": "string",
      "description": "Nome oficial do parâmetro no upstream; alternativa a 'data' (tem precedência quando informado)."
    }
  },
  "required": ["cClassTrib", "nbs"],
  "additionalProperties": false
}`

const schemaDominios = `{
  "type": "object",
  "properties": {
    "dominio": {
      "type": "string",
      "enum": ["atores", "dfe", "transferencias-cbs", "transferencias-ibs", "redutores-compra-governamental", "nomenclatura", "class-trib-por-dfe"],
      "description": "Domínio auxiliar a consultar: grupos de atores ou de DFe, transferências CBS/IBS, redutor de compra governamental, nomenclatura aplicável ou classificação tributária por DFe."
    },
    "siglaDfe": {
      "type": "string",
      "description": "Sigla do documento fiscal eletrônico (ex.: NF-e), exigida em nomenclatura e class-trib-por-dfe."
    },
    "cClassTrib": {
      "type": ["string", "integer"],
      "description": "Código da classificação tributária, exigido em nomenclatura e class-trib-por-dfe."
    },
    "data": {
      "type": "string",
      "description": "Data de referência no formato ISO 8601 (YYYY-MM-DD). Em atores, nomenclatura e class-trib-por-dfe, default: data atual em UTC."
    },
    "papel": {
      "type": "string",
      "description": "Papel do ator em 'atores': FORNECEDOR ou ADQUIRENTE."
    },
    "filtros": {
      "type": "object",
      "description": "Parâmetros de consulta extras repassados ao upstream (ex.: data, papel, siglaDfe, cClassTrib).",
      "additionalProperties": {"type": ["string", "integer", "number", "boolean"]}
    },
    "parametros": {
      "type": "object",
      "description": "Parâmetros de consulta extras, alternativa a 'filtros' (tem precedência sobre ele em caso de repetição).",
      "additionalProperties": {"type": ["string", "integer", "number", "boolean"]}
    }
  },
  "required": ["dominio"],
  "additionalProperties": false
}`

const schemaBaseUnificada = `{
  "type": "object",
  "properties": {
    "payload": {
      "type": "object",
      "description": "Dados completos para as 3 bases no formato BaseCalculoUnificadaInput (anoFatoGerador, tipoDocumento, natureza BEM|SERVICO, vProd, vFrete, vICMS, vISSQN etc.), repassados literalmente ao upstream.",
      "additionalProperties": true
    }
  },
  "required": ["payload"],
  "additionalProperties": false
}`

const schemaPedagio = `{
  "type": "object",
  "properties": {
    "payload": {
      "type": "object",
      "description": "Dados do pedágio no formato PedagioInput (dataHoraEmissao, codigoMunicipioOrigem, ufMunicipioOrigem, cst, cClassTrib, baseCalculo, trechos), repassados literalmente ao upstream.",
      "additionalProperties": true
    }
  },
  "required": ["payload"],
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
    "cst": {
      "type": "string",
      "description": "Código de situação tributária do IBS/CBS (3 dígitos). Quando informado com cClassTrib, dispensa a classificação no catálogo."
    },
    "cClassTrib": {
      "type": "string",
      "description": "Código de classificação tributária do IBS/CBS (6 dígitos). Quando informado com cst, dispensa a classificação no catálogo."
    },
    "exigirClassificacaoExplicita": {
      "type": "boolean",
      "default": false,
      "description": "Quando true, uma classificação ambígua no catálogo (vários pares ou todos com redução) devolve status AMBIGUO com os candidatos em vez de assumir o par padrão 000/000001."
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
